package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/route"
)

// A call held for its tasks is waited out for three seconds in tests, not half a minute: long
// enough that a machine busy with every test at once does not let one go before its turn began.
func init() { relay.HeldGrace = 3 * time.Second }

// held are session id's calls held for background tasks.
func (l *live) held(id string) []route.Call {
	var out []route.Call
	for _, c := range l.s.route.Open(id) {
		if c.Held {
			out = append(out, c)
		}
	}
	return out
}

// waitHeld waits until session id has n calls open, all held for its background tasks, and gives
// the first task they wait for.
func (l *live) waitHeld(id string, n int) string {
	l.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		all := len(l.s.route.Open(id))
		if h := l.held(id); len(h) == n && all == n {
			var st api.SessionState
			if l.do("web", "GET", "/v1/internal/sessions/"+id, nil, &st); st.Status == api.StatusIdle {
				if n == 0 || len(h[0].Tasks) == 0 {
					return ""
				}
				return h[0].Tasks[0]
			}
		}
		if time.Now().After(deadline) {
			l.t.Fatalf("%s: %d calls open, held %+v; want %d held", id, all, l.held(id), n)
		}
	}
}

// count is how many messages of channel id have part.
func (l *live) count(id, part string) (n int) {
	for _, m := range l.said("web", id) {
		if strings.Contains(m, part) {
			n++
		}
	}
	return n
}

func (l *live) stopTask(id, task string) {
	l.t.Helper()
	l.want(200, "web", "POST", "/v1/internal/sessions/"+id+"/tasks/"+task+"/stop", nil, nil)
}

// An agent called in a channel sends a task to the background and ends its turn; as the task
// ends it begins a turn itself, with no message of ours, and what it writes then is said in the
// channel too (kumo, 2026-11-26: the report stayed in the agent's own session, the call closed
// as the first turn ended). No line that it said nothing meanwhile; the call closed after.
func TestBackgroundReportSaidWhereCalled(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	code, r := l.send("web", ch, api.Send{Text: "@claude2 build it BGREPORT"})
	if code != 200 {
		t.Fatalf("send: %d", code)
	}
	l.waitSaid("web", ch, fmt.Sprintf("ok: #%d: <at name=\"claude2\"/> build it BGREPORT", r.Seq))
	l.waitSaid("web", ch, "report: brep1")
	l.noCalls(second)
	l.idle(second)
	time.Sleep(300 * time.Millisecond)
	if n := l.count(ch, "report: brep1"); n != 1 {
		t.Errorf("the report said %d times:\n%s", n, strings.Join(l.said("web", ch), "\n"))
	}
	if n := l.count(ch, "无回复（#"); n != 0 {
		t.Errorf("told it said nothing:\n%s", strings.Join(l.said("web", ch), "\n"))
	}
}

// A call held as the daemon stopped. Its task over by the time the next one looks, the agent at
// rest: what it wrote meanwhile is said where it was called and the call closed, as any turn
// that ended while nobody listened. Its task running still: it stays held.
func TestHeldCallAcrossRestart(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	// What it wrote, said nowhere in the channel: a turn in another channel it is a member of.
	other, _ := l.callIn("web", second, "the report")
	l.waitReply("web", other, "ok: the report")
	l.idle(second)
	// That turn's end done with, as it was before the daemon stopped.
	l.settled(second)
	l.s.route.Add(route.Call{Session: second, Channel: ch, Seq: 1, Spoke: true, Held: true, Tasks: []string{"gone"}})
	if n := l.count(ch, "the report"); n != 0 {
		t.Fatalf("said in the channel before it was looked for:\n%s", strings.Join(l.said("web", ch), "\n"))
	}
	l.s.relay.SettleMissed()
	// Its answer begins with the number its words had where they were said ("ok: #1 …").
	l.waitSaid("web", ch, "ok: #", "the report")
	l.noCalls(second)

	if code, _ := l.send("web", ch, api.Send{Text: "@claude2 build it BGSTAY"}); code != 200 {
		t.Fatalf("send: %d", code)
	}
	task := l.waitHeld(second, 1)
	l.s.relay.SettleMissed()
	time.Sleep(300 * time.Millisecond)
	if got := l.waitHeld(second, 1); got != task {
		t.Fatalf("held for %q, want %q", got, task)
	}
	l.stopTask(second, task)
	l.waitSaid("web", ch, "report: "+task)
	l.noCalls(second)
}
