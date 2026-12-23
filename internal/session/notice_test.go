package session

import "testing"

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
