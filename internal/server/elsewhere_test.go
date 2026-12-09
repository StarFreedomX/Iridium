package server

import (
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// An agent in two channels, at work for the first when the second calls it (kumo, 2026-12-07;
// it waited for the turn's end before): the second's message joins that turn at once, its channel
// named on it. All the agent writes in the turn is said in the first channel, which began it; the
// second it answers with message.create (a fake agent does not). Nothing of the first's is said
// in the second.
func TestCalledElsewhereJoinsTheTurn(t *testing.T) {
	t.Parallel()
	l := start(t)
	a := l.make(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Nick: "worker", Text: "first"})
	agent := l.memberIDs(a)[0]
	l.waitSaid("web", a, "ok: #", "first")
	b := l.make(200, "web", api.NewSession{Cwd: l.work})
	l.want(200, "web", "POST", "/v1/internal/channels/"+b+"/members", api.NewMember{Session: agent}, nil)
	l.idle(agent)

	// HOLD: at work till the next message joins it, then over a moment later (LONGWAIT's five
	// seconds were sat through).
	if code, _ := l.send("web", a, api.Send{Text: "the login bug HOLD"}); code != 200 {
		t.Fatalf("send in the first: %d", code)
	}
	l.running(agent)
	code, r := l.send("web", b, api.Send{Text: "@worker the deploy script"})
	if code != 200 || r.Queued {
		t.Fatalf("a message of another channel for an agent at work: %d %+v", code, r)
	}
	if code, r := l.send("web", a, api.Send{Text: "and the logout too"}); code != 200 || r.Queued {
		t.Fatalf("a message of the channel it works for: %d %+v", code, r)
	}
	l.waitSaid("web", a, "ok: #", "the login bug HOLD")
	l.waitSaid("web", a, "ok: #", "the deploy script")
	l.idle(agent)
	l.noCalls(agent)
	for _, m := range l.said("web", b) {
		if strings.Contains(m, "login bug") || strings.Contains(m, "logout") || strings.Contains(m, "ok: ") {
			t.Errorf("the turn's words in the second: %s", m)
		}
	}
}

// The turn it joined is stopped by a person: nothing of the other channel's is left waiting in the
// agent's queue.
func TestCalledElsewhereStopped(t *testing.T) {
	t.Parallel()
	l := start(t)
	a := l.make(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Nick: "worker", Text: "first"})
	agent := l.memberIDs(a)[0]
	l.waitSaid("web", a, "ok: #", "first")
	b := l.make(200, "web", api.NewSession{Cwd: l.work})
	l.want(200, "web", "POST", "/v1/internal/channels/"+b+"/members", api.NewMember{Session: agent}, nil)
	l.idle(agent)
	if code, _ := l.send("web", a, api.Send{Text: "the login bug LONGWAIT"}); code != 200 {
		t.Fatalf("send in the first: %d", code)
	}
	l.running(agent)
	if code, r := l.send("web", b, api.Send{Text: "@worker the deploy script"}); code != 200 || r.Queued {
		t.Fatalf("a message of another channel for an agent at work: %d %+v", code, r)
	}
	l.want(200, "web", "POST", "/v1/internal/sessions/"+agent+"/interrupt", nil, nil)
	l.idle(agent)
	l.noCalls(agent)
	var st api.SessionState
	if l.do("web", "GET", "/v1/internal/sessions/"+agent, nil, &st); len(st.Queue) != 0 {
		t.Errorf("left in its queue: %+v", st.Queue)
	}
}
