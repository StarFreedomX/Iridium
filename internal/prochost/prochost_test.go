package prochost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/procmon"
)

func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && os.Args[1] == "hold" {
		os.Exit(hold.Main(os.Args[2:]))
	}
	if len(os.Args) >= 3 && os.Args[1] == "fake-proc" {
		runFakeProc(os.Args[2:])
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runFakeProc(args []string) {
	mode := args[0]
	switch mode {
	case "stay":
		fmt.Println("ready stdout")
		fmt.Fprintln(os.Stderr, "ready stderr")
		if v := os.Getenv("TEST_CUSTOM_ENV"); v != "" {
			fmt.Println("env=" + v)
		}
		// Block until stdin closes (SIGTERM from holder closes stdin) or killed.
		buf := make([]byte, 64)
		for {
			if _, err := os.Stdin.Read(buf); err != nil {
				return
			}
		}
	case "fail-once":
		marker := args[1]
		if _, err := os.Stat(marker); errors.Is(err, os.ErrNotExist) {
			_ = os.WriteFile(marker, []byte("1"), 0o600)
			fmt.Fprintln(os.Stderr, "boom first run")
			os.Exit(2)
		}
		fmt.Println("second run ok")
		buf := make([]byte, 64)
		for {
			if _, err := os.Stdin.Read(buf); err != nil {
				return
			}
		}
	}
}

func waitUntil(t *testing.T, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestServiceLifecycleAndLogs(t *testing.T) {
	dir := t.TempDir()
	l := &platform.Direct{}
	m, err := New(Options{
		Dir:        filepath.Join(dir, "procs"),
		Launcher:   l,
		Exe:        os.Args[0],
		UnitPrefix: "iridium-test-proc-",
		Poll:       50 * time.Millisecond,
		Procmon:    procmon.Options{FastInterval: 100 * time.Millisecond, SlowInterval: 200 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	defer m.Close()

	e, err := m.UpsertService(ctx, ServiceSpec{
		ID:      "demo",
		Name:    "Demo Service",
		Argv:    []string{os.Args[0], "fake-proc", "stay"},
		Cwd:     dir,
		Env:     map[string]string{"TEST_CUSTOM_ENV": "hello42"},
		Restart: RestartNo,
	})
	if err != nil {
		t.Fatalf("UpsertService: %v", err)
	}
	if e.State != "running" || e.PID <= 0 {
		t.Fatalf("expected running with PID, got state=%q pid=%d", e.State, e.PID)
	}

	waitUntil(t, "stdout and stderr logs", func() bool {
		out, errLog, _, err := m.Logs("demo", 50, "all")
		return err == nil && strings.Contains(out, "ready stdout") && strings.Contains(out, "env=hello42") && strings.Contains(errLog, "ready stderr")
	})

	// Patch name & restart policy.
	newName := "Demo Renamed"
	pol := RestartOnFailure
	patched, err := m.PatchService(ctx, "demo", ServicePatch{Name: &newName, Restart: &pol})
	if err != nil {
		t.Fatalf("PatchService: %v", err)
	}
	if patched.Name != "Demo Renamed" || patched.Restart != RestartOnFailure {
		t.Fatalf("unexpected patched entry: %+v", patched)
	}

	// Stop service.
	stopped, err := m.StopService(ctx, "demo")
	if err != nil {
		t.Fatalf("StopService: %v", err)
	}
	if stopped.State != "stopped" {
		t.Fatalf("expected stopped, got %q", stopped.State)
	}

	// Restart brings it back with a fresh PID.
	restarted, err := m.RestartService(ctx, "demo")
	if err != nil {
		t.Fatalf("RestartService: %v", err)
	}
	if restarted.State != "running" || restarted.PID <= 0 {
		t.Fatalf("expected running after restart, got %+v", restarted)
	}

	// Delete stops and removes directory.
	if err := m.DeleteService(ctx, "demo"); err != nil {
		t.Fatalf("DeleteService: %v", err)
	}
	if _, err := m.Get(ctx, "demo", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestRestartOnFailure(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "failed-once")
	l := &platform.Direct{}
	m, err := New(Options{
		Dir:        filepath.Join(dir, "procs"),
		Launcher:   l,
		Exe:        os.Args[0],
		UnitPrefix: "iridium-test-proc-",
		Poll:       50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	defer m.Close()

	_, err = m.UpsertService(ctx, ServiceSpec{
		ID:      "flaky",
		Name:    "Flaky",
		Argv:    []string{os.Args[0], "fake-proc", "fail-once", marker},
		Restart: RestartOnFailure,
	})
	if err != nil {
		t.Fatalf("UpsertService: %v", err)
	}
	defer func() { _ = m.DeleteService(ctx, "flaky") }()

	waitUntil(t, "auto-restart succeeded on second run", func() bool {
		out, _, _, err := m.Logs("flaky", 50, "out")
		if err != nil || !strings.Contains(out, "second run ok") {
			return false
		}
		got, err := m.Get(ctx, "flaky", false)
		return err == nil && got.State == "running" && got.PID > 0
	})
}

func TestExternalRegistrationAndReload(t *testing.T) {
	dir := t.TempDir()
	l := &platform.Direct{}
	procsDir := filepath.Join(dir, "procs")
	m, err := New(Options{
		Dir:        procsDir,
		Launcher:   l,
		Exe:        os.Args[0],
		UnitPrefix: "iridium-test-proc-",
		Poll:       50 * time.Millisecond,
		Procmon:    procmon.Options{FastInterval: 100 * time.Millisecond, SlowInterval: 200 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)

	_, err = m.UpsertService(ctx, ServiceSpec{
		ID:   "keepalive",
		Name: "Keep Alive",
		Argv: []string{os.Args[0], "fake-proc", "stay"},
	})
	if err != nil {
		t.Fatal(err)
	}

	m.RegisterExternal(External{
		ID:      "agent:sess-1",
		Name:    "Makiko",
		Kind:    KindAgent,
		Unit:    "iridium-test-sess-1",
		Dir:     dir,
		Session: "sess-1",
		Agent:   "claude",
		PIDs:    func() []int { return []int{os.Getpid()} },
		StateFn: func() string { return "running" },
	})

	// External entries are read-only for service mutations.
	if _, err := m.StopService(ctx, "agent:sess-1"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("expected ErrReadOnly on external StopService, got %v", err)
	}

	waitUntil(t, "procmon samples external agent pid", func() bool {
		snap := m.Snapshot(ctx, true)
		for _, p := range snap.Procs {
			if p.ID == "agent:sess-1" && p.Latest.Procs > 0 {
				return true
			}
		}
		return false
	})

	// Close first manager (leaves service running) and reload a second manager on same dir/launcher.
	m.Close()

	m2, err := New(Options{
		Dir:        procsDir,
		Launcher:   l,
		Exe:        os.Args[0],
		UnitPrefix: "iridium-test-proc-",
		Poll:       50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	m2.Start(ctx)
	defer func() {
		_ = m2.DeleteService(ctx, "keepalive")
		m2.Close()
	}()

	got, err := m2.Get(ctx, "keepalive", false)
	if err != nil {
		t.Fatalf("reloaded Get: %v", err)
	}
	if got.State != "running" || got.PID <= 0 {
		t.Fatalf("expected surviving running service after reload, got %+v", got)
	}
}
