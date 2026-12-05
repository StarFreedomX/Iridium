package store

import (
	"slices"
	"sync"
)

// msgCache keeps, by channel, what the session list asks of each channel's messages every time
// it is built: its newest messages (ChannelMessages with no bounds, channel.Latest's)
// and when it was last written in (ChannelTouched). A query each, for each of hundreds of
// channels, each build: most of a build's time (2026-12-05). A write in a channel drops that
// channel's (changed); one whose channel is not known, all of them (changedAll). A read keeps
// what it read only if nothing was written meanwhile: a write is told after it is committed, so
// a read that began before it does not keep the older rows.
type msgCache struct {
	mu   sync.Mutex
	all  uint64            // changedAll's
	gen  map[string]uint64 // changed's, by channel
	tail map[string]tailEntry
	at   map[string]atEntry
}

type tailEntry struct {
	all, gen uint64
	limit    int
	rows     []ChannelMessage
}

type atEntry struct {
	all, gen uint64
	at       int64
}

// changed: something in channel was written.
func (c *msgCache) changed(channel string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen == nil {
		c.gen = map[string]uint64{}
	}
	c.gen[channel]++
	delete(c.tail, channel)
	delete(c.at, channel)
}

// changedAll: something was written in channels not known.
func (c *msgCache) changedAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.all++
	c.tail, c.at = nil, nil
}

// version is channel's as a read begins.
func (c *msgCache) version(channel string) (all, gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.all, c.gen[channel]
}

func (c *msgCache) getTail(channel string, limit int) ([]ChannelMessage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.tail[channel]
	if !ok || e.limit != limit || e.all != c.all || e.gen != c.gen[channel] {
		return nil, false
	}
	return slices.Clone(e.rows), true
}

func (c *msgCache) putTail(channel string, limit int, all, gen uint64, rows []ChannelMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if all != c.all || gen != c.gen[channel] {
		return // written meanwhile
	}
	if c.tail == nil {
		c.tail = map[string]tailEntry{}
	}
	c.tail[channel] = tailEntry{all: all, gen: gen, limit: limit, rows: slices.Clone(rows)}
}

func (c *msgCache) getAt(channel string) (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.at[channel]
	if !ok || e.all != c.all || e.gen != c.gen[channel] {
		return 0, false
	}
	return e.at, true
}

func (c *msgCache) putAt(channel string, all, gen uint64, at int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if all != c.all || gen != c.gen[channel] {
		return
	}
	if c.at == nil {
		c.at = map[string]atEntry{}
	}
	c.at[channel] = atEntry{all: all, gen: gen, at: at}
}
