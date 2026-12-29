package relay

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/ctx/ledger"
	"github.com/kumoSleeping/iridium/internal/route"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

func TestQuotaRetry(t *testing.T) {
	for _, mode := range []string{"asking", "send-error", "offline"} {
		t.Run(mode, func(t *testing.T) {
			g := newRig(t)
			g.channel("c1", 1, "a")
			g.withFacts("a")
			g.r.putLedger("a", ledger.Session{Back: &ledger.Back{Channel: "c1", Seq: 1, Input: "orig", At: 1}})
			if l, _ := g.r.ledger.SessionLedger("a"); l.Back == nil {
				t.Fatal("missing fixture")
			}
			g.ss.mu.Lock()
			g.ss.states["a"].Status = api.StatusIdle
			g.ss.states["a"].Offline = mode == "offline"
			if mode == "asking" {
				g.ss.states["a"].Status = api.StatusWaiting
				g.ss.states["a"].Asks = []api.Ask{{RequestID: "q"}}
			}
			if mode == "send-error" {
				g.ss.fail["a"] = context.DeadlineExceeded
			}
			g.ss.mu.Unlock()
			g.r.quotaBack("a")
			l, _ := g.r.ledger.SessionLedger("a")
			if l.Back == nil || l.Back.ResumeInput == "" || len(g.ss.given("a")) != 0 || len(g.rt.Open("a")) != 0 {
				t.Fatal("continuation lost or delivered too soon")
			}
			g.ss.mu.Lock()
			g.ss.states["a"].Offline = false
			g.ss.states["a"].Status = api.StatusIdle
			g.ss.states["a"].Asks = nil
			delete(g.ss.fail, "a")
			g.ss.mu.Unlock()
			g.r.quotaBack("a")
			g.r.quotaBack("a")
			if got := g.ss.given("a"); len(got) != 1 || got[0].input != l.Back.ResumeInput {
				t.Fatal("retry not delivered exactly once with the saved ID")
			}
			if cur, _ := g.r.ledger.SessionLedger("a"); cur.Back != nil {
				t.Error("acknowledged input still pending")
			}
		})
	}
}

func TestOfflineSweep(t *testing.T) {
	for _, offline := range []bool{true, false} {
		g := newRig(t)
		g.channel("c1", 1, "a")
		if _, err := g.rt.Add(route.Call{Session: "a", Input: "orig", Channel: "c1", Turn: "t1", Seq: 1, Held: true, Tasks: []string{"job"}}); err != nil {
			t.Fatal(err)
		}
		if !g.rt.Lapsed("a", nil) {
			t.Fatal("no pending sweep")
		}
		g.ss.mu.Lock()
		g.ss.states["a"].Offline = offline
		g.ss.states["a"].Status = api.StatusIdle
		g.ss.mu.Unlock()
		g.r.sweepHeld("a")
		t.Logf("offline=%v open=%d", offline, len(g.rt.Open("a")))
		if offline != g.rt.Holds("a") {
			t.Error("lost pending report while offline")
		}
	}
}

// A second interrupted task must survive both an interjection and delivery
// of the first. Use the database ledger as on restart; drive retries by hand.
func TestContinuationReceipts(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 2, "a")
	g.channel("c2", 1, "a")
	g.withFacts("a")
	g.r.backs.close()
	g.r.ledger = g.st
	for _, c := range []route.Call{
		{Session: "a", Input: "first", Turn: "t1", Channel: "c1", Seq: 1},
		{Session: "a", Input: "aside", Turn: "t1", Channel: "c1", Seq: 2},
		{Session: "a", Input: "next", Turn: "t2", Channel: "c2", Seq: 1},
	} {
		if _, err := g.rt.Add(c); err != nil {
			t.Fatal(err)
		}
	}
	for _, turn := range []string{"t1", "t1", "t2"} {
		g.r.quotaNotice(session.Notice{Session: "a", Turn: turn, Resets: time.Now().Add(-time.Hour).UnixMilli()})
	}
	l, _ := g.st.SessionLedger("a")
	if b := l.Back; b == nil || b.Input != "first" || b.Seq != 2 || b.Next == nil || b.Next.Input != "next" || b.Next.Next != nil {
		t.Fatalf("lost or duplicate task: %+v", b)
	}
	if err := g.st.AddInput(store.Input{Session: "a", ID: l.Back.ResumeInput, State: "sent", Terminal: api.SystemID}); err != nil {
		t.Fatal(err)
	}
	g.r.quotaBack("a")
	if len(g.ss.given("a")) != 0 {
		t.Fatal("already accepted input replayed")
	}
	g.r.quotaBack("a")
	if got := g.ss.given("a"); len(got) != 1 || got[0].input != l.Back.Next.ResumeInput {
		t.Fatal("wrong successor")
	}
	if len(g.st.Backs()) != 0 {
		t.Fatal("pending after receipt")
	}
}

func TestUnmarkedBackgroundWork(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 0, "a")
	g.r.RequireTurnMark = true
	g.call("c1", "a", "build")
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTurnStart})
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTaken, Text: g.ss.given("a")[0].input})
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTool, Tool: "Agent"})
	g.notice("a", "t1", session.Notice{Kind: session.NoticeMessage, Text: "Running tests."})
	g.ss.mu.Lock()
	g.ss.states["a"].Tasks = []api.Task{{ID: "job"}}
	g.ss.states["a"].Status = api.StatusIdle
	g.ss.mu.Unlock()
	g.notice("a", "t1", session.Notice{Kind: session.NoticeTurnEnd})
	g.r.Settled(patience)
	if g.h.goingOn("a") != "c1" || len(g.ss.given("a")) != 1 {
		t.Fatal("unmarked task lost its work channel or got a second input")
	}
	g.h.GoesOn("a", "")
	g.r.startup.Store("a", true)
	st, _ := g.ss.State("a")
	g.r.ObserveState(*st)
	if g.h.goingOn("a") != "c1" {
		t.Fatal("lost task after restart")
	}
	g.ss.mu.Lock()
	g.ss.states["a"].Tasks = nil
	g.ss.mu.Unlock()
	g.rt.Lapsed("a", nil)
	g.r.sweepHeld("a")
	if g.h.goingOn("a") != "" || g.rt.Holds("a") {
		t.Fatal("completed task still shown as running")
	}
}

func TestApprovalAndTerminalContinuations(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 2, "a")
	g.withFacts("a")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.GrantEvent = func(string, string, string) string { return "granted" }
	g.r.TermEvent = func([]string, string, bool) string { return "ended" }
	g.r.EndGrants = func(string, string, string, int64) {}
	g.r.GrantCanResume = func(id, turn, grant, outcome string) bool {
		return id == "a" && turn == "t1" && grant == "allowed"
	}
	mayResume := true
	g.r.MayResumeGrant = func(id string, b ledger.Back) (bool, bool) {
		if id != "a" || b.Input != "first" || b.Turn != "t1" || b.Computer != "box" || !b.GrantShell {
			t.Fatal("approval changed its task or executor")
		}
		return mayResume, false
	}
	done := false
	g.r.CheckTerminal = func(id string, b ledger.Back) TerminalState {
		if id != "a" || b.Input != "first" || b.Terminal != "t-1234" || b.TermStarted != 123 {
			t.Fatal("terminal changed its source input")
		}
		if done {
			return TerminalExited
		}
		return TerminalRunning
	}
	c := route.Call{Session: "a", Turn: "t1", Input: "first", Channel: "c1", Seq: 1}
	g.rt.Watch(session.Notice{Session: "a", Turn: "t1", Kind: session.NoticeTurnStart})
	if _, err := g.rt.Add(c); err != nil {
		t.Fatal(err)
	}
	g.r.enqueueBack("a", g.r.continuationLedger("a"), c, time.Now().Add(2*time.Hour).UnixMilli(), false)
	g.r.WaitTerminal(c, "t-1234", 123, "", "")
	grant := api.Need{ID: "canceled", Session: "a", Computer: "box", Shell: true, GrantTurn: "t1", GrantInput: "first"}
	g.r.GrantResolved(grant, "allowed")
	grant.ID = "allowed"
	g.r.GrantResolved(grant, "allowed")
	g.r.GrantResolved(grant, "allowed")
	g.r.quotaBack("a")
	g.r.quotaBack("a")
	g.r.quotaBack("a")
	if got := g.ss.given("a"); len(got) != 1 || got[0].steer {
		t.Fatal("only the active approval should start a turn while the terminal is running")
	}
	g.r.GrantResolved(grant, "allowed")
	mayResume = false
	done = true
	l, _ := g.st.SessionLedger("a")
	for b := l.Back; b != nil; b = b.Next {
		if b.Terminal != "" {
			b.CheckAt = 1
		}
	}
	if err := g.st.PutSessionLedger("a", l); err != nil {
		t.Fatal(err)
	}
	g.r.quotaBack("a")
	g.r.quotaBack("a")
	if got := g.ss.given("a"); len(got) != 2 || got[1].steer {
		t.Fatal("terminal should start one turn and the revoked approval should be retired")
	}
	g.r.WaitTerminal(c, "t-1234", 123, "", "")
	g.r.CancelContinuations("a", "unrelated")
	if l, _ := g.st.SessionLedger("a"); l.Back == nil {
		t.Fatal("canceling another task removed the terminal")
	}
	g.r.CancelContinuations("a", "t1")
	g.r.quotaBack("a")
	if len(g.ss.given("a")) != 2 || len(g.st.Backs()) != 0 {
		t.Fatal("canceled task still scheduled")
	}
}

// Commands left running end while their agent is at work: it is told of each once it is not, in a
// channel here (local) or another Iridium's.
func TestTerminalsEndWhileAtWork(t *testing.T) {
	for _, ir := range []string{"", "link"} {
		t.Run(cmp.Or(ir, "local"), func(t *testing.T) {
			g := newRig(t)
			g.channel("room", 1, "agent")
			g.withFacts("agent")
			g.r.backs.close()
			g.r.ledger = g.st
			var told []string
			g.r.TermEvent = func(terminals []string, _ string, gone bool) string {
				told = append(told, fmt.Sprintf("%s %v", strings.Join(terminals, " "), gone))
				return "ended"
			}
			g.r.ReturnResult = func(_ context.Context, _ string, result ContinuationResult) bool {
				told = append(told, fmt.Sprintf("%s %v", result.Terminal, result.Outcome == terminalGone))
				return true
			}
			state := map[string]TerminalState{}
			g.r.CheckTerminal = func(_ string, b ledger.Back) TerminalState { return state[b.Terminal] }
			c := route.Call{Session: "agent", Channel: "room", Seq: 1, Ir: ir, Input: "first", Turn: "t1"}
			g.rt.Watch(session.Notice{Session: "agent", Turn: "t1", Kind: session.NoticeTurnStart})
			if _, err := g.rt.Add(c); err != nil {
				t.Fatal(err)
			}
			at := func(s api.Status) {
				g.ss.mu.Lock()
				g.ss.states["agent"].Status = s
				g.ss.mu.Unlock()
			}
			at(api.StatusRunning)
			for _, id := range []string{"t-0001", "t-0002"} {
				g.r.WaitTerminal(c, id, 123, "", "")
				state[id] = TerminalExited
			}
			g.r.quotaBack("agent")
			delete(state, "t-0002") // its screen is kept for a while only
			if len(told) != 0 {
				t.Fatalf("told of %v while at work", told)
			}
			at(api.StatusIdle)
			g.rt.Watch(session.Notice{Session: "agent", Turn: "t1", Kind: session.NoticeTurnEnd})
			for range 3 {
				g.r.quotaBack("agent")
			}
			if !slices.Equal(told, []string{"t-0001 false", "t-0002 true"}) || len(g.st.Backs()) != 0 {
				t.Fatalf("told of %v, want each once, t-0002 with its screen gone", told)
			}
		})
	}
}

func TestTerminalContinuationWaitAcrossRestart(t *testing.T) {
	g := newRig(t)
	g.channel("room", 1, "agent")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func([]string, string, bool) string {
		t.Fatal("a terminal with no exit result woke the agent")
		return ""
	}
	state := TerminalUnreachable
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return state }
	if err := g.st.PutSessionLedger("agent", ledger.Session{Back: &ledger.Back{
		Channel: "room", Seq: 1, Terminal: "peer/t-1234", ResumeInput: session.NewInputID(),
	}}); err != nil {
		t.Fatal(err)
	}
	g.r.WaitBacks()
	if g.h.goingOn("agent") != "room" {
		t.Fatal("waiting on a remote terminal was not shown after restart")
	}

	g.r.quotaBack("agent")
	l, _ := g.st.SessionLedger("agent")
	if l.Back == nil || l.Back.OfflineSince == 0 {
		t.Fatal("temporary outage did not preserve a continuation and its offline budget")
	}
	makeDue := func() {
		t.Helper()
		l.Back.CheckAt = 1
		l.Back.OfflineSince = time.Now().Add(-backOfflineLimit).UnixMilli()
		if err := g.st.PutSessionLedger("agent", l); err != nil {
			t.Fatal(err)
		}
	}

	// A reachable command can still be running after an outage. Its runtime
	// does not count against the next outage's polling budget.
	makeDue()
	state = TerminalRunning
	g.r.quotaBack("agent")
	l, _ = g.st.SessionLedger("agent")
	if l.Back == nil || l.Back.OfflineSince != 0 || g.h.goingOn("agent") != "room" {
		t.Fatal("a reachable running command was treated as timed out")
	}

	makeDue()
	state = TerminalUnreachable
	first := g.ev.count()
	g.r.quotaBack("agent")
	g.r.quotaBack("agent")
	if l, _ := g.st.SessionLedger("agent"); l.Back != nil || g.h.goingOn("agent") != "" {
		t.Fatal("terminal still scheduled or shown as running after a continuous outage")
	}
	if got := g.ev.since(first); len(got) != 1 || got[0].what != "failed" || got[0].m.Channel != "room" {
		t.Fatalf("expected one failure in the original channel, got %+v", got)
	}
}

// A chain can wake repeatedly across turns, up to its own limit. New human
// input starts with a fresh budget, and a duplicate receipt uses no budget.
func TestContinuationReceiptBudget(t *testing.T) {
	g := newRig(t)
	g.channel("room", 1, "agent")
	g.withFacts("agent")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.ApprovalEvent = func(api.NeedKind, string, string) string { return "approved" }

	addCall := func(input, turn string) {
		t.Helper()
		if _, err := g.rt.Add(route.Call{Session: "agent", Channel: "room", Seq: 1, Input: input, Turn: turn}); err != nil {
			t.Fatal(err)
		}
	}
	addCall("first", "original-turn")
	c := ContinuationResult{Session: "agent", Input: "first", Kind: string(api.NeedSecretSet), Outcome: "allowed"}
	for range maxTaskResumes {
		c.ID = session.NewInputID()
		if !g.r.AcceptContinuation(c, "peer") {
			t.Fatal("could not accept the receipt")
		}
		g.r.quotaBack("agent")
		if !g.r.AcceptContinuation(c, "peer") {
			t.Fatal("could not acknowledge the duplicate")
		}
		g.r.quotaBack("agent")
		g.rt.Take("agent", c.ID, c.ID)
		c.Input = c.ID
	}

	before := g.ev.count()
	for range 2 {
		c.ID = session.NewInputID()
		g.r.AcceptContinuation(c, "peer")
		g.r.quotaBack("agent")
	}
	if got := g.ev.since(before); len(got) != 1 || got[0].what != "failed" || got[0].m.Channel != "room" {
		t.Fatalf("expected one limit notice in the original channel, got %+v", got)
	}
	if n := len(g.ss.given("agent")); n != maxTaskResumes {
		t.Fatalf("delivered %d automatic inputs, expected %d", n, maxTaskResumes)
	}
	addCall("new-task", "new-turn")
	c.Input, c.ID = "new-task", session.NewInputID()
	g.r.AcceptContinuation(c, "peer")
	g.r.quotaBack("agent")
	if got := g.ss.given("agent"); len(got) != maxTaskResumes+1 || got[len(got)-1].input != c.ID {
		t.Fatal("the next human task did not receive its own budget")
	}
	g.r.CancelContinuations("agent", "")
	c.ID = session.NewInputID()
	g.r.AcceptContinuation(c, "peer")
	g.r.quotaBack("agent")
	if len(g.ss.given("agent")) != maxTaskResumes+1 {
		t.Fatal("a receipt woke the session after an explicit stop")
	}
}

func TestTerminalExitSurvivesUndeliveredReceipt(t *testing.T) {
	g := newRig(t)
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func([]string, string, bool) string { return "ended" }
	state := TerminalExited
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return state }
	c := route.Call{Session: "agent", Channel: "peer-room", Seq: 1, Ir: "link", Input: "original", Turn: "peer-turn"}
	g.rt.Watch(session.Notice{Kind: session.NoticeTurnStart, Session: c.Session, Turn: c.Turn})
	if _, err := g.rt.Add(c); err != nil {
		t.Fatal(err)
	}
	var attempts []ContinuationResult
	g.r.ReturnResult = func(_ context.Context, link string, result ContinuationResult) bool {
		if link != c.Ir || result.Session != c.Session || result.Input != c.Input || result.Terminal != "t-1234" ||
			result.Kind != TerminalContinuation {
			t.Fatalf("wrong completion: %s %+v", link, result)
		}
		attempts = append(attempts, result)
		return len(attempts) > 1
	}
	g.r.WaitTerminal(c, "t-1234", 123, "", "")
	g.r.quotaBack(c.Session)
	if len(attempts) != 0 || len(g.st.Backs()) != 1 {
		t.Fatal("the end was returned while its turn, which may read it yet, goes on")
	}
	g.rt.Watch(session.Notice{Kind: session.NoticeTurnEnd, Session: c.Session, Turn: c.Turn})
	g.r.quotaBack(c.Session)
	l, _ := g.st.SessionLedger(c.Session)
	if l.Back == nil || l.Back.GrantOutcome != "exited" || len(attempts) != 1 {
		t.Fatal("an undelivered exit result was not kept")
	}

	state = TerminalGone
	l.Back.CheckAt = 1
	if err := g.st.PutSessionLedger(c.Session, l); err != nil {
		t.Fatal(err)
	}
	g.r.WaitBacks()
	g.r.quotaBack(c.Session)
	if len(attempts) != 2 || attempts[0].ID != attempts[1].ID || attempts[0].Outcome != "exited" || attempts[1].Outcome != terminalGone || len(g.st.Backs()) != 0 {
		t.Fatalf("the same completion should be delivered, said to be gone, after the screen is: %+v", attempts)
	}
}

// Commands of one task that have ended by the time their agent is told are told in one notice, one
// turn; one of another task, one still running and one whose output is gone apart. Told again after
// a failure, the notice names the same ones.
func TestCommandsEndedTogether(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 2, "a")
	g.r.backs.close()
	g.r.ledger = g.st
	var told []string
	g.r.TermEvent = func(terminals []string, _ string, gone bool) string {
		told = append(told, fmt.Sprintf("%s %v", strings.Join(terminals, " "), gone))
		return "ended"
	}
	state := map[string]TerminalState{"t-0001": TerminalExited, "t-0002": TerminalExited, "t-0003": TerminalRunning, "t-0004": TerminalExited, "t-0005": TerminalExited}
	g.r.CheckTerminal = func(_ string, b ledger.Back) TerminalState { return state[b.Terminal] }
	for i, terms := range [][]string{{"t-0001", "t-0002", "t-0003", "t-0004"}, {"t-0005"}} {
		c := route.Call{Session: "a", Turn: fmt.Sprint("t", i), Input: fmt.Sprint("in", i), Channel: "c1", Seq: int64(i + 1)}
		g.rt.Watch(session.Notice{Session: "a", Turn: c.Turn, Kind: session.NoticeTurnStart})
		if _, err := g.rt.Add(c); err != nil {
			t.Fatal(err)
		}
		for _, id := range terms {
			g.r.WaitTerminal(c, id, 1, "", "")
		}
		g.rt.Watch(session.Notice{Session: "a", Turn: c.Turn, Kind: session.NoticeTurnEnd})
	}
	g.r.checkTerminals("a")
	delete(state, "t-0004") // its screen is kept for a while only
	g.ss.fail["a"] = errors.New("not now")
	g.r.quotaBack("a")
	if len(g.ss.given("a")) != 0 {
		t.Fatal("given though it failed")
	}
	delete(g.ss.fail, "a")
	for range 5 {
		g.r.quotaBack("a")
	}
	if want := []string{"t-0001 t-0002 false", "t-0001 t-0002 false", "t-0004 true", "t-0005 false"}; !slices.Equal(told, want) {
		t.Fatalf("told %q, want %q", told, want)
	}
	if n := len(g.ss.given("a")); n != 3 {
		t.Fatalf("%d inputs, want 3", n)
	}
	l, _ := g.st.SessionLedger("a")
	if l.Back == nil || l.Back.Terminal != "t-0003" || l.Back.Next != nil {
		t.Fatalf("left waiting: %+v", l.Back)
	}
}

// The end of a command read in the turn that ran it is not told again; read in another turn, or
// another command's, it is.
func TestTerminalSeenIsNotTold(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 1, "a")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func([]string, string, bool) string { return "ended" }
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return TerminalExited }
	waiting := func() (out []string) {
		l, _ := g.st.SessionLedger("a")
		for b := l.Back; b != nil; b = b.Next {
			out = append(out, b.Terminal)
		}
		return out
	}
	turn := func(id string, seq int64) route.Call {
		t.Helper()
		c := route.Call{Session: "a", Turn: id, Input: "in-" + id, Channel: "c1", Seq: seq}
		g.rt.Watch(session.Notice{Session: "a", Turn: id, Kind: session.NoticeTurnStart})
		if _, err := g.rt.Add(c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := turn("t1", 1)
	g.r.WaitTerminal(c, "t-0001", 1, "", "")
	g.r.WaitTerminal(c, "peer/t-0002", 2, "", "")
	g.r.WaitTerminal(c, "t-0003", 3, "", "")
	g.r.TerminalSeen("a", "peer/t-0002")
	g.r.TerminalSeen("a", "t-0004")
	if got := waiting(); !slices.Equal(got, []string{"t-0001", "t-0003"}) {
		t.Fatalf("one of three ends read: %v wait", got)
	}
	g.r.TerminalSeen("a", "t-0001")
	g.rt.Watch(session.Notice{Session: "a", Turn: "t1", Kind: session.NoticeTurnEnd})
	g.r.TerminalSeen("a", "t-0003") // by a task of its own, after the turn
	turn("t2", 1)
	g.r.TerminalSeen("a", "t-0003")
	g.rt.Watch(session.Notice{Session: "a", Turn: "t2", Kind: session.NoticeTurnEnd})
	if got := waiting(); !slices.Equal(got, []string{"t-0003"}) {
		t.Fatalf("the end the first turn did not read: %v wait", got)
	}
	g.r.quotaBack("a")
	if got := g.ss.given("a"); len(got) != 1 || len(waiting()) != 0 {
		t.Fatalf("told %d times, %v wait", len(got), waiting())
	}
}

// Told a command ended whose result it has: its status tag alone leaves the channel as it was, no
// line, no message, what it waited for kept; a tag that says otherwise is told.
func TestCommandEndedTagAlone(t *testing.T) {
	const asked = "Shall I add it?\n<button>Add</button>\n<at name=\"kumo\" wait=\"add it or not\"/>"
	const wait = "<at name=\"kumo\" wait=\"add it or not\"/>"
	for _, tc := range []struct {
		name, before, answer string
		tool, person         bool
		says                 string // the channel's new line: "wait", "silent"; "" none
		need                 string // what the channel's agent waits for in the end, and whom
	}{
		{name: "the same wait", before: asked, answer: wait, need: "add it or not|kumo"},
		{name: "in other words", before: asked, answer: "<at name=\"kumo\" wait=\"whether to add it\"/>", need: "add it or not|kumo"},
		{name: "done, while it waits", before: asked, answer: "<iridium:done/>", need: "add it or not|kumo"},
		{name: "done again", before: "All done.\n<iridium:done/>", answer: "<iridium:done/>", need: "|"},
		{name: "another waited for", before: asked, answer: "<at name=\"eito\" wait=\"add it or not\"/>", says: "wait", need: "add it or not|eito"},
		{name: "after a look", before: asked, answer: "<at name=\"kumo\" wait=\"two tests failed\"/>", tool: true, says: "wait", need: "two tests failed|kumo"},
		{name: "a person wrote since", before: asked, answer: wait, person: true, says: "wait", need: "add it or not|kumo"},
		{name: "nothing said", before: asked, says: "silent", need: "add it or not|kumo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(t)
			g.channel("c1", 0, "a")
			g.r.backs.close()
			g.r.ledger = g.st
			g.r.TermEvent = func([]string, string, bool) string { return "ended" }
			g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return TerminalExited }
			turn := func(id, text string, tool bool) {
				gs := g.ss.given("a")
				in := gs[len(gs)-1].input
				g.notice("a", id, session.Notice{Kind: session.NoticeTurnStart})
				g.notice("a", id, session.Notice{Kind: session.NoticeTaken, Text: in})
				if id == "t1" {
					c, _ := g.st.InputCall("a", in)
					g.r.WaitTerminal(c, "t-0001", 1, "", "")
				}
				if tool {
					g.notice("a", id, session.Notice{Kind: session.NoticeTool, Tool: "Bash"})
				}
				if text != "" {
					g.notice("a", id, session.Notice{Kind: session.NoticeMessage, Text: text})
				}
				g.notice("a", id, session.Notice{Kind: session.NoticeTurnEnd})
			}
			g.call("c1", "a", "work")
			turn("t1", tc.before, false)
			if tc.name == "done again" { // done drops what the turn waits for: one of another task's
				c := g.st
				l, _ := c.SessionLedger("a")
				l.Back = &ledger.Back{Channel: "c1", Seq: 1, Terminal: "t-0001", ResumeInput: session.NewInputID()}
				if err := c.PutSessionLedger("a", l); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := g.log.List("c1", 0, -1, 50)
			g.r.quotaBack("a")
			if n := len(g.ss.given("a")); n != 2 {
				t.Fatalf("given %d inputs, want the call and the end", n)
			}
			if tc.person {
				g.r.ClearChannelNudge("c1") // as a person's words do (server channelAdded)
			}
			turn("t2", tc.answer, tc.tool)
			after, _ := g.log.List("c1", 0, -1, 50)
			says := ""
			for _, m := range after[len(before):] {
				switch {
				case m.D.Wait != nil:
					says += "wait"
				case m.D.Event != nil:
					says += m.D.Event.Type
				}
			}
			if says != tc.says {
				t.Errorf("the channel got %q, want %q: %+v", says, tc.says, after[len(before):])
			}
			if g.h.mu.Lock(); g.h.statuses[len(g.h.statuses)-1] != "c1|a|"+tc.need {
				t.Errorf("statuses %v, want %s in the end", g.h.statuses, tc.need)
			}
			g.h.mu.Unlock()
		})
	}
}

// Finishing a streamed reply, replaying a missed one, and posting a
// controls-only reply must all deliver the same native credential request.
func TestCredentialRequestsSurviveReplyDelivery(t *testing.T) {
	const ch, id, turn = "room", "agent", "first-turn"
	const button = "<button type=\"secret\" name=\"TASK_KEY\">Supply the key</button>"
	const reply = "A credential is needed.\n" + button
	for _, tc := range []struct {
		name string
		run  func(*testing.T, *rig)
	}{
		{"streamed reply", func(t *testing.T, g *rig) {
			g.notice(id, turn, session.Notice{Kind: session.NoticeTurnStart})
			g.notice(id, turn, session.Notice{Kind: session.NoticeWriting, Text: reply})
			g.notice(id, turn, session.Notice{Kind: session.NoticeTurnEnd})
		}},
		{"recovered reply", func(t *testing.T, g *rig) {
			g.ss.mu.Lock()
			g.ss.blocks[id] = []api.Block{{At: "0.0", Kind: api.BlockKindAssistant, Text: reply}}
			g.ss.states[id].End = 1
			g.ss.mu.Unlock()
			call, ok := g.rt.Of(id, turn)
			if !ok || !g.r.recoverReply(call, 1) || !g.r.recoverReply(call, 1) {
				t.Fatal("could not recover the reply")
			}
		}},
		{"controls only", func(t *testing.T, g *rig) {
			g.notice(id, turn, session.Notice{Kind: session.NoticeTurnStart})
			p := person(ch, button+"\n<iridium:working/>")
			p.Session = id
			if _, err := g.r.Post(t.Context(), p); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(t)
			g.channel(ch, 1, id)
			g.called(id, turn, ch, 1)
			g.r.Settled(patience)
			requests := make(chan [4]string, 4)
			g.r.RequestSecret = func(id, turn, channel, name, _ string) {
				requests <- [4]string{id, turn, channel, name}
			}

			tc.run(t, g)
			select {
			case got := <-requests:
				if got != [4]string{id, turn, ch, "TASK_KEY"} {
					t.Fatalf("wrong credential request: %v", got)
				}
			default:
				t.Fatal("the native credential card was not requested")
			}
			select {
			case duplicate := <-requests:
				t.Fatalf("duplicate credential request: %v", duplicate)
			default:
			}
		})
	}
}

func TestContinuationReturnTimesOut(t *testing.T) {
	g := newRig(t)
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func([]string, string, bool) string { return "ended" }
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return TerminalUnreachable }
	c := route.Call{Session: "agent", Channel: "peer-room", Seq: 1, Ir: "link", Input: "original", Turn: "peer-turn"}
	g.rt.Watch(session.Notice{Kind: session.NoticeTurnStart, Session: c.Session, Turn: c.Turn})
	if _, err := g.rt.Add(c); err != nil {
		t.Fatal(err)
	}
	returns := 0
	g.r.ReturnResult = func(_ context.Context, link string, result ContinuationResult) bool {
		if link != c.Ir || result.Kind != TerminalContinuation || result.Outcome != "timed_out" {
			t.Fatalf("wrong timeout receipt: %s %+v", link, result)
		}
		returns++
		return false
	}
	g.r.WaitTerminal(c, "t-1234", 123, "", "")
	g.r.quotaBack(c.Session)
	l, _ := g.st.SessionLedger(c.Session)
	if l.Back == nil || l.Back.OfflineSince == 0 {
		t.Fatal("executor outage was not tracked")
	}
	makeDue := func() {
		t.Helper()
		l.Back.CheckAt = 1
		if err := g.st.PutSessionLedger(c.Session, l); err != nil {
			t.Fatal(err)
		}
	}
	l.Back.OfflineSince = time.Now().Add(-backOfflineLimit).UnixMilli()
	makeDue()
	g.r.quotaBack(c.Session)
	l, _ = g.st.SessionLedger(c.Session)
	if l.Back == nil || l.Back.GrantOutcome != "timed_out" || l.Back.OfflineSince != 0 {
		t.Fatal("executor timeout did not leave a receipt with its own delivery window")
	}
	if l.Back.ReturnOfflineSince == 0 || l.Back.CheckAt <= l.Back.ReturnOfflineSince || returns != 1 {
		t.Fatal("the first failed return must schedule a retry with a fresh deadline")
	}
	l.Back.ReturnOfflineSince = time.Now().Add(-backOfflineLimit).UnixMilli()
	makeDue()
	g.r.WaitBacks()
	g.r.quotaBack(c.Session)
	g.r.quotaBack(c.Session)
	if returns != 2 || len(g.st.Backs()) != 0 {
		t.Fatalf("the overdue receipt must retire after the failed return: %d attempts, pending %v", returns, g.st.Backs())
	}
}

func TestUnansweredPostReconcilesAndSameInputRetryKeepsPriorState(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 0, "a")
	g.h.far = map[string]bool{"a": true}

	// 1. Post hitting sessions.ErrUnanswered counts as sent (no error returned, message & state kept),
	// and ObserveState cleans it up and writes "未送达" when the peer reports idle with empty Queue.
	g.ss.mu.Lock()
	g.ss.fail["a"] = sessions.ErrUnanswered
	g.ss.mu.Unlock()

	alice := web("alice")
	rep, err := g.r.Post(context.Background(), Post{
		Channel: "c1",
		Text:    "@a hello",
		Given:   "@a hello",
		From:    session.From(testNode, "Alice"),
		User:    satori.User{ID: alice.ID(), Name: "Alice"},
		Member:  alice.ID(),
		By:      alice.ID(),
		Origin:  alice,
		May:     func(string) error { return nil },
	})
	if err != nil || !rep.Queued || rep.Seq == 0 {
		t.Fatalf("Post on ErrUnanswered = %+v, %v; want queued without error", rep, err)
	}
	open := g.rt.Open("a")
	if len(open) != 1 {
		t.Fatalf("open calls after ErrUnanswered = %+v, want 1", open)
	}
	inID := open[0].Input
	g.h.mu.Lock()
	_, hadOrigin := g.h.noted[inID]
	g.h.mu.Unlock()
	_, hadInj := g.st.InjectionOf("a", inID)
	if !hadOrigin || !hadInj {
		t.Fatalf("origin=%t injection=%t, want both preserved", hadOrigin, hadInj)
	}

	// While peer reports "pending" (e.g. SendAs received, blocked before queueing), an idle
	// snapshot must NOT drop the call, injection, or post "未送达" (#116).
	var asked atomic.Int64
	g.h.mu.Lock()
	g.h.inputState = func(string, string) (string, error) {
		asked.Add(1)
		return "pending", nil
	}
	g.h.mu.Unlock()
	// The peer is asked of one input once at a time: asked again, the first answer was dealt with.
	g.wait("asked again after pending", func() bool {
		g.r.ObserveState(api.SessionState{ID: "a", Status: api.StatusIdle})
		return asked.Load() > 1
	})
	if rem := g.rt.Open("a"); len(rem) != 1 {
		t.Fatalf("open calls after pending InputState = %+v, want 1", rem)
	}
	if _, hadInj = g.st.InjectionOf("a", inID); !hadInj {
		t.Fatal("injection must remain while InputState is pending")
	}
	undelivered := func(x told) bool { return x.m.D.Event != nil && x.m.D.Event.Type == "undelivered" }
	if slices.ContainsFunc(g.ev.since(0), undelivered) {
		t.Fatal("unexpected 未送达 while InputState is pending")
	}

	// Once peer explicitly confirms "absent", call & injection are cleaned up and "未送达" is posted,
	// while per-UUID input origin stays intact so a late turn never falls back to the previous user.
	g.h.mu.Lock()
	g.h.inputState = func(string, string) (string, error) { return "absent", nil }
	g.h.mu.Unlock()
	g.wait("open call dropped after absent", func() bool {
		g.r.ObserveState(api.SessionState{ID: "a", Status: api.StatusIdle})
		return len(g.rt.Open("a")) == 0
	})
	g.h.mu.Lock()
	_, hadOrigin = g.h.noted[inID]
	g.h.mu.Unlock()
	g.wait("injection dropped", func() bool { _, ok := g.st.InjectionOf("a", inID); return !ok })
	if !hadOrigin {
		t.Fatalf("after idle ObserveState: the input's origin is gone")
	}
	if _, ok := g.log.Get("c1", rep.Seq); !ok {
		t.Fatal("user's channel message should remain in channel log")
	}
	g.wait("未送达 event", func() bool { return slices.ContainsFunc(g.ev.since(0), undelivered) })

	// 2. Same-input tellLocked retry: a definite failure on retry must NOT delete the call,
	// origin, or injection left by a previous ErrUnanswered attempt for the same input ID.
	baseMsg, _, err := g.log.Say(channel.Message{ChannelMessage: store.ChannelMessage{
		Channel: "c1", Author: alice.ID(), Name: "Alice", Kind: channel.KindUser, Text: "continue",
	}})
	if err != nil {
		t.Fatal(err)
	}
	retryID := session.NewInputID()
	call := route.Call{Session: "a", Input: retryID, Channel: "c1", Seq: baseMsg.Seq}
	if err := g.r.tellLocked(context.Background(), "a", &call, "", "", "", false, false, "wake-event"); !errors.Is(err, sessions.ErrUnanswered) {
		t.Fatalf("first tellLocked err = %v, want ErrUnanswered", err)
	}
	g.ss.mu.Lock()
	g.ss.fail["a"] = sessions.ErrOffline
	g.ss.mu.Unlock()
	callRetry := route.Call{Session: "a", Input: retryID, Channel: "c1", Seq: baseMsg.Seq}
	if err := g.r.tellLocked(context.Background(), "a", &callRetry, "", "", "", false, false, "wake-event"); !errors.Is(err, sessions.ErrOffline) {
		t.Fatalf("retry tellLocked err = %v, want ErrOffline", err)
	}
	if _, ok := g.rt.OpenInput("a", retryID); !ok {
		t.Fatal("same-input retry deleted prior unanswered route.Call")
	}
	g.h.mu.Lock()
	_, hadOrigin = g.h.noted[retryID]
	g.h.mu.Unlock()
	_, hadInj = g.st.InjectionOf("a", retryID)
	if !hadOrigin || !hadInj {
		t.Fatalf("same-input retry deleted prior unanswered state: origin=%t injection=%t", hadOrigin, hadInj)
	}
}

func TestWaitsSnapshotAndRestart(t *testing.T) {
	g := newRig(t)
	g.channel("room", 1, "agent")
	g.withFacts("agent")
	g.r.backs.close()
	g.r.ledger = g.st
	g.r.TermEvent = func(ts []string, ch string, _ bool) string { return "done " + ch }
	g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return TerminalRunning }
	c := route.Call{Session: "agent", Channel: "room", Seq: 1, Input: "i1", Turn: "t1"}
	g.rt.Watch(session.Notice{Session: "agent", Turn: "t1", Kind: session.NoticeTurnStart})
	if _, err := g.rt.Add(c); err != nil {
		t.Fatal(err)
	}
	g.r.WaitTerminal(c, "t-1001", 1000, "here", "go test")
	g.r.WaitTerminal(c, "t-1002", 2000, "here", "npm test")
	ws := g.r.Waits("agent")
	if len(ws) != 2 || ws[0].ID != "t-1001" || ws[0].Type != "shell" || ws[0].Computer != "here" || ws[0].Description != "go test" || ws[0].Since != 1000 || ws[0].Channel != "room" || ws[1].ID != "t-1002" {
		t.Fatalf("unexpected waits after WaitTerminal: %+v", ws)
	}

	// Marking a command exited while the agent is busy removes it from Waits immediately (#5).
	l, _ := g.st.SessionLedger("agent")
	var exitedInput string
	for b := l.Back; b != nil; b = b.Next {
		if b.Terminal == "t-1001" {
			exitedInput = b.ResumeInput
		}
	}
	g.r.keepTerminalExit("agent", exitedInput)
	ws = g.r.Waits("agent")
	if len(ws) != 1 || ws[0].ID != "t-1002" {
		t.Fatalf("exited command still shown in waits: %+v", ws)
	}

	// Restart recovery via SeedWaits preserves Since and falls back to bare terminal ID when TermSummary is empty (#6).
	g2 := newRig(t)
	g2.channel("room", 1, "agent")
	g2.r.backs.close()
	g2.r.ledger = g2.st
	if err := g2.st.PutSessionLedger("agent", ledger.Session{Back: &ledger.Back{
		Channel: "room", Seq: 1, Terminal: "peer/t-2002", TermStarted: 4567, ResumeInput: session.NewInputID(),
	}}); err != nil {
		t.Fatal(err)
	}
	g2.r.SeedWaits()
	got := g2.r.Waits("agent")
	if len(got) != 1 || got[0].ID != "peer/t-2002" || got[0].Description != "t-2002" || got[0].Since != 4567 || got[0].Channel != "room" {
		t.Fatalf("unexpected waits after restart: %+v", got)
	}
}
