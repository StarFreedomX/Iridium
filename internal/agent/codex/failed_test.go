package codex

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
)

// A Codex turn completed failed is told so, before its end.
func TestTurnFailed(t *testing.T) {
	var evs []agent.Event
	d := New(Options{Logf: t.Logf, Emit: func(e agent.Event) { evs = append(evs, e) }})
	d.Attach(func([]byte) error { return nil }, 1)
	openThread(d, "T")
	d.Feed([]byte(`{"method":"turn/started","params":{"threadId":"T","turn":{"id":"t1"}}}`), false)
	d.Feed([]byte(`{"method":"turn/completed","params":{"threadId":"T","turn":{"id":"t1","status":"failed","error":{"message":"unexpected status 401 Unauthorized","codexErrorInfo":"unauthorized"}}}}`), false)
	f, e := -1, -1
	for i, ev := range evs {
		switch v := ev.(type) {
		case agent.TurnFailed:
			if v.Why != "unexpected status 401 Unauthorized" {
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
