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

func TestAskWindowHeight(t *testing.T) {
	// With subtitle ("kumo") and 1 item: must be significantly taller than the old 194px height
	// so the header lines are not clipped by the h-12 Choice buttons.
	h1 := askWindowHeight("kumo", 1)
	if h1 < 230 {
		t.Fatalf("askWindowHeight(by, 1) = %d, want >= 230", h1)
	}
	hNoBy := askWindowHeight("", 1)
	if hNoBy >= h1 {
		t.Fatalf("expected height without subtitle (%d) < with subtitle (%d)", hNoBy, h1)
	}
	if askWindowHeight("kumo", 2) != h1+44 {
		t.Fatalf("expected each additional item to add 44px, got %d vs %d", askWindowHeight("kumo", 2), h1)
	}
	if hCap := askWindowHeight("kumo", 30); hCap != askWindowMaxHeight {
		t.Fatalf("expected ceiling %d, got %d", askWindowMaxHeight, hCap)
	}
}
