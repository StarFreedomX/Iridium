package agent

import (
	"sync"
	"sync/atomic"
	"testing"
)

type seqEvent struct{ n int }

func (seqEvent) event() {}

// Events queued from many goroutines at once are delivered in the order they were queued, by one
// goroutine at a time.
func TestEmitterOrder(t *testing.T) {
	var (
		mu      sync.Mutex
		e       Emitter
		got     []int
		inside  atomic.Int32
		overlap atomic.Bool
	)
	e.Init(&mu, "test", func(ev Event) {
		if inside.Add(1) > 1 {
			overlap.Store(true)
		}
		got = append(got, ev.(seqEvent).n)
		inside.Add(-1)
	}, "", t.Logf)
	next := 0
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 500 {
				mu.Lock()
				for range 1 + g%2 {
					e.EmitLocked(seqEvent{next})
					next++
				}
				e.DrainLocked()
			}
		}()
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if e.Busy() {
		t.Fatal("events left after every drain returned")
	}
	if overlap.Load() {
		t.Error("two goroutines delivered at once")
	}
	if len(got) != next {
		t.Fatalf("%d delivered, %d queued", len(got), next)
	}
	for i, n := range got {
		if n != i {
			t.Fatalf("delivered #%d is %d", i, n)
		}
	}
}

// An event queued while another goroutine delivers is left to it, delivered after what it has.
func TestEmitterLeavesToDeliverer(t *testing.T) {
	var mu sync.Mutex
	var e Emitter
	var got []int
	in, out := make(chan struct{}), make(chan struct{})
	e.Init(&mu, "test", func(ev Event) {
		n := ev.(seqEvent).n
		if n == 1 {
			close(in)
			<-out
		}
		got = append(got, n)
	}, "", t.Logf)
	go e.Emit(seqEvent{1})
	<-in
	e.Emit(seqEvent{2}) // returns at once: the first goroutine delivers it
	close(out)
	for {
		mu.Lock()
		busy := e.Busy()
		mu.Unlock()
		if !busy {
			break
		}
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Errorf("delivered %v", got)
	}
}

func TestEmitterIDsAndUnknown(t *testing.T) {
	var mu sync.Mutex
	var e Emitter
	var logged int
	e.Init(&mu, "test", nil, "p-", func(string, ...any) { logged++ })
	mu.Lock()
	a, b := e.NextID(), e.NextID()
	e.Note("x")
	e.Note("x")
	e.Note("y")
	mu.Unlock()
	if a != "p-1" || b != "p-2" {
		t.Errorf("ids %q %q", a, b)
	}
	if u := e.Unknown(); u["x"] != 2 || u["y"] != 1 || logged != 2 {
		t.Errorf("unknown %v, logged %d", u, logged)
	}
	e.Emit(seqEvent{}) // no emit func: nothing
}
