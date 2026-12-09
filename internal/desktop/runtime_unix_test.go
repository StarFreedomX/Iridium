//go:build !windows

package desktop

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/version"
)

// sleeper is a process standing for a server; ended is closed when it ends.
func sleeper(t *testing.T) (pid int, ended chan struct{}) {
	t.Helper()
	p := exec.Command("sleep", "30")
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	ended = make(chan struct{})
	go func() { _ = p.Wait(); close(ended) }()
	t.Cleanup(func() { _ = p.Process.Kill() })
	return p.Process.Pid, ended
}

// adopted is a child that has taken process pid over.
func adopted(t *testing.T, pid int) *child {
	t.Helper()
	argv := []string{"/bin/sh", "-c", "exec sleep 30"}
	c := &child{argv: argv, logf: t.Logf, adopt: pid}
	c.want(true)
	t.Cleanup(c.stop)
	for end := time.Now().Add(5 * time.Second); c.pid() != pid && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if c.pid() != pid {
		t.Fatalf("supervising %d, not %d", c.pid(), pid)
	}
	return c
}

// The server taken over says the version before while its update goes on (the binary put in
// place and signed, the server starting again on it): it is not stopped as one of another
// version, which brought the gap back and could end the new one just started.
func TestTakenOverNotStoppedWhileUpdating(t *testing.T) {
	pid, ended := sleeper(t)
	c := adopted(t, pid)
	old := version.Version + "-before"
	answers := []api.UpdateState{{Current: old, Phase: "idle"}} // asked as the update begins
	for range 20 {
		answers = append(answers, api.UpdateState{Current: old, Phase: "restarting"})
	}
	answers = append(answers, api.UpdateState{Current: version.Version, Phase: "idle"})
	n := 0
	c.checkVersion(func() (api.UpdateState, error) {
		st := answers[min(n, len(answers)-1)]
		n++
		return st, nil
	}, 5*time.Millisecond, 50*time.Millisecond)
	select {
	case <-ended:
		t.Fatal("the server taken over was stopped while its update went on")
	case <-time.After(100 * time.Millisecond):
	}
	if n != len(answers) {
		t.Fatalf("asked %d times, not till it said this version (%d)", n, len(answers))
	}
}

// A server to be taken over, not taken yet (just handed over to), is ended with the server
// turned off: not left running, every server started after it finding the daemon's lock taken.
func TestToBeTakenOverEndedWhenOff(t *testing.T) {
	pid, ended := sleeper(t)
	c := &child{argv: []string{"/bin/sh", "-c", "exec sleep 30"}, logf: t.Logf, on: true, adopt: pid}
	c.want(false)
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the server to be taken over still runs with the server turned off")
	}
}

// A runtime that ended without a word (the service restarted: Windows' task scheduler ends it,
// not its children) left its server running: the next takes that one over, not one beside it on
// the same address. Only one whose runtime ended, that lives, with a server answering.
func TestLeftServer(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Skip(err)
	}
	server := exec.Command("sleep", "30")
	if err := server.Start(); err != nil {
		t.Skip(err)
	}
	defer server.Process.Kill()
	answers := func() (api.UpdateState, error) { return api.UpdateState{Current: "v1"}, nil }
	silent := func() (api.UpdateState, error) { return api.UpdateState{}, fmt.Errorf("no socket") }
	(&Record{Kind: "runtime", PID: gone.Process.Pid, ServerPID: server.Process.Pid}).save(nil)
	if got := leftServer(answers); got != server.Process.Pid {
		t.Fatalf("left: %d", got)
	}
	if got := leftServer(silent); got != 0 {
		t.Fatalf("none answering: %d", got)
	}
	// Its runtime alive: handed on its own way (serverEnv), or still at it.
	(&Record{Kind: "runtime", PID: gone.Process.Pid}).remove()
	(&Record{Kind: "runtime", PID: server.Process.Pid, ServerPID: server.Process.Pid}).save(nil)
	if got := leftServer(answers); got != 0 {
		t.Fatalf("runtime alive: %d", got)
	}
}
