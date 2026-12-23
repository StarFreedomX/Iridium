package dsh

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
)

// A dsh turn that ends in an error is told at the run's end, before it, its message its words
// (dsh's record does not keep them); a later turn of the run that completes clears it.
func TestTurnFailed(t *testing.T) {
	run := func(reasons ...string) []agent.Event {
		var evs []agent.Event
		d := New(Options{Logf: t.Logf, Emit: func(e agent.Event) { evs = append(evs, e) }})
		d.Attach(func([]byte) error { return nil }, 1)
		d.Feed([]byte(`{"jsonrpc":"2.0","method":"session.status","params":{"sessionId":"S","status":"running"}}`), false)
		for _, r := range reasons {
			d.Feed([]byte(`{"jsonrpc":"2.0","method":"session.event","params":{"sessionId":"S","event":{"type":"turn/end","data":{"turn":1,"reason":`+r+`}}}}`), false)
		}
		d.Feed([]byte(`{"jsonrpc":"2.0","method":"session.status","params":{"sessionId":"S","status":"idle"}}`), false)
		return evs
	}
	failedOf := func(evs []agent.Event) (string, bool) {
		for i, ev := range evs {
			if f, ok := ev.(agent.TurnFailed); ok {
				for _, later := range evs[i:] {
					if _, ok := later.(agent.TurnEnd); ok {
						return f.Why, true
					}
				}
				t.Errorf("told failed after the end")
			}
		}
		return "", false
	}
	if why, ok := failedOf(run(`{"kind":"error","error":{"message":"Mistral API error (520)","code":"x"}}`)); !ok || why != "Mistral API error (520)" {
		t.Errorf("error: %q %v", why, ok)
	}
	if _, ok := failedOf(run(`{"kind":"error","error":{"message":"x"}}`, `{"kind":"completed"}`)); ok {
		t.Errorf("a later turn completed, still told failed")
	}
	if _, ok := failedOf(run(`{"kind":"interrupted"}`)); ok {
		t.Errorf("stopped told as failed")
	}
}
