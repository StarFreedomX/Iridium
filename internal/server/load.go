package server

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"time"
)

// loadLoop writes the daemon's load to the log: the database's connections in use, the open
// files and the goroutines, every five minutes, and at once (ten seconds apart at the least)
// whenever a query has had to wait for a connection, so a pile-up is seen as it begins: with it,
// which code was waiting (waiters), looked at every peek while the waits grow.
func (s *Server) loadLoop(ctx context.Context) {
	const every, look, peek = 5 * time.Minute, 10 * time.Second, 100 * time.Millisecond
	t := time.NewTicker(look)
	defer t.Stop()
	p := time.NewTicker(peek)
	defer p.Stop()
	var waits int64
	last := time.Now()
	peeked := s.st.Conns().Waits
	if peeked > 0 {
		s.logf("load: %d waits for a connection before this log began", peeked)
	}
	who := map[string]int{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.C:
			if n := s.st.Conns().Waits; n != peeked {
				peeked = n
				waiters(who)
			}
		case now := <-t.C:
			c := s.st.Conns()
			if c.Waits == waits && now.Sub(last) < every {
				continue
			}
			s.logf("load: db %d/%d in use, %d open, waited %d times (%s); %d files, %d goroutines",
				c.InUse, c.Max, c.Open, c.Waits, c.Waited.Round(time.Millisecond), openFiles(), runtime.NumGoroutine())
			if len(who) > 0 {
				s.logf("load: waiting for a connection, as seen every %s: %s", peek, topWaiters(who, 8))
				clear(who)
			}
			waits, last = c.Waits, now
		}
	}
}

// waiters adds to who the goroutines waiting for a database connection now, by the code that asks.
func waiters(who map[string]int) {
	recs := make([]runtime.StackRecord, runtime.NumGoroutine()+64)
	n, ok := runtime.GoroutineProfile(recs)
	if !ok {
		return // more were started meanwhile: the next look
	}
	for _, r := range recs[:n] {
		if at := waiterOf(r.Stack()); at != "" {
			who[at]++
		}
	}
}

// waiterOf is the code a goroutine with this stack asks the database from, innermost first
// ("store.(*Store).Kept < server.(*Server).farOf < …"); "" if it waits for no connection.
func waiterOf(stack []uintptr) string {
	const ours, depth = "/iridium/internal/", 5
	var at []string
	waiting := false
	for frames := runtime.CallersFrames(stack); ; {
		f, more := frames.Next()
		switch _, name, in := strings.Cut(f.Function, ours); {
		case f.Function == "database/sql.(*DB).conn":
			waiting = true
		case waiting && in:
			at = append(at, name)
		}
		if !more || len(at) == depth {
			return strings.Join(at, " < ")
		}
	}
}

// topWaiters is the n most seen of who, most first.
func topWaiters(who map[string]int, n int) string {
	keys := slices.SortedFunc(maps.Keys(who), func(a, b string) int {
		return cmp.Or(cmp.Compare(who[b], who[a]), cmp.Compare(a, b))
	})
	out := make([]string, 0, n)
	for _, k := range keys[:min(n, len(keys))] {
		out = append(out, fmt.Sprintf("%d %s", who[k], k))
	}
	return strings.Join(out, "; ")
}
