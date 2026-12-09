package session

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A release ends with the turn under way at it, or with a turn begun after it; the mode goes
// back only if it is still the release's.
func TestReleaseOver(t *testing.T) {
	t.Parallel()
	at := time.Now()
	h := &Hosted{mode: releaseMode, turnAt: at.Add(-time.Minute)}
	h.rel = &released{prev: "auto", at: at}
	if m := h.releaseOverLocked(); m != "" || h.rel == nil {
		t.Errorf("a turn before it, none under way: %q", m)
	}
	h.rel.during = true
	if m := h.releaseOverLocked(); m != "auto" || h.rel != nil {
		t.Errorf("the turn under way at it: %q", m)
	}
	h.rel, h.turnAt = &released{prev: "auto", at: at}, at.Add(time.Second)
	if m := h.releaseOverLocked(); m != "auto" {
		t.Errorf("a turn after it: %q", m)
	}
	h.rel, h.mode = &released{prev: "auto", at: at, during: true}, "plan"
	if m := h.releaseOverLocked(); m != "" || h.rel != nil {
		t.Errorf("mode changed meanwhile: %q", m)
	}
}

// A release is kept on disk: the process taken up in manual mode goes on with it, its steps
// as they were left; a new process, or one back in its own mode, ends it.
func TestReleaseTakenUp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	h := &Hosted{dir: dir, proc: 3, mode: releaseMode}
	h.setRelLocked(&released{prev: "auto", at: time.Now(), left: 2})

	m := &Manager{o: Options{Logf: t.Logf}}
	h2 := &Hosted{m: m, dir: dir, turn: agent.Idle}
	h2.helloReleaseLocked(3, "default")
	if h2.rel == nil || h2.rel.prev != "auto" || h2.mode != releaseMode || h2.rel.during || h2.rel.left != 2 {
		t.Fatalf("taken up: %+v %s", h2.rel, h2.mode)
	}
	h2.turnAt = time.Now().Add(time.Second)
	if mode := h2.releaseOverLocked(); mode != "auto" {
		t.Fatalf("taken up, then a turn: %q", mode)
	}
	if _, err := os.Stat(filepath.Join(dir, fileRelease)); !os.IsNotExist(err) {
		t.Fatalf("over, still on disk: %v", err)
	}

	for _, c := range []struct {
		proc int
		mode string
	}{{4, "default"}, {3, "auto"}} {
		h.setRelLocked(&released{prev: "auto", at: time.Now()})
		h3 := &Hosted{m: m, dir: dir, mode: c.mode}
		h3.helloReleaseLocked(c.proc, c.mode)
		if h3.rel != nil || h3.mode != c.mode {
			t.Errorf("process %d in %s: %+v %s", c.proc, c.mode, h3.rel, h3.mode)
		}
		if _, err := os.Stat(filepath.Join(dir, fileRelease)); !os.IsNotExist(err) {
			t.Errorf("process %d in %s: still on disk", c.proc, c.mode)
		}
	}
}

// A step auto mode denied is a failed call, nothing more: no card, the session idle after.
func TestDeniedIsFailed(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	id, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "go DENIED", Mode: "auto"}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the turn's end", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Last != nil })
	var call *api.Block
	for _, b := range r.messages(id) {
		if b.ID == "toolu_denied" && b.Kind == api.BlockKindTool {
			call = &b
		}
	}
	if call == nil || call.Result == nil || !call.Result.Error {
		t.Fatalf("the denied call: %+v", call)
	}
	// The agent is told a person may confirm it: into the turn, or with its next input.
	want := assemble.AutoDenied(id)
	told := func() bool {
		if hs, ok := r.m.TakeHints(id); ok {
			return slices.Contains(hs, want)
		}
		ins, _ := r.m.o.Store.Injections(id, 50)
		return slices.ContainsFunc(ins, func(in store.Injection) bool { return strings.Contains(in.Record, "/confirm") })
	}
	for i := 0; !told(); i++ {
		if i == 100 {
			t.Fatal("the agent was not told it may ask to confirm")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(want, "internal/sessions/"+id+"/confirm") {
		t.Fatal(want)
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
