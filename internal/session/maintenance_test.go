package session

import (
	"errors"
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
)

// Before an agent's program is replaced its idle processes are stopped, once a person has agreed,
// and none starts meanwhile. One at work, or with a message waiting for it, is never stopped.
func TestProgramMaintenance(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	ctx := t.Context()
	id, err := r.m.Create(ctx, api.NewSession{Cwd: r.cwd, Text: "BUSY"}, "web")
	if err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the turn", func(s *api.SessionState) bool { return s.Status == api.StatusRunning })
	ran := false
	run := func() error {
		ran = true
		if st, err := r.m.State(id); err != nil || st.Live {
			t.Errorf("not stopped: %+v %v", st, err)
		}
		if _, err := r.m.Send(ctx, id, "meanwhile", "web"); !errors.Is(err, errMaintaining) {
			t.Errorf("started during maintenance: %v", err)
		}
		return nil
	}
	refused := func(what string, confirmed bool) {
		t.Helper()
		if err := r.m.Maintain(ctx, api.AgentClaude, confirmed, run); err == nil || ran {
			t.Fatalf("%s: not refused (%v)", what, err)
		}
		if st, err := r.m.State(id); err != nil || !st.Live {
			t.Fatalf("%s: stopped: %+v %v", what, st, err)
		}
	}
	refused("at work", true)
	waiting, queued, err := r.m.SendWith(ctx, id, "next", "web", false)
	if err != nil || !queued {
		t.Fatalf("queued %v: %v", queued, err)
	}
	if err := r.m.Interrupt(ctx, id); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "idle, a message paused", func(s *api.SessionState) bool {
		return s.Status == api.StatusIdle && len(s.Queue) == 1 && s.Queue[0].Paused
	})
	refused("a message waiting", true)
	if err := r.m.DeleteQueued(id, waiting); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "idle", func() bool { _, idle := r.m.ProgramUse(api.AgentClaude); return len(idle) == 1 })
	refused("not agreed to", false)
	if err := r.m.Maintain(ctx, api.AgentClaude, true, run); err != nil || !ran {
		t.Fatalf("ran %v: %v", ran, err)
	}
	if _, err := r.m.Send(ctx, id, "after", "web"); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the reply after", func(s *api.SessionState) bool { return said(s, "ok: after") })
}

// A message its agent has been given and has not begun on counts as at work.
func TestProgramMaintenanceGiven(t *testing.T) {
	r := newRig(t, nil)
	id := NewInputID()
	h := r.m.newHosted(meta{ID: id, Agent: api.AgentOpenCode, Cwd: r.cwd})
	h.drv = &followupDriver{Driver: h.drv, sent: make(chan string, 1)}
	h.live, h.turn = true, agent.Idle
	h.caught.Store(true)
	h.ready = make(chan struct{})
	close(h.ready)
	r.m.mu.Lock()
	r.m.hosted[id] = h
	r.m.mu.Unlock()
	h.show()
	if busy, idle := r.m.ProgramUse(api.AgentOpenCode); busy != 0 || len(idle) != 1 {
		t.Fatalf("before: %d busy, %d idle", busy, len(idle))
	}
	if _, queued, err := r.m.SendAs(t.Context(), id, NewInputID(), "one", Call{Channel: "ch", Seq: 1}, true); err != nil || queued {
		t.Fatalf("sent: queued %v, %v", queued, err)
	}
	if busy, idle := r.m.ProgramUse(api.AgentOpenCode); busy != 1 || len(idle) != 0 {
		t.Fatalf("given: %d busy, %d idle", busy, len(idle))
	}
}
