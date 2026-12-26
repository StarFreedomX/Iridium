package pi

import (
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
)

// A model call that failed (pi's stopReason error) is told at the turn's end, before it; one
// retried after it that answers is not.
func TestTurnFailed(t *testing.T) {
	run := func(lines ...string) []agent.Event {
		var evs []agent.Event
		d := New(Options{Logf: t.Logf, Emit: func(e agent.Event) { evs = append(evs, e) }})
		for _, l := range append([]string{`{"type":"agent_start"}`}, lines...) {
			d.Feed([]byte(l), false)
		}
		return evs
	}
	failed := `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"429: rate limit"}}`
	answered := `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"ok"}],"stopReason":"stop"}}`
	settled := `{"type":"agent_settled"}`
	evs := run(failed, settled)
	f, e := -1, -1
	for i, ev := range evs {
		switch v := ev.(type) {
		case agent.TurnFailed:
			if v.Why != "429: rate limit" {
				t.Errorf("why %q", v.Why)
			}
			f = i
		case agent.TurnEnd:
			e = i
		}
	}
	if f < 0 || e < 0 || f > e {
		t.Errorf("failed at %d, end at %d: %#v", f, e, evs)
	}
	for _, ev := range run(failed, answered, settled) {
		if _, ok := ev.(agent.TurnFailed); ok {
			t.Errorf("a retry answered, still told failed")
		}
	}
}

func TestQuotaHit(t *testing.T) {
	run := func(replay bool, lines ...string) []agent.Event {
		var evs []agent.Event
		d := New(Options{Logf: t.Logf, Emit: func(e agent.Event) { evs = append(evs, e) }})
		for _, l := range append([]string{`{"type":"agent_start"}`}, lines...) {
			d.Feed([]byte(l), replay)
		}
		return evs
	}
	pad := strings.Repeat("x", 600)
	quotaAt := `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"429: {\"error\":{\"type\":\"usage_limit_reached\",\"message\":\"` + pad + `\",\"resets_at\":1798165231}}"}}`
	quotaIn := `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"{\"type\":\"usage_limit_reached\",\"resets_in_seconds\":120}"}}`
	quotaBare := `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"{\"type\":\"usage_limit_reached\"}"}}`
	plain429 := `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":"429: rate limit"}}`
	spoken := `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"working"}],"stopReason":"toolUse"}}`
	toolStart := `{"type":"tool_execution_start","toolCallId":"t1","toolName":"read","args":{}}`
	toolEnd := `{"type":"tool_execution_end","toolCallId":"t1","toolName":"read"}`
	answered := `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"ok"}],"stopReason":"stop"}}`
	settled := `{"type":"agent_settled"}`

	checkOrder := func(name string, evs []agent.Event, wantCount int, wantResets int64) {
		t.Helper()
		q, f, e, count := -1, -1, -1, 0
		for i, ev := range evs {
			switch v := ev.(type) {
			case agent.QuotaHit:
				count++
				q = i
				if !v.Exhausted {
					t.Fatalf("%s: expected Exhausted=true", name)
				}
				if wantResets >= 0 && v.ResetsAt != wantResets {
					t.Fatalf("%s: ResetsAt=%d, want %d", name, v.ResetsAt, wantResets)
				}
			case agent.TurnFailed:
				f = i
			case agent.TurnEnd:
				e = i
			}
		}
		if count != wantCount {
			t.Fatalf("%s: QuotaHit count=%d, want %d (%#v)", name, count, wantCount, evs)
		}
		if wantCount > 0 && !(q >= 0 && f > q && e > f) {
			t.Fatalf("%s: bad order quota=%d failed=%d end=%d", name, q, f, e)
		}
	}

	// Exhausted at turn start (with >500-char error JSON).
	checkOrder("start", run(false, quotaAt, settled), 1, 1798165231000)
	// Exhausted mid-turn after speech and tool use.
	checkOrder("mid-turn", run(false, spoken, toolStart, toolEnd, quotaAt, settled), 1, 1798165231000)
	// Fallback to resets_in_seconds.
	before := time.Now()
	evsIn := run(false, quotaIn, settled)
	after := time.Now()
	checkOrder("resets_in_seconds", evsIn, 1, -1)
	for _, ev := range evsIn {
		if q, ok := ev.(agent.QuotaHit); ok {
			minAt := before.Add(120 * time.Second).UnixMilli()
			maxAt := after.Add(120 * time.Second).UnixMilli()
			if q.ResetsAt < minAt || q.ResetsAt > maxAt {
				t.Fatalf("resets_in_seconds=%d not in [%d, %d]", q.ResetsAt, minAt, maxAt)
			}
		}
	}
	// Missing reset fields reports 0.
	checkOrder("no-resets", run(false, quotaBare, settled), 1, 0)
	// Retry succeeded: not reported.
	checkOrder("retried-ok", run(false, quotaAt, answered, settled), 0, 0)
	// Plain 429: not reported.
	checkOrder("plain-429", run(false, plain429, settled), 0, 0)
	// Replay: not reported.
	checkOrder("replay", run(true, quotaAt, settled), 0, 0)
}
