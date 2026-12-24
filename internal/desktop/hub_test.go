package desktop

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestSettingsTargetServer(t *testing.T) {
	c := Config{
		Current: "https://b.example",
		Servers: []Server{
			{URL: "http://127.0.0.1:7810", Local: true},
			{URL: "https://a.example", LoggedIn: false},
			{URL: "https://b.example", LoggedIn: true},
			{URL: "https://c.example", LoggedIn: true},
		},
	}
	u := &ui{
		main: &mainWin{shown: "https://c.example"},
	}
	if got := u.settingsTargetServer(c, "https://b.example"); got != "https://c.example" {
		t.Fatalf("shown server should win: got %q", got)
	}
	u.main.shown = ""
	if got := u.settingsTargetServer(c, "https://c.example"); got != "https://c.example" {
		t.Fatalf("preferred server should win when main shows home: got %q", got)
	}
	if got := u.settingsTargetServer(c, ""); got != "https://b.example" {
		t.Fatalf("current server fallback: got %q", got)
	}
	c.Current = "https://a.example"
	if got := u.settingsTargetServer(c, ""); got != "http://127.0.0.1:7810" {
		t.Fatalf("railOrder fallback: got %q", got)
	}
	onlyUnauth := Config{Servers: []Server{{URL: "https://a.example", LoggedIn: false}}}
	if got := u.settingsTargetServer(onlyUnauth, ""); got != "" {
		t.Fatalf("unauthenticated servers should return empty: got %q", got)
	}
}

func TestHelloIncludesAppSettingsState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("IR_APP_CONFIG", filepath.Join(home, "app.json"))
	c := Config{
		Theme:        "dark",
		HideDock:     true,
		DoNotDisturb: true,
		Zoom:         1.2,
		Shortcuts:    Shortcuts{Global: "Ctrl+Space", Digits: "alt"},
		Servers: []Server{
			{URL: "http://127.0.0.1:7810", Local: true},
			{
				URL: "https://beta.example", Title: "Beta", LoggedIn: true, Name: "kumo",
				AlwaysAllow: true, ApprovalReminder: "badge", MentionReminder: "silent",
				Computer: "devbox",
			},
		},
	}
	u := &ui{}
	h := u.hello(c, "https://beta.example")
	if h["hideDock"] != true || h["dnd"] != true || h["zoom"] != 1.2 {
		t.Fatalf("missing desktop settings fields in hello: %+v", h)
	}
	sc, ok := h["shortcuts"].(Shortcuts)
	if !ok || sc.Global != "Ctrl+Space" || sc.Digits != "alt" {
		t.Fatalf("shortcuts in hello: %#v", h["shortcuts"])
	}
	servers := h["servers"].([]map[string]any)
	if len(servers) != 2 {
		t.Fatalf("servers len = %d", len(servers))
	}
	beta := servers[1]
	if beta["title"] != "Beta" || beta["alwaysAllow"] != true || beta["approvalReminder"] != "badge" || beta["mentionReminder"] != "silent" || beta["computer"] != "devbox" {
		t.Fatalf("server fields in hello: %+v", beta)
	}
}

// What 应用设置 shows of what is kept: each Iridium joined with what it may do here, this computer's
// own not among them, and the keys not chosen as they are by default.
func TestConsoleState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("IR_APP_CONFIG", filepath.Join(home, "app.json"))
	const beta = "https://beta.example"
	c := Config{
		HideMenuBarIcon: true,
		Shortcuts:       Shortcuts{Global: "Ctrl+Space"},
		Servers: []Server{
			{URL: "http://127.0.0.1:7810", Local: true},
			{URL: beta, LoggedIn: true, AlwaysAllow: true, NoShell: true, CU: true, Roots: []string{"/work/repo"}},
		},
	}
	u := &ui{nameNote: map[string]string{beta: "已被占用"}}
	st := u.consoleState(c)
	if p := st.Prefs; p == nil || p.MenuBarIcon || p.Shortcuts.Global != "Ctrl+Space" || p.Shortcuts.Next != "Ctrl+Tab" {
		t.Fatalf("prefs: %+v", p)
	}
	if len(st.Peers) != 1 || st.Peers[0].URL != beta {
		t.Fatalf("peers: %+v", st.Peers)
	}
	if p := st.Peers[0]; !p.LoggedIn || !p.AlwaysAllow || p.Exec || !slices.Equal(p.Roots, []string{"/work/repo"}) || p.NameNote != "已被占用" {
		t.Fatalf("what it may do: %+v", p)
	}
}
