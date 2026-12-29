package desktop

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestEnsureOrphanManagedAndForeground(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	t.Setenv("IRIDIUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ir/health" {
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	origRecord, origUpdate, origRun, origExe := runtimeRecordFn, localUpdateState, runStartCmd, selfExe
	t.Cleanup(func() {
		runtimeRecordFn, localUpdateState, runStartCmd, selfExe = origRecord, origUpdate, origRun, origExe
	})

	exe := filepath.Join(t.TempDir(), "iridium")
	if err := os.WriteFile(exe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	selfExe = func() (string, error) { return exe, nil }

	var running atomic.Bool
	runtimeRecordFn = func() (Record, bool) {
		if running.Load() {
			return Record{Kind: "runtime", PID: os.Getpid()}, true
		}
		return Record{}, false
	}

	// Foreground `ir serve` (managed=false): ensure leaves it alone and never runs `ir start`.
	var starts atomic.Int32
	localUpdateState = func(string) (api.UpdateState, error) {
		return api.UpdateState{Current: "v1", PID: 1234, Managed: false}, nil
	}
	runStartCmd = func(context.Context, string, []string) ([]byte, error) {
		starts.Add(1)
		return nil, nil
	}
	var fg localState
	if err := fg.ensure(context.Background(), srv.URL, func(string, ...any) {}); err != nil {
		t.Fatalf("ensure foreground: %v", err)
	}
	fg.bg.Wait()
	if got := starts.Load(); got != 0 {
		t.Fatalf("foreground serve triggered %d ir start calls, want 0", got)
	}

	// Managed orphan serve (managed=true): ensure pulls up `ir run` via the shared entry.
	localUpdateState = func(string) (api.UpdateState, error) {
		return api.UpdateState{Current: "v1", PID: 1234, Managed: true}, nil
	}
	var orphan localState
	if err := orphan.ensure(context.Background(), srv.URL, func(string, ...any) {}); err != nil {
		t.Fatalf("ensure orphan: %v", err)
	}
	orphan.bg.Wait()
	if got := starts.Load(); got != 1 {
		t.Fatalf("managed orphan triggered %d ir start calls, want 1", got)
	}
}

func TestEnsureAndRecoverySerializeStart(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	t.Setenv("IRIDIUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))

	origRecord, origUpdate, origService, origRun, origExe, origWait :=
		runtimeRecordFn, localUpdateState, hasServiceFn, runStartCmd, selfExe, startWait
	t.Cleanup(func() {
		runtimeRecordFn, localUpdateState, hasServiceFn, runStartCmd, selfExe, startWait =
			origRecord, origUpdate, origService, origRun, origExe, origWait
	})

	exe := filepath.Join(t.TempDir(), "iridium")
	if err := os.WriteFile(exe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	selfExe = func() (string, error) { return exe, nil }
	hasServiceFn = func() bool { return true }
	localUpdateState = func(string) (api.UpdateState, error) {
		return api.UpdateState{}, &net.OpError{Op: "dial", Net: "unix", Err: os.ErrNotExist}
	}

	var running, answering atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ir/health" && answering.Load() {
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	var watchEnsure atomic.Bool
	ensureChecked := make(chan struct{})
	var once sync.Once
	runtimeRecordFn = func() (Record, bool) {
		if watchEnsure.Load() {
			once.Do(func() { close(ensureChecked) })
		}
		if running.Load() {
			return Record{Kind: "runtime", PID: os.Getpid()}, true
		}
		return Record{}, false
	}

	// While auto-recovery is mid-`ir start`, opening local server (`ensure`) sees !running,
	// waits on the shared lock, re-checks once recovery finishes, and runs `ir start` only once.
	var starts atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	runStartCmd = func(context.Context, string, []string) ([]byte, error) {
		starts.Add(1)
		close(entered)
		<-release
		running.Store(true)
		answering.Store(true)
		return nil, nil
	}

	u := &ui{}
	c := Config{
		Servers:    []Server{{URL: srv.URL, Local: true}},
		ServerMode: "full",
	}
	t0 := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	var rec runtimeRecovery
	u.maybeRecoverRuntime(t0, &rec, c, exe, nil)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		u.maybeRecoverRuntime(t0.Add(time.Minute), &rec, c, exe, nil)
	}()
	<-entered

	watchEnsure.Store(true)
	ensureErr := make(chan error, 1)
	go func() {
		ensureErr <- u.here.ensure(context.Background(), srv.URL, func(string, ...any) {})
	}()
	<-ensureChecked
	close(release)
	wg.Wait()
	if err := <-ensureErr; err != nil {
		t.Fatalf("ensure while recovering: %v", err)
	}
	if got := starts.Load(); got != 1 {
		t.Fatalf("ensure + recovery ran ir start %d times, want 1", got)
	}

	// Existing behavior preserved: if a runtime is already running before ensure starts and fails
	// to answer within startWait, ensure still runs `ir start` to restart it.
	starts.Store(0)
	running.Store(true)
	answering.Store(false)
	startWait = 50 * time.Millisecond
	runStartCmd = func(context.Context, string, []string) ([]byte, error) {
		starts.Add(1)
		answering.Store(true)
		return nil, nil
	}
	var stuck localState
	if err := stuck.ensure(context.Background(), srv.URL, func(string, ...any) {}); err != nil {
		t.Fatalf("ensure on stuck runtime: %v", err)
	}
	if got := starts.Load(); got != 1 {
		t.Fatalf("stuck runtime ran ir start %d times, want 1", got)
	}
}

func TestMaybeRecoverRuntime(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	t.Setenv("IRIDIUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))

	origRecord, origUpdate, origService, origRun := runtimeRecordFn, localUpdateState, hasServiceFn, runStartCmd
	t.Cleanup(func() {
		runtimeRecordFn, localUpdateState, hasServiceFn, runStartCmd = origRecord, origUpdate, origService, origRun
	})

	exe := filepath.Join(t.TempDir(), "iridium")
	c := Config{
		Servers:    []Server{{URL: "http://127.0.0.1:7810", Local: true}},
		ServerMode: "full",
	}
	if !c.needed() || !c.serverOn() {
		t.Fatal("test config must have local server on and runtime needed")
	}
	u := &ui{}
	running := false
	hasService := true
	state := api.UpdateState{Current: "v1", PID: 999, Managed: true}
	var stateErr error
	var starts int

	runtimeRecordFn = func() (Record, bool) {
		if running {
			return Record{Kind: "runtime", PID: os.Getpid()}, true
		}
		return Record{}, false
	}
	hasServiceFn = func() bool { return hasService }
	localUpdateState = func(string) (api.UpdateState, error) { return state, stateErr }
	runStartCmd = func(context.Context, string, []string) ([]byte, error) {
		starts++
		return nil, nil
	}

	t0 := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	// After `ir stop` (service file removed), never auto-recover.
	var rec runtimeRecovery
	hasService = false
	u.maybeRecoverRuntime(t0, &rec, c, exe, nil)
	u.maybeRecoverRuntime(t0.Add(2*time.Minute), &rec, c, exe, nil)
	if starts != 0 {
		t.Fatalf("recovered after ir stop: %d starts", starts)
	}
	hasService = true

	// Foreground `ir serve` (managed=false): never auto-recover.
	rec = runtimeRecovery{}
	state = api.UpdateState{Current: "v1", PID: 999, Managed: false}
	u.maybeRecoverRuntime(t0, &rec, c, exe, nil)
	u.maybeRecoverRuntime(t0.Add(2*time.Minute), &rec, c, exe, nil)
	if starts != 0 {
		t.Fatalf("recovered over foreground serve: %d starts", starts)
	}
	state = api.UpdateState{Current: "v1", PID: 999, Managed: true}

	// Timeout querying serve: wait for next round instead of assuming serve is absent.
	rec = runtimeRecovery{}
	stateErr = context.DeadlineExceeded
	u.maybeRecoverRuntime(t0, &rec, c, exe, nil)
	if u.maybeRecoverRuntime(t0.Add(time.Minute), &rec, c, exe, nil) {
		t.Fatal("timeout querying serve must not trigger recovery")
	}
	if starts != 0 {
		t.Fatalf("timeout triggered %d starts, want 0", starts)
	}

	// Dial failure (no serve listening): recover cleanly on the next round.
	stateErr = &net.OpError{Op: "dial", Net: "unix", Err: os.ErrNotExist}
	if !u.maybeRecoverRuntime(t0.Add(2*time.Minute), &rec, c, exe, nil) {
		t.Fatal("dial failure should recover when serve is absent")
	}
	if starts != 1 {
		t.Fatalf("dial failure starts = %d, want 1", starts)
	}
	starts = 0
	stateErr = nil

	// Update gap: short absence (< 1m) or restarting server must not trigger recovery.
	rec = runtimeRecovery{}
	u.maybeRecoverRuntime(t0, &rec, c, exe, nil)
	u.maybeRecoverRuntime(t0.Add(45*time.Second), &rec, c, exe, nil)
	running = true
	u.maybeRecoverRuntime(t0.Add(50*time.Second), &rec, c, exe, nil)
	running = false
	u.maybeRecoverRuntime(t0.Add(55*time.Second), &rec, c, exe, nil)
	u.maybeRecoverRuntime(t0.Add(110*time.Second), &rec, c, exe, nil)
	if starts != 0 {
		t.Fatalf("short update gap triggered %d starts", starts)
	}

	rec = runtimeRecovery{}
	state = api.UpdateState{Current: "v1", PID: 999, Managed: true, Phase: "restarting"}
	u.maybeRecoverRuntime(t0, &rec, c, exe, nil)
	u.maybeRecoverRuntime(t0.Add(2*time.Minute), &rec, c, exe, nil)
	if starts != 0 {
		t.Fatalf("restarting server triggered %d starts", starts)
	}
	state = api.UpdateState{Current: "v1", PID: 999, Managed: true}

	// Sustained crash: triggers at 1 minute and keeps retrying every 1 minute without giving up.
	rec = runtimeRecovery{}
	u.maybeRecoverRuntime(t0, &rec, c, exe, nil)
	u.maybeRecoverRuntime(t0.Add(59*time.Second), &rec, c, exe, nil)
	if starts != 0 {
		t.Fatalf("triggered before 1 minute: %d", starts)
	}
	for i := 1; i <= 6; i++ {
		if !u.maybeRecoverRuntime(t0.Add(time.Duration(i)*time.Minute), &rec, c, exe, nil) {
			t.Fatalf("expected recovery at minute %d", i)
		}
	}
	if starts != 6 {
		t.Fatalf("starts = %d, want 6 (fixed 1-minute interval, no retry cap)", starts)
	}
}
