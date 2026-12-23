package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// Manual mode asked for one step outlives the daemon: the process taken up is still in it, and
// goes back to its own mode once the step is answered. A new process starts in the session's own.
func TestReleaseTakenUp(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	// The fake says at each handshake the mode it was started in: started in manual mode and put in
	// auto, it says manual to the daemon that takes it up, as Claude does after an approval's switch.
	id, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "hi", Mode: releaseMode}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	r.usageOf(1) // its turn over
	r.waitState(id, "its turn", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Last != nil })
	if err := r.m.SetMode(bg, id, "auto"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.m.AskApproval(bg, id, "npx is needed"); err != nil {
		t.Fatal(err)
	}
	r.again()
	r.waitState(id, "taken up in manual mode", func(s *api.SessionState) bool { return s.Live && s.Mode == releaseMode })
	if _, _, err := r.m.SendWith(bg, id, "please ASK", "网页", true); err != nil {
		t.Fatal(err)
	}
	s := r.waitState(id, "the step", func(s *api.SessionState) bool { return len(s.Asks) == 1 })
	if s.Mode != releaseMode {
		t.Errorf("the step asked in %s mode", s.Mode)
	}
	if err := r.m.Answer(bg, id, api.Answer{RequestID: s.Asks[0].RequestID, Kind: "permission", Allow: true}); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "auto again", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Mode == "auto" })

	if _, err := r.m.AskApproval(bg, id, "npx again"); err != nil {
		t.Fatal(err)
	}
	if err := r.m.Stop(bg, id); err != nil {
		t.Fatal(err)
	}
	if _, err := r.m.Send(bg, id, "again", "网页"); err != nil {
		t.Fatal(err)
	}
	s = r.waitState(id, "the new process", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && said(s, "ok: again") })
	if s.Mode != "auto" {
		t.Errorf("a new process in %s mode", s.Mode)
	}
}

// One step asked (approval.go): manual mode at once, no ask for it; the next step asked carries
// the reason; answered either way, auto mode again; only Claude, a reason, not manual already.
func TestApprovalOneStep(t *testing.T) {
	t.Parallel()
	for _, allow := range []bool{true, false} {
		r := newRig(t, nil)
		id, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "hi", Mode: "auto"}, "网页")
		if err != nil {
			t.Fatal(err)
		}
		r.waitState(id, "its turn", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Last != nil })
		st, err := r.m.AskApproval(bg, id, "  npx is needed\n to build ")
		if err != nil || st.State != "manual" || st.Prev != "auto" {
			t.Fatalf("asked: %+v %v", st, err)
		}
		s := r.waitState(id, "manual", func(s *api.SessionState) bool { return s.Mode == releaseMode })
		if len(s.Asks) != 0 {
			t.Fatalf("an ask for the switch: %+v", s.Asks)
		}
		if again, err := r.m.AskApproval(bg, id, "still npx"); err != nil || again.State != "manual" {
			t.Fatalf("asked again before its step: %+v %v", again, err)
		}
		if _, _, err := r.m.SendWith(bg, id, "please ASK", "网页", true); err != nil {
			t.Fatal(err)
		}
		s = r.waitState(id, "the step", func(s *api.SessionState) bool { return len(s.Asks) == 1 })
		if a := s.Asks[0]; a.Kind != "permission" || a.Description != "still npx" {
			t.Fatalf("the step: %+v", a)
		}
		if err := r.m.Answer(bg, id, api.Answer{RequestID: s.Asks[0].RequestID, Kind: "permission", Allow: allow}); err != nil {
			t.Fatal(err)
		}
		r.waitState(id, "auto again", func(s *api.SessionState) bool { return s.Mode == "auto" && len(s.Asks) == 0 })
		if _, err := os.Stat(filepath.Join(r.m.holdRoot(), id, fileRelease)); !os.IsNotExist(err) {
			t.Errorf("allow %v: over, still on disk: %v", allow, err)
		}
	}
	r := newRig(t, nil)
	id, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "hi", Mode: "manual"}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "its turn", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Last != nil })
	for _, reason := range []string{" ", "x"} {
		if _, err := r.m.AskApproval(bg, id, reason); !errors.Is(err, ErrBadRequest) {
			t.Errorf("%q in manual mode: %v", reason, err)
		}
	}
	if cid, err := r.m.Create(bg, api.NewSession{Agent: api.AgentCodex, Cwd: r.cwd}, "网页"); err == nil {
		if _, err := r.m.AskApproval(bg, cid, "x"); !errors.Is(err, ErrBadRequest) {
			t.Errorf("codex: %v", err)
		}
	}
}
