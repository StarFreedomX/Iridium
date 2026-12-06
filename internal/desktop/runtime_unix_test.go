//go:build !windows

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A runtime started again in place on a new binary takes over the server the one before started
// (serverEnv): it does not start another beside it (both on one address), and it supervises it
// as its own, stopping it when the settings turn it off.
func TestServerTakenOver(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	// What the runtime would start: it says so, then waits.
	argv := []string{"/bin/sh", "-c", "touch " + started + "; exec sleep 30"}
	old := exec.Command("sleep", "30") // the server the runtime before this one started
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = old.Wait(); close(ended) }()
	t.Cleanup(func() { _ = old.Process.Kill() })

	c := &child{argv: argv, logf: t.Logf, adopt: old.Process.Pid}
	c.want(true)
	for end := time.Now().Add(5 * time.Second); c.pid() == 0 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if c.pid() != old.Process.Pid {
		t.Fatalf("supervising %d, not the server taken over (%d)", c.pid(), old.Process.Pid)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(started); err == nil {
		t.Fatal("started another server beside the one taken over")
	}
	c.want(false)
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the server taken over still runs with the server turned off")
	}
}

// A server that hands its sockets to another process (Windows: an update's restart) says which
// (handoff.NextEnv): the runtime takes that one over when the first ends, and starts none beside
// it, which would find the address and the daemon's lock taken.
func TestServerHandedOver(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	argv := []string{"/bin/sh", "-c", "touch " + started + "; exec sleep 30"}
	first, next := exec.Command("sleep", "30"), exec.Command("sleep", "30")
	for _, p := range []*exec.Cmd{first, next} {
		if err := p.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = p.Process.Kill() })
	}
	go func() { _ = next.Wait() }()
	c := &child{argv: argv, logf: t.Logf, adopt: first.Process.Pid, next: filepath.Join(dir, "server.next")}
	c.want(true)
	waitPID := func(pid int) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); c.pid() != pid && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
		}
		if c.pid() != pid {
			t.Fatalf("supervising %d, not %d", c.pid(), pid)
		}
	}
	waitPID(first.Process.Pid)
	// The first hands over (handoff.TellNext, as that process) and ends.
	if err := os.WriteFile(c.next, []byte(fmt.Sprintf("%d %d\n", first.Process.Pid, next.Process.Pid)), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = first.Process.Kill()
	waitPID(next.Process.Pid)
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(started); err == nil {
		t.Fatal("started another server beside the one handed over to")
	}
	c.stop()
}
