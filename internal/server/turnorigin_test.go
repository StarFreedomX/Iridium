package server

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A turn an agent begins itself is whose input it was given last, after a restart too (kept, not
// its opener's: #1164, another Iridium's agent here became that Iridium's own).
func TestSelfBegunKept(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "first"}) // opened by one person
	l.waitReply("web", ch, "ok: first")
	id := l.agentOf(ch)
	other := l.s.webWho(l.addPanel("other"), "other")
	l.s.noteInput(id, "", other) // given input by another, last
	l.s.turns.mu.Lock()
	delete(l.s.turns.last, id) // as after a restart
	l.s.turns.mu.Unlock()
	if o, ok := l.s.selfBegun(id); !ok || o.App != other.App || o.Login != other.Login {
		t.Fatalf("its own turn after a restart: %+v, not %+v", o, other)
	}
}
