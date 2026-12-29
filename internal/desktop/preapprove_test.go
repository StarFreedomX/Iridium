package desktop

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/remote/executor"
)

func setupPreapproveEnv(t *testing.T, servers []Server) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("IR_APP_CONFIG", filepath.Join(tmp, "app.json"))
	for i := range servers {
		if !servers[i].Local && !servers[i].Off && servers[i].Asked == 0 {
			servers[i].Asked = 1
		}
	}
	if err := saveConfig(Config{Servers: servers}); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}
}

func TestSelfComputerBridge(t *testing.T) {
	setupPreapproveEnv(t, []Server{
		{URL: "https://ir.kumo.ltd", Computer: "kumodeMac", AlwaysAllow: false},
		{URL: "https://off.kumo.ltd", Computer: "kumodeMac", Off: true},
		{URL: "http://127.0.0.1:8090", Local: true},
	})

	b := &bridge{originFn: func(context.Context) string { return "https://ir.kumo.ltd/chat/1" }}
	got, err := b.SelfComputer(context.Background())
	if err != nil {
		t.Fatalf("SelfComputer: %v", err)
	}
	if got.Name != "kumodeMac" || got.AlwaysAllow {
		t.Fatalf("got %+v, want Name=kumodeMac AlwaysAllow=false", got)
	}

	bOff := &bridge{originFn: func(context.Context) string { return "https://off.kumo.ltd" }}
	gotOff, err := bOff.SelfComputer(context.Background())
	if err != nil || gotOff.Name != "" {
		t.Fatalf("off server got %+v, %v; want empty name", gotOff, err)
	}

	bLocal := &bridge{originFn: func(context.Context) string { return "http://127.0.0.1:8090" }}
	gotLocal, err := bLocal.SelfComputer(context.Background())
	if err != nil || gotLocal.Name != "" {
		t.Fatalf("local server got %+v, %v; want empty name", gotLocal, err)
	}

	bApp := &bridge{originFn: func(context.Context) string { return "mygo://localhost" }}
	if _, err := bApp.SelfComputer(context.Background()); err == nil {
		t.Fatalf("expected error for app own origin")
	}
}

func TestPreapproveGrantOneShotAndAlways(t *testing.T) {
	setupPreapproveEnv(t, []Server{
		{URL: "https://ir.kumo.ltd", Computer: "kumodeMac"},
		{URL: "https://other.kumo.ltd", Computer: "kumodeMac"},
	})
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	prevNow := preapproveNow
	preapproveNow = func() time.Time { return now }
	t.Cleanup(func() { preapproveNow = prevNow })

	b := &bridge{originFn: func(context.Context) string { return "https://ir.kumo.ltd" }}

	// 1. Shell preapproval: consumed once, second call falls back to askEach.
	resp, err := b.PreapproveGrant(context.Background(), PreapproveGrantRequest{Shell: true})
	if err != nil || !resp.OK {
		t.Fatalf("PreapproveGrant shell: %+v, %v", resp, err)
	}
	// Wrong server must not consume the ticket.
	if _, _, ok := consumePreapprovedGrant("https://other.kumo.ltd", []executor.Item{{Kind: executor.ItemShell}}); ok {
		t.Fatalf("other server should not match ticket")
	}
	// Extra unapproved folder must not match or consume the ticket.
	if _, _, ok := consumePreapprovedGrant("https://ir.kumo.ltd", []executor.Item{
		{Kind: executor.ItemShell},
		{Kind: executor.ItemFolder, Value: "/tmp/extra"},
	}); ok {
		t.Fatalf("extra unapproved item should not match ticket")
	}
	asked := 0
	fallback := func(context.Context, string, string, []executor.Item) []bool {
		asked++
		return []bool{false}
	}
	got := resolveDesktopAsk(context.Background(), "https://ir.kumo.ltd", "kumo", []executor.Item{{Kind: executor.ItemShell}}, fallback)
	if len(got) != 1 || !got[0] || asked != 0 {
		t.Fatalf("first resolveDesktopAsk got %v asked=%d, want [true] asked=0", got, asked)
	}
	// Second call must fall back to askEach because the ticket was one-shot.
	got2 := resolveDesktopAsk(context.Background(), "https://ir.kumo.ltd", "kumo", []executor.Item{{Kind: executor.ItemShell}}, fallback)
	if len(got2) != 1 || got2[0] || asked != 1 {
		t.Fatalf("second resolveDesktopAsk got %v asked=%d, want [false] asked=1", got2, asked)
	}

	// 2. Folder path cleaning + AlwaysAllow persistence.
	if _, err := b.PreapproveGrant(context.Background(), PreapproveGrantRequest{
		Path:   "/tmp/work/../work/proj/",
		Always: true,
	}); err != nil {
		t.Fatalf("PreapproveGrant folder: %v", err)
	}
	gotFolder := resolveDesktopAsk(context.Background(), "https://ir.kumo.ltd", "kumo", []executor.Item{
		{Kind: executor.ItemFolder, Value: "/tmp/work/proj"},
	}, fallback)
	if len(gotFolder) != 1 || !gotFolder[0] || asked != 1 {
		t.Fatalf("folder resolveDesktopAsk got %v asked=%d", gotFolder, asked)
	}
	c, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if s := c.server("https://ir.kumo.ltd"); s == nil || !s.AlwaysAllow {
		t.Fatalf("expected AlwaysAllow=true after preapproved always grant, got %+v", s)
	}
}

func TestPreapproveGrantExpiryAndValidation(t *testing.T) {
	setupPreapproveEnv(t, []Server{
		{URL: "https://ir.kumo.ltd", Computer: "kumodeMac"},
	})
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	prevNow := preapproveNow
	preapproveNow = func() time.Time { return now }
	t.Cleanup(func() { preapproveNow = prevNow })

	b := &bridge{originFn: func(context.Context) string { return "https://ir.kumo.ltd" }}
	if _, err := b.PreapproveGrant(context.Background(), PreapproveGrantRequest{}); err == nil {
		t.Fatalf("expected error for empty preapprove request")
	}
	if _, err := b.PreapproveGrant(context.Background(), PreapproveGrantRequest{Path: "relative/dir"}); err == nil {
		t.Fatalf("expected error for relative path")
	}
	if _, err := b.PreapproveGrant(context.Background(), PreapproveGrantRequest{Shell: true}); err != nil {
		t.Fatalf("PreapproveGrant: %v", err)
	}
	// Advance past TTL: ticket should expire and be rejected.
	now = now.Add(preapproveTTL + time.Second)
	if _, _, ok := consumePreapprovedGrant("https://ir.kumo.ltd", []executor.Item{{Kind: executor.ItemShell}}); ok {
		t.Fatalf("expired ticket should not be consumed")
	}
}

func TestAuthorizeComputerBridge(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_STATE_HOME", tmp)
	t.Setenv("LOCALAPPDATA", tmp)
	t.Setenv("IR_APP_CONFIG", filepath.Join(tmp, "app.json"))

	projDir := filepath.Join(tmp, "projects", "radio")
	otherDir := filepath.Join(tmp, "docs")
	if err := saveConfig(Config{
		ShellModOff:       true,
		JoinGrantsChecked: true,
		Servers: []Server{
			{URL: "https://ir.kumo.ltd", Computer: "JasonYiL", Off: true, NoShell: true},
			{URL: "https://other.kumo.ltd", Computer: "JasonYiL", Off: false, NoShell: true, Roots: []string{otherDir}, Asked: 1},
			{URL: "http://127.0.0.1:7810", Local: true},
		},
	}); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}

	// Untrusted / app / local origins must be rejected.
	for _, origin := range []string{"mygo://localhost", "https://evil.example", "http://127.0.0.1:7810"} {
		bBad := &bridge{originFn: func(context.Context) string { return origin }}
		if _, err := bBad.AuthorizeComputer(context.Background(), AuthorizeComputerRequest{Code: "ABCDEF234567", Shell: true}); err == nil {
			t.Fatalf("origin %q: expected error", origin)
		}
	}

	b := &bridge{
		originFn:  func(context.Context) string { return "https://ir.kumo.ltd/c/1" },
		confirmFn: func(context.Context, string) bool { return true },
	}
	// Unpaired server requires a valid join code and absolute path on this OS.
	if _, err := b.AuthorizeComputer(context.Background(), AuthorizeComputerRequest{Shell: true}); err == nil {
		t.Fatalf("expected error when unpaired and code is empty")
	}
	if _, err := b.AuthorizeComputer(context.Background(), AuthorizeComputerRequest{Code: "bad code!", Shell: true}); err == nil {
		t.Fatalf("expected error for invalid join code")
	}
	if _, err := b.AuthorizeComputer(context.Background(), AuthorizeComputerRequest{Code: "ABCDEF234567", Shell: true, Path: "relative/path"}); err == nil {
		t.Fatalf("expected error for relative path")
	}

	// Declining native desktop confirmation leaves local settings untouched (login != local grant).
	bDecline := &bridge{
		originFn:  func(context.Context) string { return "https://ir.kumo.ltd/c/1" },
		confirmFn: func(context.Context, string) bool { return false },
	}
	declined, err := bDecline.AuthorizeComputer(context.Background(), AuthorizeComputerRequest{
		Code:  "ABCDEF234567",
		Shell: true,
		Path:  projDir,
	})
	if err != nil || declined.OK || !declined.Canceled {
		t.Fatalf("expected Canceled=true when native confirm declined, got %+v, %v", declined, err)
	}
	if cDeclined, _ := loadConfig(); !cDeclined.ShellModOff || !cDeclined.server("https://ir.kumo.ltd").Off {
		t.Fatalf("config mutated despite declined confirmation: %+v", cDeclined)
	}

	// Authorize previously Off server with ShellModOff=true, shell=true, scoped to projDir.
	res, err := b.AuthorizeComputer(context.Background(), AuthorizeComputerRequest{
		Code:  "ABCDEF234567",
		Shell: true,
		Path:  projDir,
	})
	if err != nil || !res.OK || res.Name != "JasonYiL" {
		t.Fatalf("AuthorizeComputer: %+v, %v", res, err)
	}
	c, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if c.ShellModOff {
		t.Fatalf("expected ShellModOff=false after AuthorizeComputer")
	}
	s := c.server("https://ir.kumo.ltd")
	if s == nil || s.Off || s.NoShell || s.Code != "ABCDEF234567" || s.Asked == 0 {
		t.Fatalf("unexpected server state after AuthorizeComputer: %+v", s)
	}
	if len(s.Roots) != 1 || s.Roots[0] != filepath.Clean(projDir) {
		t.Fatalf("unexpected roots: %+v, want [%s]", s.Roots, filepath.Clean(projDir))
	}

	// Widening an already-enabled server appends the new root and enables shell without dropping existing roots.
	bOther := &bridge{
		originFn:  func(context.Context) string { return "https://other.kumo.ltd" },
		confirmFn: func(context.Context, string) bool { return true },
	}
	if _, err := bOther.AuthorizeComputer(context.Background(), AuthorizeComputerRequest{
		Code:  "ZXCVBN234567",
		Shell: true,
		Path:  projDir,
	}); err != nil {
		t.Fatalf("AuthorizeComputer widen: %v", err)
	}
	c2, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig 2: %v", err)
	}
	s2 := c2.server("https://other.kumo.ltd")
	if s2 == nil || s2.Off || s2.NoShell || len(s2.Roots) != 2 {
		t.Fatalf("unexpected widened server state: %+v", s2)
	}
}
