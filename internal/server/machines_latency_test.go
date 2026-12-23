package server

import (
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

// The pages are told a computer's round trip as it connects, as soon as it becomes slow, and
// otherwise when it has moved, not more often than LatencyTold.
func TestTellRTT(t *testing.T) {
	const ms = time.Millisecond
	a, b := new(wire.Conn), new(wire.Conn)
	for _, c := range []struct {
		name     string
		was, now seenRTT
		since    time.Duration
		want     bool
	}{
		{"a connection's first", seenRTT{}, seenRTT{a, 5 * ms}, 0, true},
		{"connected again", seenRTT{a, 5 * ms}, seenRTT{b, 5 * ms}, 0, true},
		{"slow now", seenRTT{a, SlowRTT - ms}, seenRTT{a, SlowRTT + ms}, 0, true},
		{"moved, told just now", seenRTT{a, 163 * ms}, seenRTT{a, 105 * ms}, LatencyTold - time.Second, false},
		{"moved, told long enough ago", seenRTT{a, 163 * ms}, seenRTT{a, 105 * ms}, LatencyTold, true},
		{"as it was", seenRTT{a, 110 * ms}, seenRTT{a, 111 * ms}, time.Hour, false},
	} {
		if got := tellRTT(map[string]seenRTT{"m": c.was}, map[string]seenRTT{"m": c.now}, c.since); got != c.want {
			t.Errorf("%s: told %v, want %v", c.name, got, c.want)
		}
	}
	if tellRTT(map[string]seenRTT{"gone": {a, 5 * ms}}, map[string]seenRTT{}, time.Hour) {
		t.Error("one gone is told by its own connection's end, not here")
	}
}
