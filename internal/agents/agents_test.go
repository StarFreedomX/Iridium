package agents

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
)

// Every agent's home is denied, where it is moved too; every agent names its sessions to the
// processes it starts, Iridium's own variable believed first.
func TestHomesAndSessionVars(t *testing.T) {
	env := map[string]string{"DSH_HOME": "/srv/dsh", "CODEX_HOME": "/srv/codex"}
	got := Homes("/home/u", func(k string) string { return env[k] })
	for _, want := range []string{"/home/u/.claude", "/home/u/.codex", "/home/u/.pi", "/home/u/.dsh", "/home/u/.gemini", "/home/u/.local/share/opencode", "/home/u/.config/opencode", "/srv/dsh", "/srv/codex"} {
		if !slices.Contains(got, filepath.FromSlash(want)) && !slices.Contains(got, want) {
			t.Errorf("Homes lacks %s: %v", want, got)
		}
	}
	for _, i := range All() {
		if i.HomeDir == "" || len(i.SessionEnv) == 0 {
			t.Errorf("%s: no HomeDir or SessionEnv", i.Agent)
		}
	}
	want := []string{"IRIDIUM_SESSION", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "CODEX_SESSION_ID", "DSH_IRIDIUM_SESSION", "DSH_SESSION_ID", "PI_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID", "OPENCODE_IRIDIUM_SESSION"}
	vars := SessionVars()
	if !slices.Equal(vars, want) {
		t.Errorf("SessionVars = %v, want %v (docs/api.md)", vars, want)
	}
	for _, i := range All() {
		for _, v := range i.SessionEnv {
			if !slices.Contains(vars, v) {
				t.Errorf("SessionVars lacks %s's %s", i.Agent, v)
			}
		}
	}
}

func TestForwardEnv(t *testing.T) {
	u, tok := ForwardEnv(func(k string) string {
		return map[string]string{
			"DSH_IRIDIUM_URL":   "http://127.0.0.1:7810",
			"DSH_IRIDIUM_TOKEN": "irs_abc123",
		}[k]
	})
	if u != "http://127.0.0.1:7810" || tok != "irs_abc123" {
		t.Fatalf("got (%q, %q), want dsh fallback", u, tok)
	}
	// IRIDIUM_* takes precedence over DSH_IRIDIUM_* when valid.
	u, tok = ForwardEnv(func(k string) string {
		return map[string]string{
			"IRIDIUM_URL":       "https://ir.example.com",
			"IRIDIUM_TOKEN":     "irs_primary",
			"DSH_IRIDIUM_URL":   "http://127.0.0.1:7810",
			"DSH_IRIDIUM_TOKEN": "irs_secondary",
		}[k]
	})
	if u != "https://ir.example.com" || tok != "irs_primary" {
		t.Fatalf("got (%q, %q), want IRIDIUM_* precedence", u, tok)
	}
	// Non-irs_ token is ignored.
	u, tok = ForwardEnv(func(k string) string {
		return map[string]string{
			"DSH_IRIDIUM_URL":   "http://127.0.0.1:7810",
			"DSH_IRIDIUM_TOKEN": "ir_not_session",
		}[k]
	})
	if u != "" || tok != "" {
		t.Fatalf("expected empty for non-irs token, got (%q, %q)", u, tok)
	}
}

// What a row's caps leave out, its driver says it cannot do (agent.Base's ErrUnsupported); what
// they offer names its choices.
func TestCaps(t *testing.T) {
	ctx := context.Background()
	for _, i := range All() {
		c := i.Caps
		if len(c.Modes) == 0 || !slices.Contains(c.Modes, c.DefaultMode) || c.ModeSwitch == "" {
			t.Errorf("%s: modes %v, default %q, switch %q", i.Agent, c.Modes, c.DefaultMode, c.ModeSwitch)
		}
		if c.Effort && len(c.Efforts) == 0 && !c.ModelEfforts {
			t.Errorf("%s: an effort to set, but none named", i.Agent)
		}
		d := i.New("", func(agent.Event) {}, func(string, ...any) {})
		refuses := func(name string, err error) {
			if !errors.Is(err, agent.ErrUnsupported) {
				t.Errorf("%s: %s not declared, but the driver says %v", i.Agent, name, err)
			}
		}
		if !c.Effort {
			refuses("Effort", d.SetEffort(ctx, "low"))
		}
		if !c.Ultracode {
			refuses("Ultracode", d.SetUltracode(ctx, true))
		}
		if !c.Applied {
			_, err := d.Applied(ctx)
			refuses("Applied", err)
		}
		if !c.StopTask {
			refuses("StopTask", d.StopTask(ctx, "t1"))
		}
		if !c.Balance {
			_, err := d.Balance(ctx)
			refuses("Balance", err)
		}
	}
}

// How a process found running is told for an agent's, and the session it has open: by the names
// its program goes by, and by its record's file.
func TestProc(t *testing.T) {
	for _, c := range []struct {
		names []string
		exe   string
		want  api.Agent
	}{
		{[]string{"node", "codex"}, "/usr/bin/node", api.AgentCodex},
		{[]string{"x", "pi"}, "", api.AgentPi},
		{[]string{"2.1.318"}, "/x/claude/versions/2.1.318", api.AgentClaude},
		{[]string{"zsh"}, "/usr/bin/zsh", ""},
	} {
		if got := Program(c.names, c.exe).Agent; got != c.want {
			t.Errorf("Program(%q, %q) = %q, want %q", c.names, c.exe, got, c.want)
		}
	}
	const id = "00000000-0000-4000-8000-00000000000a"
	for a, rel := range map[api.Agent]string{
		api.AgentCodex: "2026/01/02/rollout-2026-01-02T00-00-00-" + id + ".jsonl",
		api.AgentDsh:   "--w--/" + id + "/session.jsonl",
		api.AgentPi:    "--w--/2026-01-02T00-00-00_" + id + ".jsonl",
		api.AgentAgy:   id + ".db",
	} {
		i, _ := Get(a)
		if i.Proc.Open == nil || i.Proc.Open(rel) != id {
			t.Errorf("%s: Open(%q) is not %s", a, rel, id)
		}
		if i.Proc.Open("other/file.txt") != "" {
			t.Errorf("%s: Open of a file not its session's", a)
		}
	}
	for _, i := range All() {
		if len(i.Proc.Programs) == 0 {
			t.Errorf("%s: no program names", i.Agent)
		}
	}
}

func TestOpenCodeHomes(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"XDG_DATA_HOME": filepath.Join(home, ".local", "share"), "XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_STATE_HOME": filepath.Join(home, "state"), "OPENCODE_DATA_DIR": filepath.Join(home, "custom")}
	roots := Homes(home, func(k string) string { return env[k] })
	for _, want := range []string{".local/share/opencode", ".config/opencode", ".local/state/opencode", "state/opencode", "custom"} {
		if !slices.Contains(roots, filepath.Join(home, want)) {
			t.Errorf("Homes lacks %s: %v", want, roots)
		}
	}
}
