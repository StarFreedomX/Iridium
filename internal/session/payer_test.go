package session

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/store/storetest"
)

func TestPayer(t *testing.T) {
	m := &Manager{o: Options{Owner: func(id string) (string, string) {
		switch id {
		case "s1":
			return "kumo", ""
		case "s3": // kumo's ir at the computer pc
			return "kumo", "pc"
		case "s4": // a login of the app bot
			return "bot/u1", "bot"
		case "s5": // run for another Iridium, the app ir2 here
			return "ir2", ""
		}
		return "", ""
	}}}
	for _, c := range []struct{ id, from, login, want, via string }{
		{"s1", "alice", "", "alice", ""},          // a person's own message: theirs
		{"s1", api.HostID, "", "kumo", ""},        // a channel's relay: the person it is for
		{"s1", api.SourceIridium, "", "kumo", ""}, // Iridium's own prompt
		{"s1", "", "", "kumo", ""},                // no one known
		{"s2", api.HostID, "", api.HostID, ""},    // no person known: as it was
		{"s3", api.HostID, "", "kumo", "pc"},      // a relay for one who spoke by a computer
		{"s3", "kumo", "", "kumo", "pc"},          // their own message, by it
		{"s3", "alice", "", "alice", ""},          // another's message: theirs alone
		{"s4", "bot", "u1", "bot/u1", "bot"},      // an app's message: its login's, by it
		{"s5", "ir2", "kumo", "ir2/kumo", "ir2"},  // another Iridium's call: its caller's, by it
		{"s5", "ir2", "", "ir2", ""},              // one whose caller it did not say: its own
		{"s5", "", "", "ir2", ""},                 // its agent's own turn: that Iridium's
	} {
		if got, via := m.payer(c.id, c.from, c.login, ""); got != c.want || via != c.via {
			t.Errorf("payer(%q, %q, %q) = %q, %q, want %q, %q", c.id, c.from, c.login, got, via, c.want, c.via)
		}
	}
	if got, _ := (&Manager{}).payer("s1", api.HostID, "", ""); got != api.HostID {
		t.Errorf("no Owner: %q", got)
	}
	// An input of Iridium's own counted to a person as it was given (store.Input.Payer).
	st, err := store.Open(storetest.Seeded(t, filepath.Join(t.TempDir(), "iridium.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m.o.Store = st
	for id, p := range map[string]string{"i1": "mapo", "i2": "bot/u2", "i3": ""} {
		if err := st.AddInput(store.Input{ID: id, Session: "s1", Terminal: api.SourceIridium, Text: "hello?", State: "sent", Payer: p}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddInput(store.Input{ID: "i4", Session: "s1", Terminal: "ir2", Login: "kumo", Text: "hello?", State: "sent", Payer: "mapo"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ input, from, want, via string }{
		{"i1", api.SourceIridium, "mapo", ""},
		{"i2", api.SourceIridium, "bot/u2", "bot"},
		{"i3", api.SourceIridium, "kumo", ""}, // none said: the person its turn is for
		{"i1", "alice", "alice", ""},          // a person's turn it joined: theirs
		{"i4", "ir2", "mapo", ""},             // another Iridium's person's, paid for here (Call.Pays)
		{"i4", "alice", "alice", ""},          // not its turn: as ever
	} {
		if got, via := m.payer("s1", c.from, "", c.input); got != c.want || via != c.via {
			t.Errorf("payer(s1, %q, input %s) = %q, %q, want %q, %q", c.from, c.input, got, via, c.want, c.via)
		}
	}
}

// usageOf waits for n usage rows and gives them.
func (r *rig) usageOf(n int) []store.Usage {
	r.t.Helper()
	var u []store.Usage
	waitFor(r.t, fmt.Sprintf("%d usage rows", n), func() bool { u, _ = r.store.UsageSince(0); return len(u) >= n })
	return u
}

// A turn going on as the daemon goes, ending while it is down, is counted to whoever began it:
// the new daemon replays its start (no input said: the driver learns that from what Iridium
// wrote) and reads its end and usage as new (kumo, 2026-12-06: 来源不明 after each update).
func TestUsageOfATurnAcrossARestart(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	id, _ := r.m.Create(context.Background(), api.NewSession{Cwd: r.cwd, Text: "first"}, "alice")
	r.waitState(id, "the reply", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Last != nil })
	r.usageOf(1)
	// Till released, once the daemon is closed.
	release := filepath.Join(t.TempDir(), "release")
	if _, err := r.m.Send(context.Background(), id, release+" UNTIL", "bob"); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the turn", func(s *api.SessionState) bool { return s.Status == api.StatusRunning })
	r.m.Close()
	os.WriteFile(release, nil, 0o600)
	waitFor(t, "the turn's end in out.log", func() bool {
		b, _ := os.ReadFile(filepath.Join(r.cfg.StatePath(), "hold", id, hold.FileOutLog))
		return strings.Count(string(b), `"type":"result"`) == 2
	})
	r.start(r.options())
	u := r.usageOf(2)
	if u[0].Terminal != "alice" || u[1].Terminal != "bob" {
		t.Fatalf("rows of %q, %q; want alice, bob", u[0].Terminal, u[1].Terminal)
	}
	// A turn its agent begins itself after the restart: the last message's.
	r.again()
	if _, err := r.m.Send(context.Background(), id, "x BGREPORT", "carol"); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the report", func(s *api.SessionState) bool { return s.Last != nil && strings.HasPrefix(s.Last.Text, "report:") })
	for _, row := range r.usageOf(4)[2:] {
		if row.Terminal != "carol" {
			t.Errorf("row of %q, want carol", row.Terminal)
		}
	}
}

// Till the server that says whose a turn is is made (Options.Wired), a turn's usage waits: one
// that ends as the daemon starts is never counted to no one.
func TestUsageWaitsForWired(t *testing.T) {
	t.Parallel()
	wired := make(chan struct{})
	var early atomic.Bool
	r := newRig(t, func(_ *config.Config, o *Options) {
		o.Wired = wired
		o.Owner = func(string) (string, string) {
			select {
			case <-wired:
			default:
				early.Store(true)
			}
			return "kumo", ""
		}
		o.For = func(string, string) string {
			select {
			case <-wired:
			default:
				early.Store(true)
			}
			return "ch"
		}
	})
	id, _ := r.m.Create(context.Background(), api.NewSession{Cwd: r.cwd, Text: "hello"}, api.SourceIridium)
	r.waitState(id, "the reply", func(s *api.SessionState) bool { return s.Status == api.StatusIdle && s.Last != nil })
	if _, err := r.m.Send(context.Background(), id, "again", api.SourceIridium); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the second reply", func(s *api.SessionState) bool {
		return s.Status == api.StatusIdle && s.Last != nil && s.Last.Text == "ok: again"
	})
	if u, _ := r.store.UsageSince(0); len(u) != 0 {
		t.Fatalf("usage before the server: %+v", u)
	}
	close(wired)
	// Both may be in one row: whose they are is asked, not how many.
	for _, u := range r.usageOf(1) {
		if u.Terminal != "kumo" || u.Channel != "ch" || early.Load() {
			t.Fatalf("row %+v (asked early: %v)", u, early.Load())
		}
	}
}

// A turn whose driver did not report a model falls back to the session's last recorded model so
// the usage row stays priceable rather than recording model "".
func TestRecordUsageFallbackModel(t *testing.T) {
	r := newRig(t, nil)
	id, err := r.m.Create(context.Background(), api.NewSession{Cwd: r.cwd}, api.SourceIridium)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.store.AddUsage(store.Usage{Terminal: "kumo", Session: id, Agent: string(api.AgentClaude), Model: "gpt-6.2-astra", Input: 1}); err != nil {
		t.Fatal(err)
	}
	r.m.mu.Lock()
	h := r.m.hosted[id]
	r.m.mu.Unlock()
	h.recordUsage(agent.TurnUsage{Tokens: agent.Tokens{Input: 10, Output: 5}}, "kumo", "", "", "")
	u := r.usageOf(2)
	if u[1].Model != "gpt-6.2-astra" {
		t.Fatalf("fallback model = %q, want gpt-6.2-astra", u[1].Model)
	}
}

func TestPayerRejectsAgentTerminalAndUnwrapsMultiHop(t *testing.T) {
	t.Parallel()
	const (
		peerA = "aaaaaaaaaaaaaaaa"
		peerB = "bbbbbbbbbbbbbbbb"
	)
	m := &Manager{o: Options{Owner: func(id string) (string, string) {
		switch id {
		case "human-owned":
			return "kumo", ""
		case "agent-owned":
			return "agent:12345678-1234-1234-1234-1234567890ab", ""
		case "multihop-owned":
			return peerA + "/" + peerB + "/alice", ""
		}
		return "", ""
	}}}

	// 1. Direct or owner agent:<uuid> never lands in terminal: falls back to human owner or SystemID.
	if got, via := m.payer("human-owned", "agent:11111111-2222-3333-4444-555555555555", "", ""); got != "kumo" || via != "" {
		t.Fatalf("agent caller on human session: got (%q, %q), want (kumo, \"\")", got, via)
	}
	if got, via := m.payer("agent-owned", peerA+"/agent:11111111-2222-3333-4444-555555555555", "", ""); got != api.SystemID || via != "" {
		t.Fatalf("qualified agent caller with agent owner: got (%q, %q), want (%q, \"\")", got, via, api.SystemID)
	}

	// 2. Multi-hop <peerA>/<peerB>/<login> unwraps to terminal=<peerB>/<login>, via=<peerA>.
	if got, via := m.payer("s-any", peerA, peerB+"/alice", ""); got != peerB+"/alice" || via != peerA {
		t.Fatalf("multi-hop login via peerA: got (%q, %q), want (%q, %q)", got, via, peerB+"/alice", peerA)
	}
	if got, via := m.payer("multihop-owned", "", "", ""); got != peerB+"/alice" || via != peerA {
		t.Fatalf("multi-hop owner: got (%q, %q), want (%q, %q)", got, via, peerB+"/alice", peerA)
	}

	// 3. Per-model TurnUsage.Models writes distinct usage rows per subagent model instead of parent model.
	r := newRig(t, nil)
	id, err := r.m.Create(context.Background(), api.NewSession{Cwd: r.cwd}, api.SourceIridium)
	if err != nil {
		t.Fatal(err)
	}
	r.m.mu.Lock()
	h := r.m.hosted[id]
	h.model = "claude-opus-4-6"
	r.m.mu.Unlock()
	h.recordUsage(agent.TurnUsage{
		Tokens: agent.Tokens{Input: 1100, Output: 250},
		Models: map[string]agent.ModelUsage{
			"claude-opus-4-6":  {Tokens: agent.Tokens{Input: 1000, Output: 200}},
			"claude-haiku-4-5": {Tokens: agent.Tokens{Input: 100, Output: 50}},
		},
	}, "kumo", "", "", "")
	rows := r.usageOf(2)
	gotModels := map[string]int{}
	for _, row := range rows {
		gotModels[row.Model] = row.Input + row.Output
	}
	if gotModels["claude-opus-4-6"] != 1200 || gotModels["claude-haiku-4-5"] != 150 {
		t.Fatalf("per-model usage rows = %+v", gotModels)
	}
}

// What a long turn used is counted as it goes (kumo, 2026-12-23: two turns three hours long, $48
// of them shown nowhere), once, across a restart and one from a daemon that counted at the turn's
// end alone, and what it used last as it is stopped.
func TestUsageAsATurnGoes(t *testing.T) {
	t.Parallel()
	often := func(_ *config.Config, o *Options) { o.QuotaEvery = 20 * time.Millisecond }
	for _, c := range []string{"restart", "upgrade", "stop"} {
		t.Run(c, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, map[bool]func(*config.Config, *Options){true: often}[c == "restart"])
			spent := func() (cost float64, turns int) {
				by, err := r.store.UsageBy(0, func(time.Time) string { return "" }, nil, store.UsageOf{})
				if err != nil {
					t.Fatal(err)
				}
				for _, d := range by {
					cost, turns = cost+d.CostUSD, turns+d.Turns
				}
				return
			}
			is := func(what string, want float64, n int) {
				t.Helper()
				waitFor(t, what, func() bool { cost, turns := spent(); return math.Abs(cost-want) < 1e-6 && turns == n })
			}
			id, _ := r.m.Create(context.Background(), api.NewSession{Cwd: r.cwd, Text: "first"}, "alice")
			is("the first turn", 0.01, 1)
			// Counted, it may still be at work: over, or it is taken for the next one.
			r.waitState(id, "the first turn's end", func(s *api.SessionState) bool { return s.Status == api.StatusIdle })
			if _, err := r.m.Send(context.Background(), id, "SPENDING BUSY", "bob"); err != nil {
				t.Fatal(err)
			}
			r.waitState(id, "the turn", func(s *api.SessionState) bool { return s.Status == api.StatusRunning })
			if c == "stop" {
				if err := r.m.Stop(context.Background(), id); err != nil {
					t.Fatal(err)
				}
				is("what the stopped turn used", 0.51, 2)
				return
			}
			o := r.options()
			if c == "restart" {
				often(nil, &o)
				is("the turn's use as it goes", 0.51, 1)
			} else {
				h, _ := r.m.get(id)
				if _, err := h.drv.Quota(context.Background()); err != nil {
					t.Fatal(err)
				}
				is("the turn's use as it goes", 0.51, 1)
			}
			r.m.Close()
			if c == "upgrade" {
				// As the daemon before left it: nothing of the turn counted, and none said so.
				path := filepath.Join(r.cfg.StatePath(), "hold", id, fileSeen)
				b, _ := os.ReadFile(path)
				old := strings.Replace(string(b), `,"parts":true`, "", 1)
				if old == string(b) {
					t.Fatalf("seen.json: %s", b)
				}
				os.WriteFile(path, []byte(old), 0o600)
				r.dropOpenUsage(id)
				is("before the upgrade", 0.01, 1)
			}
			r.start(o)
			is("after the restart", 0.51, 1)
			r.waitState(id, "the turn going on", func(s *api.SessionState) bool { return s.Status == api.StatusRunning && s.Live })
			if err := r.m.Interrupt(context.Background(), id); err != nil {
				t.Fatal(err)
			}
			is("the whole turn", 0.52, 2)
			u, _ := r.store.UsageSince(0)
			if last := u[len(u)-1]; last.Terminal != "bob" {
				t.Errorf("counted to %q", last.Terminal)
			}
		})
	}
}

// dropOpenUsage takes the rows of session's running turn away.
func (r *rig) dropOpenUsage(session string) {
	r.t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(r.cfg.StatePath(), "iridium.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		r.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DELETE FROM usage WHERE session = ? AND open = 1`, session); err != nil {
		r.t.Fatal(err)
	}
}

// Each minute one process an account, of those at work the one asked longest ago; one at work
// not asked for useEvery minutes too.
func TestQuotaDue(t *testing.T) {
	now := time.Now()
	h := func(id string, turn agent.State, ago time.Duration) *Hosted {
		return &Hosted{id: id, meta: meta{ID: id, Agent: api.AgentClaude}, live: true, turn: turn, useAsked: now.Add(-ago)}
	}
	hs := []*Hosted{h("idle", agent.Idle, time.Hour), h("late", agent.Running, 6*time.Minute), h("later", agent.Running, 7*time.Minute), h("just", agent.Running, time.Minute)}
	for i, want := range []string{"later late", "just", "late"} {
		var got []string
		for _, x := range quotaDue(hs, now.Add(time.Duration(i)*time.Minute), time.Minute) {
			got = append(got, x.id)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("minute %d: %v, want %s", i, got, want)
		}
	}
}
