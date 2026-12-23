package session

import (
	"slices"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
)

// A turn going on across a restart keeps its id, whichever notice of it comes first; one that is
// over does not lend it to the next.
func TestTurnKeepsID(t *testing.T) {
	stamp := func(ts *Turns, k NoticeKind) string {
		n := Notice{Session: "s", Kind: k}
		ts.Stamp(&n)
		return n.Turn
	}
	for _, k := range []NoticeKind{NoticeMessage, NoticeWriting, NoticeTool, NoticeUserRecorded, NoticeTurnEnd, NoticeEnded} {
		var ts Turns
		ts.Before("s", "T1")
		if got := stamp(&ts, k); got != "T1" {
			t.Errorf("%s first: turn %q, want T1", k, got)
		}
		stamp(&ts, NoticeTurnEnd)
		if got := stamp(&ts, NoticeTool); got == "T1" || got == "" {
			t.Errorf("after its end (%s first): turn %q", k, got)
		}
	}

	// Known to go on as it is taken up: an input taken before it does anything is its own.
	var on Turns
	on.Before("s", "T1")
	on.GoesOn("s")
	if a, b := stamp(&on, NoticeTaken), stamp(&on, NoticeTool); a != "T1" || b != "T1" {
		t.Errorf("going on: taken by %q, at work as %q", a, b)
	}

	// Over while nobody listened: another turn is another, and what it takes its own.
	var over Turns
	over.Before("s", "T1")
	in := stamp(&over, NoticeTaken)
	if start, tool := stamp(&over, NoticeTurnStart), stamp(&over, NoticeTool); in == "T1" || start != in || tool != in {
		t.Errorf("the next turn: taken by %q, began as %q, at work as %q", in, start, tool)
	}
	stamp(&over, NoticeTurnEnd)
	if got := stamp(&over, NoticeTool); got == "T1" {
		t.Error("a turn long over goes on")
	}
}

// As a turn's start is told the session is at work already: a command sent on hearing of it waits
// for the turn's end, and is not written into it.
func TestTurnStartToldAtWork(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	told := make(chan api.Status, 1)
	r.m.Watch(func(n Notice) {
		if n.Kind == NoticeTurnStart {
			st, err := r.m.State(n.Session)
			if err != nil {
				t.Error(err)
				return
			}
			told <- st.Status
		}
	})
	if _, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "one"}, "web"); err != nil {
		t.Fatal(err)
	}
	if got := <-told; got != api.StatusRunning {
		t.Fatalf("as its turn's start is told: %s", got)
	}
}

// An input given once the agent's turn is over, before that is heard of: it is told taken by the
// turn it begins, and the one before ends with it waiting (else its call is closed with that
// turn's, and its answer said nowhere).
func TestGivenAsTurnEnds(t *testing.T) {
	t.Parallel()
	const second = "11111111-2222-4333-8444-555555555555"
	var r *rig
	var once sync.Once
	r = newRig(t, func(_ *config.Config, o *Options) {
		o.OnEvent = func(id string, e agent.Event) {
			if s, ok := e.(agent.StateChange); ok && s.State == agent.Idle {
				once.Do(func() {
					if _, _, err := r.m.SendAs(bg, id, second, "two", Call{From: "web"}, true); err != nil {
						t.Error(err)
					}
				})
			}
		}
	})
	over := make(chan struct{})
	var ends, starts []Notice
	var taken []string         // the turns it was told taken by
	r.m.Watch(func(n Notice) { // one at a time, in order
		switch {
		case n.Kind == NoticeTaken && n.Text == second:
			taken = append(taken, n.Turn)
		case n.Kind == NoticeTurnStart:
			starts = append(starts, n)
		case n.Kind == NoticeTurnEnd:
			if ends = append(ends, n); len(ends) == 2 {
				close(over)
			}
		}
	})
	if _, err := r.m.Create(bg, api.NewSession{Cwd: r.cwd, Text: "one"}, "web"); err != nil {
		t.Fatal(err)
	}
	<-over
	if !slices.Contains(ends[0].Waiting, second) || len(ends[1].Waiting) != 0 {
		t.Errorf("waiting as the turns ended: %v, then %v", ends[0].Waiting, ends[1].Waiting)
	}
	if starts[1].Input != second || len(taken) == 0 || taken[len(taken)-1] != starts[1].Turn {
		t.Errorf("told taken by %v, the turns %s (%s), %s (%s)", taken, starts[0].Turn, starts[0].Input, starts[1].Turn, starts[1].Input)
	}
}
