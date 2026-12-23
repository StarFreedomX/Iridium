package server

import (
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

func TestLatencyMoved(t *testing.T) {
	t.Parallel()
	ms := time.Millisecond
	for _, c := range []struct {
		was, now time.Duration
		want     bool
	}{
		{40 * ms, 45 * ms, false},   // under the step
		{40 * ms, 70 * ms, true},    // by a quarter and the step
		{200 * ms, 230 * ms, false}, // the step, not a quarter
		{290 * ms, 310 * ms, true},  // crossing SlowRTT
		{0, 40 * ms, true},          // the first one
	} {
		if got := latencyMoved(c.was, c.now); got != c.want {
			t.Errorf("latencyMoved(%v, %v) = %v, want %v", c.was, c.now, got, c.want)
		}
	}
}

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
		{"slow now", seenRTT{a, 290 * ms}, seenRTT{a, 310 * ms}, 0, true},
		{"moved, told just now", seenRTT{a, 163 * ms}, seenRTT{a, 105 * ms}, 10 * time.Second, false},
		{"moved, a minute on", seenRTT{a, 163 * ms}, seenRTT{a, 105 * ms}, time.Minute, true},
		{"as it was", seenRTT{a, 110 * ms}, seenRTT{a, 114 * ms}, time.Hour, false},
	} {
		if got := tellRTT(map[string]seenRTT{"m": c.was}, map[string]seenRTT{"m": c.now}, c.since); got != c.want {
			t.Errorf("%s: told %v, want %v", c.name, got, c.want)
		}
	}
	if tellRTT(map[string]seenRTT{"gone": {a, 5 * ms}}, map[string]seenRTT{}, time.Hour) {
		t.Error("one gone is told by its own connection's end, not here")
	}
}
