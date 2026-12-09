package session

import (
	"errors"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A name the user gave stays over the title and the agent's, and a /clear passes it on.
func TestGivenNameStays(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	c, _ := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "hi"}, "网页")
	if err := r.store.SetAgentName(c, "agent's"); err != nil {
		t.Fatal(err)
	}
	if err := r.store.SetName(c, "mine"); err != nil {
		t.Fatal(err)
	}
	if err := r.store.SetAgentName(c, "agent's again"); !errors.Is(err, store.ErrUserNamed) {
		t.Errorf("the agent over the user's: %v", err)
	}
	r.waitState(c, "the reply", func(s *api.SessionState) bool { return said(s, "ok: hi") && s.Status == api.StatusIdle })
	if st, err := r.m.State(c); err != nil || st.Session.Name != "mine" {
		t.Fatalf("named mine, said hi: %q: %v", st.Session.Name, err)
	}
	n, err := r.m.Clear(bg, c, "网页")
	if err != nil {
		t.Fatal(err)
	}
	if over, _ := r.store.Overlays(); over[n].Name != "mine" || over[n].AgentNamed {
		t.Errorf("cleared: %+v", over[n])
	}
}
