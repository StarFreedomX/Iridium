package prochost

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
)

// keeper is a running Manager of dir, with its launcher.
func keeper(t *testing.T, dir string, l platform.Launcher, o Options) *Manager {
	t.Helper()
	o.Dir, o.Launcher, o.Exe, o.UnitPrefix = filepath.Join(dir, "procs"), l, os.Args[0], "iridium-test-proc-"
	if o.Poll == 0 {
		o.Poll = 40 * time.Millisecond
	}
	m, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.Start(ctx)
	t.Cleanup(func() {
		m.Close()
		for id := range m.services {
			_ = m.DeleteService(context.Background(), id)
		}
		cancel()
	})
	return m
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func state(m *Manager, id string) Entry {
	e, _ := m.Get(context.Background(), id, false)
	return e
}

// A service stopped by none of ours (the machine going down) is wanted still, though it ended well;
// one that ends well by itself is done.
func TestBackAfterTheMachineWentDown(t *testing.T) {
	dir, l := t.TempDir(), &platform.Direct{}
	m := keeper(t, dir, l, Options{Poll: time.Hour})
	ctx := context.Background()
	// Its stdin closed, it exits 0, as a server does that is told to end.
	for _, id := range []string{"web", "job"} {
		if _, err := m.UpsertService(ctx, ServiceSpec{ID: id, Argv: []string{os.Args[0], "fake-proc", "console"}, Mode: "console", Restart: RestartOnFailure}); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Stop(ctx, "iridium-test-proc-web"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the input pipe", func() bool { return m.SendStdin(ctx, "job", "quit-now") == nil })
	waitUntil(t, "both to end", func() bool {
		return !hold.Alive(filepath.Join(dir, "procs", "web")) && !hold.Alive(filepath.Join(dir, "procs", "job"))
	})
	m.Close()

	next := keeper(t, dir, l, Options{})
	waitUntil(t, "the service back", func() bool { return state(next, "web").State == "running" })
	if s := state(next, "job"); s.State != "stopped" {
		t.Errorf("the job that was done: %s", s.State)
	}
}

// A change that does not start is taken back and says why; one whose program is not there does not
// stop what runs.
func TestAChangeThatDoesNotStartIsTakenBack(t *testing.T) {
	port := freePort(t)
	m := keeper(t, t.TempDir(), &platform.Direct{}, Options{ReadyAfter: 100 * time.Millisecond, StartTimeout: 700 * time.Millisecond, IdleHealthInterval: time.Hour})
	ctx := context.Background()
	good := ServiceSpec{ID: "a", Argv: []string{os.Args[0], "fake-proc", "stay"}, Restart: RestartOnFailure}
	if _, err := m.UpsertService(ctx, good); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "it to count as started", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.services["a"].meta.Good != nil
	})
	first := state(m, "a").PID

	bad := good
	bad.Argv = []string{"no-such-program-here"}
	if _, err := m.UpsertService(ctx, bad); !errors.Is(err, ErrBadSpec) {
		t.Errorf("a program that is not there: %v", err)
	}
	if s := state(m, "a"); s.PID != first || s.State != "running" {
		t.Errorf("it was stopped for it: %+v", s)
	}

	back := func(what string) string {
		waitUntil(t, what, func() bool {
			s := state(m, "a")
			return s.LastError != "" && s.State == "running" && s.PID != first && s.Argv[len(s.Argv)-1] == "stay" && s.Port == 0
		})
		return state(m, "a").LastError
	}
	bad.Argv = []string{os.Args[0], "fake-proc", "fail-fast"}
	if _, err := m.UpsertService(ctx, bad); err != nil {
		t.Fatal(err)
	}
	if ready, logs, err := m.WaitReady(ctx, "a", 5*time.Second); ready || err != nil || !strings.Contains(logs, "missing config") {
		t.Errorf("waited for it: %v %q %v", ready, logs, err)
	}
	if why := back("the crashed change taken back"); !strings.HasPrefix(why, "exit ") || !strings.HasSuffix(why, "fail-fast\nstartup fatal error: missing config") {
		t.Errorf("why: %q", why)
	}

	first = state(m, "a").PID
	bad.Argv, bad.Port, bad.Health = good.Argv, port, "port" // it never opens it
	if _, err := m.UpsertService(ctx, bad); err != nil {
		t.Fatal(err)
	}
	if s := state(m, "a"); s.LastError != "" {
		t.Errorf("the old reason stayed with the new change: %q", s.LastError)
	}
	if why := back("the silent change taken back"); !strings.Contains(why, "health check timeout") {
		t.Errorf("why: %q", why)
	}
}

// One that no longer answers is restarted at the same pace whether or not someone looks on, and a
// slow start is given its time.
func TestLookingOnDoesNotHurryARestart(t *testing.T) {
	const every = 300 * time.Millisecond
	m := keeper(t, t.TempDir(), &platform.Direct{}, Options{Poll: 20 * time.Millisecond, IdleHealthInterval: every, MaxHealthFails: 3})
	ctx := context.Background()
	began := time.Now()
	if _, err := m.UpsertService(ctx, ServiceSpec{ID: "hung", Argv: []string{os.Args[0], "fake-proc", "stay"}, Port: freePort(t), Health: "port", Restart: RestartAlways, StartTimeout: 1}); err != nil {
		t.Fatal(err)
	}
	first := state(m, "hung").PID
	waitUntil(t, "a restart", func() bool {
		m.TouchActive(time.Second)
		s := state(m, "hung")
		return s.PID != 0 && s.PID != first
	})
	if took := time.Since(began); took < time.Second+2*every {
		t.Errorf("restarted after %v, before its start's second and three checks %v apart", took, every)
	}
}

// blind is a launcher whose systemd does not answer.
type blind struct {
	platform.Launcher
	on atomic.Bool
}

func (b *blind) State(ctx context.Context, name string) (platform.State, error) {
	if b.on.Load() {
		return platform.State{}, errors.New("no answer")
	}
	return b.Launcher.State(ctx, name)
}

// A unit whose state is not told is not taken to be gone: its folder stays.
func TestStateNotToldIsNotGone(t *testing.T) {
	l := &blind{Launcher: &platform.Direct{}}
	dir := t.TempDir()
	m := keeper(t, dir, l, Options{Poll: time.Hour})
	if _, err := m.UpsertService(context.Background(), ServiceSpec{ID: "a", Argv: []string{os.Args[0], "fake-proc", "stay"}}); err != nil {
		t.Fatal(err)
	}
	l.on.Store(true)
	defer l.on.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := m.DeleteService(ctx, "a"); err == nil {
		t.Error("deleted")
	}
	if _, err := os.Stat(filepath.Join(dir, "procs", "a", metaFile)); err != nil {
		t.Error(err)
	}
}
