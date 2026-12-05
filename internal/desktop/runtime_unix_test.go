//go:build !windows

package desktop

import (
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
