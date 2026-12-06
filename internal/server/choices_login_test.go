package server

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/testagent"
)

// A login changed since a kind's models were said (otae-c, 2026-12-05: Codex logged in to Plus
// offered in the invite menu only the Free account's lone model, as said by a session started
// before): what is kept is said stale and given at once; on intent the agent is asked again
// behind the reply, and a session from before the change, still running, does not put the old
// ones back. A token written anew is no change.
func TestChoicesAfterLoginChanged(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	s, cfg, work := setupWith(t, func(o *session.Options) { o.LoginHome = home })
	l := serveLive(t, s, cfg, work, nil)
	auth := filepath.Join(home, ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(auth), 0o700); err != nil {
		t.Fatal(err)
	}
	n := 0
	login := func(plan, access, models string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(filepath.Dir(l.cfg.Programs["codex"]), testagent.CodexModels), []byte(models), 0o600); err != nil {
			t.Fatal(err)
		}
		claims, _ := json.Marshal(map[string]any{"https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": plan}})
		b, _ := json.Marshal(map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{"account_id": "acct", "access_token": access,
			"id_token": "h." + base64.RawURLEncoding.EncodeToString(claims) + ".s"}})
		if err := os.WriteFile(auth, b, 0o600); err != nil {
			t.Fatal(err)
		}
		n++ // a stamp of its own each time, however fast
		at := time.Now().Add(time.Duration(n) * time.Second)
		_ = os.Chtimes(auth, at, at)
	}
	choices := func(probe bool) api.AgentChoices {
		t.Helper()
		q := ""
		if probe {
			q = "?probe=1"
		}
		var c api.AgentChoices
		l.want(200, "web", "GET", "/v1/internal/agents/codex/choices"+q, nil, &c)
		return c
	}
	values := func(c api.AgentChoices) []string {
		var out []string
		for _, m := range c.Models {
			out = append(out, m.Value)
		}
		return out
	}
	eventually := func(what string, want ...string) api.AgentChoices {
		t.Helper()
		var c api.AgentChoices
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			if c = choices(false); slices.Equal(values(c), want) && !c.Stale {
				return c
			}
		}
		t.Fatalf("%s: %v (stale %v), want %v", what, values(c), c.Stale, want)
		return c
	}

	// Free: one model, said by a session.
	login("free", "a1", "free-luna")
	ch := l.create(200, "socket", api.NewSession{Agent: api.AgentCodex, Cwd: l.work, Text: "hi"})
	id := l.agentOf(ch)
	var st api.SessionState
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if l.want(200, "web", "GET", "/v1/internal/sessions/"+id, nil, &st); len(st.Models) > 0 {
			break
		}
		if time.Now().After(deadline) {
			b, _ := json.Marshal(st)
			t.Fatalf("the session said no models: %s", b)
		}
	}
	eventually("Free", "free-luna")

	// Its token written anew: the same login, nothing stale.
	login("free", "a2", "free-luna")
	if c := choices(false); c.Stale {
		t.Error("a token written anew made the models stale")
	}

	// Logged in to Plus: a reading gives what is kept, stale, nothing started.
	login("plus", "a3", "plus-terra free-luna")
	if c := choices(false); !slices.Equal(values(c), []string{"free-luna"}) || !c.Stale || c.Refreshing {
		t.Errorf("a reading: %v stale %v refreshing %v", values(c), c.Stale, c.Refreshing)
	}
	// About to add one: what is kept at once, Codex asked behind it; asked again, Plus's.
	if c := choices(true); !c.Stale || !c.Refreshing {
		t.Errorf("on intent: stale %v refreshing %v", c.Stale, c.Refreshing)
	}
	eventually("after intent", "plus-terra", "free-luna")

	// The session from before, still running and read again (its members' list keeps what it
	// says), does not put Free's back.
	for range 3 {
		var ms api.ChannelMembers
		l.do("web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &ms)
		choices(false)
		time.Sleep(100 * time.Millisecond)
	}
	eventually("after the session from before was read", "plus-terra", "free-luna")

	// On to Pro: what Codex said under Plus a moment ago is not given for it.
	login("pro", "a4", "pro-sol plus-terra free-luna")
	choices(true)
	eventually("Pro", "pro-sol", "plus-terra", "free-luna")
}

// A probe asked under a login that changed while it ran says that login's models: not given for
// the one now, nor kept under it (a review of #130: a Free probe still running when Plus came in
// was waited for by Plus's, and Free's lone model kept as Plus's, never stale).
func TestProbeAcrossLoginChange(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	s, cfg, work := setupWith(t, func(o *session.Options) { o.LoginHome = home })
	s.probeWait = time.Second
	l := serveLive(t, s, cfg, work, nil)
	dir := filepath.Dir(l.cfg.Programs["codex"])
	auth := filepath.Join(home, ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(auth), 0o700); err != nil {
		t.Fatal(err)
	}
	n := 0
	login := func(plan, models string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, testagent.CodexModels), []byte(models), 0o600); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{"account_id": "acct-" + plan}})
		if err := os.WriteFile(auth, b, 0o600); err != nil {
			t.Fatal(err)
		}
		n++
		at := time.Now().Add(time.Duration(n) * time.Second)
		_ = os.Chtimes(auth, at, at)
	}
	hold := filepath.Join(dir, testagent.CodexHold)
	if err := os.WriteFile(hold, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	choices := func() api.AgentChoices {
		var c api.AgentChoices
		l.want(200, "web", "GET", "/v1/internal/agents/codex/choices?probe=1", nil, &c)
		return c
	}

	// Free's probe started, Codex slow to answer: none given yet.
	login("free", "free-luna")
	if c := choices(); len(c.Models) > 0 {
		t.Fatalf("Codex held, yet %v", c.Models)
	}
	// Plus logged in while it runs; Free's Codex answers as Plus's asking waits.
	login("plus", "plus-terra free-luna")
	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = os.Remove(hold)
	}()
	choices()
	var c api.AgentChoices
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if c = choices(); len(c.Models) > 0 && !c.Stale && !c.Refreshing {
			break
		}
	}
	var got []string
	for _, m := range c.Models {
		got = append(got, m.Value)
	}
	if !slices.Equal(got, []string{"plus-terra", "free-luna"}) || c.Stale {
		t.Errorf("after Plus came in: %v (stale %v), want Plus's", got, c.Stale)
	}
}
