package agy

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
)

// The turn's prompt answered with an error (an API's): the turn ends, told failed before it.
func TestTurnFailed(t *testing.T) {
	r := newRig(t)
	r.open("auto")
	r.take()
	send(t, r.d, "in-1", "hi")
	r.next("session/prompt")
	r.feed(
		upd(`{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"Let me"}}`),
		`{"jsonrpc":"2.0","error":{"code":-32603,"message":"RESOURCE_EXHAUSTED: quota"},"id":"in-1"}`,
	)
	evs := r.take()
	f, e := -1, -1
	for i, ev := range evs {
		switch v := ev.(type) {
		case agent.TurnFailed:
			if v.Why != "RESOURCE_EXHAUSTED: quota" {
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
}

func TestQuotaHit(t *testing.T) {
	msg := func(text string) string {
		raw, _ := json.Marshal(text)
		return upd(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":` + string(raw) + `}}`)
	}
	endTurn := func(id string) string {
		return `{"jsonrpc":"2.0","result":{"stopReason":"end_turn"},"id":"` + id + `"}`
	}
	findQuota := func(evs []agent.Event) (agent.QuotaHit, int) {
		var last agent.QuotaHit
		n := 0
		for _, ev := range evs {
			if q, ok := ev.(agent.QuotaHit); ok {
				last = q
				n++
			}
		}
		return last, n
	}
	quotaLine := "\n⚠ Individual quota reached. Please try again later. Resets in 13h49m19s.\n"
	wantDur := 13*time.Hour + 49*time.Minute + 19*time.Second

	// Standalone quota line ends turn with QuotaHit before TurnEnd.
	r := newRig(t)
	r.open("auto")
	r.take()
	send(t, r.d, "in-1", "hi")
	r.next("session/prompt")
	before := time.Now()
	r.feed(msg(quotaLine), endTurn("in-1"))
	after := time.Now()
	evs := r.take()
	q, n := findQuota(evs)
	if n != 1 || !q.Exhausted {
		t.Fatalf("standalone: got %d quota events (%+v) in %#v", n, q, evs)
	}
	if minAt, maxAt := before.Add(wantDur).UnixMilli(), after.Add(wantDur).UnixMilli(); q.ResetsAt < minAt || q.ResetsAt > maxAt {
		t.Fatalf("standalone: ResetsAt=%d not in [%d, %d]", q.ResetsAt, minAt, maxAt)
	}
	qIdx, eIdx := -1, -1
	for i, ev := range evs {
		if _, ok := ev.(agent.QuotaHit); ok {
			qIdx = i
		}
		if _, ok := ev.(agent.TurnEnd); ok {
			eIdx = i
		}
	}
	if qIdx < 0 || eIdx < 0 || qIdx > eIdx {
		t.Fatalf("standalone: quota at %d, end at %d", qIdx, eIdx)
	}

	// After tool call in the same turn.
	send(t, r.d, "in-2", "work")
	r.next("session/prompt")
	r.feed(
		upd(`{"sessionUpdate":"tool_call","toolCallId":"t1","title":"read","rawInput":{}}`),
		upd(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"completed","content":[]}`),
		msg(quotaLine),
		endTurn("in-2"),
	)
	if q, n := findQuota(r.take()); n != 1 || !q.Exhausted {
		t.Fatalf("after-tool: got %d (%+v)", n, q)
	}

	// Variation selector U+FE0F on warning sign is also accepted.
	send(t, r.d, "in-vs16", "hi")
	r.next("session/prompt")
	r.feed(msg("\n⚠️ Individual quota reached. Please try again later. Resets in 2h30m.\n"), endTurn("in-vs16"))
	if q, n := findQuota(r.take()); n != 1 || !q.Exhausted {
		t.Fatalf("variation-selector: got %d (%+v)", n, q)
	}

	// A user message inserted mid-turn after the quota line clears the previous step marker.
	send(t, r.d, "in-mid-user", "hi")
	r.next("session/prompt")
	r.feed(
		msg(quotaLine),
		upd(`{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"follow up"}}`),
		endTurn("in-mid-user"),
	)
	if q, n := findQuota(r.take()); n != 0 {
		t.Fatalf("mid-turn-user: unexpected QuotaHit %+v", q)
	}

	// Quoted, multiline, backticked, extra-text, and unparseable cases do not trigger.
	for _, tc := range []struct {
		name, text string
	}{
		{"multiline", "Observed:\n⚠ Individual quota reached. Resets in 1h.\nContinuing."},
		{"trailing-note", "⚠ Individual quota reached. Resets in 1h. Then I retried."},
		{"backticked", "\x60⚠ Individual quota reached. Resets in 1h.\x60"},
		{"unparseable", "⚠ Individual quota reached. Resets in soon."},
		{"zero-duration", "⚠ Individual quota reached. Resets in 0s."},
	} {
		send(t, r.d, "in-"+tc.name, "check")
		r.next("session/prompt")
		r.feed(msg(tc.text), endTurn("in-"+tc.name))
		if q, n := findQuota(r.take()); n != 0 {
			t.Fatalf("%s: unexpected QuotaHit %+v", tc.name, q)
		}
	}

	// Quota line followed by a tool call is not the final step.
	send(t, r.d, "in-tool-after", "check")
	r.next("session/prompt")
	r.feed(
		msg(quotaLine),
		upd(`{"sessionUpdate":"tool_call","toolCallId":"t2","title":"read","rawInput":{}}`),
		upd(`{"sessionUpdate":"tool_call_update","toolCallId":"t2","status":"completed","content":[]}`),
		endTurn("in-tool-after"),
	)
	if q, n := findQuota(r.take()); n != 0 {
		t.Fatalf("tool-after-quota: unexpected QuotaHit %+v", q)
	}

	// Replay does not emit QuotaHit.
	r.d.ReplayInput([]byte(`{"jsonrpc":"2.0","method":"session/prompt","params":{"prompt":[{"type":"text","text":"old"}]},"id":"in-rep"}`))
	r.d.Feed([]byte(msg(quotaLine)), true)
	r.d.Feed([]byte(endTurn("in-rep")), true)
	if q, n := findQuota(r.take()); n != 0 {
		t.Fatalf("replay: unexpected QuotaHit %+v", q)
	}

	// History loading (d.loading) does not emit QuotaHit.
	r.d.mu.Lock()
	r.d.loading = true
	r.d.mu.Unlock()
	r.feed(msg(quotaLine), endTurn("in-load"))
	r.d.mu.Lock()
	r.d.loading = false
	r.d.mu.Unlock()
	if q, n := findQuota(r.take()); n != 0 {
		t.Fatalf("loading: unexpected QuotaHit %+v", q)
	}

	// OpenCode sharing this driver is unaffected.
	rOC := newRig(t)
	rOC.d = New(Options{OpenCode: true, Emit: rOC.emit, Logf: t.Logf})
	prog, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rOC.d.Spawn(agent.SpawnOptions{Program: prog, Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	rOC.d.Attach(rOC.write, 1)
	rOC.answer(rOC.next("initialize"), `{"protocolVersion":1}`)
	rOC.answer(rOC.next("session/new"), `{"sessionId":"ses_oc"}`)
	rOC.opened()
	rOC.take()
	send(t, rOC.d, "oc-1", "hi")
	rOC.next("session/prompt")
	rOC.feed(msg(quotaLine), endTurn("oc-1"))
	if q, n := findQuota(rOC.take()); n != 0 {
		t.Fatalf("opencode: unexpected QuotaHit %+v", q)
	}
}
