package agent

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"maps"
	"strconv"
	"sync"
)

// Emitter is what every driver keeps the same way: the queue of its events, delivered in order by
// one goroutine at a time; the ids of its requests; the kinds of output it does not know; its log.
// A driver embeds it and calls Init in New. Its state is guarded by the driver's own lock.
type Emitter struct {
	mu       *sync.Mutex
	name     string
	emit     func(Event)
	logf     func(string, ...any)
	prefix   string
	seq      int
	queue    []Event
	draining bool // DrainLocked: a goroutine is delivering the queue
	unknown  map[string]int
}

// Init sets the emitter up for the driver called name (as its log says), whose lock is mu. Ids
// begin with prefix, by default "ir-" and a random part, so an answer meant for an earlier daemon
// matches nothing. logf defaults to log.Printf, emit to nothing.
func (e *Emitter) Init(mu *sync.Mutex, name string, emit func(Event), prefix string, logf func(string, ...any)) {
	if prefix == "" {
		b := make([]byte, 3)
		_, _ = rand.Read(b)
		prefix = "ir-" + hex.EncodeToString(b) + "-"
	}
	if logf == nil {
		logf = log.Printf
	}
	if emit == nil {
		emit = func(Event) {}
	}
	*e = Emitter{mu: mu, name: name, emit: emit, logf: logf, prefix: prefix, unknown: map[string]int{}}
}

// EmitLocked queues ev, with the lock held; DrainLocked delivers it.
func (e *Emitter) EmitLocked(ev Event) { e.queue = append(e.queue, ev) }

// DrainLocked delivers what is queued, in order, and lets go of the lock (held as it is called).
// One goroutine delivers at a time: one that finds another delivering leaves its events to it,
// which goes on till none is left. Each delivering its own (the opening's Hello, a fed answer's
// Started, Send's record and the feed's answer to it) put them the wrong way round.
func (e *Emitter) DrainLocked() {
	if e.draining {
		e.mu.Unlock()
		return
	}
	e.draining = true
	for len(e.queue) > 0 {
		evs := e.Take()
		e.mu.Unlock()
		for _, ev := range evs {
			e.emit(ev)
		}
		e.mu.Lock()
	}
	e.draining = false
	e.mu.Unlock()
}

// Emit queues ev and delivers it, the lock not held.
func (e *Emitter) Emit(ev Event) {
	e.mu.Lock()
	e.EmitLocked(ev)
	e.DrainLocked()
}

// Take empties the queue, with the lock held, and gives what was in it, not delivered.
func (e *Emitter) Take() []Event {
	q := e.queue
	e.queue = nil
	return q
}

// Busy says, with the lock held, whether events wait or are being delivered.
func (e *Emitter) Busy() bool { return e.draining || len(e.queue) > 0 }

// NextID is a new request id, with the lock held.
func (e *Emitter) NextID() string {
	e.seq++
	return e.prefix + strconv.Itoa(e.seq)
}

// Note counts a kind of output the driver does not know, with the lock held; logged once.
func (e *Emitter) Note(kind string) {
	e.unknown[kind]++
	if e.unknown[kind] == 1 {
		e.logf("%s: skipping unknown %s", e.name, kind)
	}
}

// Unknown is how often each unknown kind of output came.
func (e *Emitter) Unknown() map[string]int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return maps.Clone(e.unknown)
}

// Logf logs as the driver was told to.
func (e *Emitter) Logf(format string, a ...any) { e.logf(format, a...) }
