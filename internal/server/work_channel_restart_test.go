package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// An agent at work for one channel, called from another meanwhile, answers where its turn was
// called though the daemon restarts as it works, more than once; the turn keeps its id, and so
// whose it is (kumo, 2026-12-23: the rest of its turn was said in the other channel, and the
// people it worked for heard nothing).
func TestWorkChannelAcrossRestarts(t *testing.T) {
	t.Parallel()
	rig := newRestartRig(t)
	rig.cfg.Public.Origin = ""
	l, stop := rig.up()
	work := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	id := l.agentOf(work)
	other := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	l.want(200, "web", "POST", "/v1/internal/channels/"+other+"/members", api.NewMember{Session: id}, nil)
	me := l.s.meID()
	goOn := filepath.Join(t.TempDir(), "go-on")
	l.speakTo(me, work, id, "build it "+goOn+" UNTIL")
	l.running(id)
	l.waitCalls(id, 1)
	turn := l.s.route.Open(id)[0].Turn
	for n := range 2 {
		l.speakTo(me, other, id, "look here too")
		l.waitCalls(id, 2+n)
		stop()
		l, stop = rig.up()
		l.running(id)
	}
	l.speakTo(me, other, id, "and here")
	l.waitCalls(id, 4)
	for _, c := range l.s.route.Open(id) {
		if c.Turn != turn {
			t.Errorf("taken by turn %q, the turn is %q: %+v", c.Turn, turn, c)
		}
	}
	if c, ok := l.s.route.WorkChannel(id); !ok || c.Channel != work {
		t.Errorf("works for %+v %v, want channel %s", c, ok, work)
	}
	l.inRecord(id, "and here") // read by its agent: else the turn may end first, and it begins the next
	if err := os.WriteFile(goOn, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l.waitSaid("web", work, "ok: ", "build it")
	l.noCalls(id)
	if said := strings.Join(l.said("web", other), "\n"); strings.Contains(said, "ok: ") {
		t.Errorf("said in the channel that joined it:\n%s", said)
	}
}

// inRecord waits until session id's record has words.
func (l *live) inRecord(id, words string) {
	l.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		files, _ := filepath.Glob(filepath.Join(l.s.cfg.ClaudeHome, "projects", "*", id+".jsonl"))
		for _, f := range files {
			if b, err := os.ReadFile(f); err == nil && strings.Contains(string(b), words) {
				return
			}
		}
		if time.Now().After(deadline) {
			l.t.Fatalf("no %q in the record of %s: %v", words, id, files)
		}
	}
}

// waitCalls waits until n calls of session id are open, each taken by a turn.
func (l *live) waitCalls(id string, n int) {
	l.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		cs := l.s.route.Open(id)
		taken := 0
		for _, c := range cs {
			if c.Turn != "" {
				taken++
			}
		}
		if len(cs) == n && taken == n {
			return
		}
		if time.Now().After(deadline) {
			l.t.Fatalf("calls of %s: %+v, want %d taken", id, cs, n)
		}
	}
}
