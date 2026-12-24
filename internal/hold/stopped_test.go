//go:build !windows

package hold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// held runs a holder of argv in a new directory, in this process.
func held(t *testing.T, argv ...string) (dir string, code chan int) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "h")
	if err := Prepare(dir, Spec{Argv: argv, Env: []string{"PATH=" + os.Getenv("PATH"), "TOKEN=s3cret"}, NoStdin: true, StopGraceMS: 200}); err != nil {
		t.Fatal(err)
	}
	code = make(chan int, 1)
	go func() { code <- Run(dir) }()
	for end := time.Now().Add(10 * time.Second); ReadPID(dir) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it never started")
		}
	}
	return dir, code
}

// A holder told to stop says so in its exit file, one whose agent ended by itself does not; and the
// environment, with its secrets, is on the disk no longer than it takes to read.
func TestStoppedIsSaidAndEnvForgotten(t *testing.T) {
	dir, code := held(t, "sh", "-c", `trap 'exit 0' TERM; echo "$TOKEN"; while :; do sleep 0.05; done`)
	raw, err := os.ReadFile(filepath.Join(dir, FileSpec))
	if err != nil {
		t.Fatal(err)
	}
	var s Spec
	if err := json.Unmarshal(raw, &s); err != nil || len(s.Env) != 0 || len(s.Argv) != 3 {
		t.Errorf("spec left on the disk: %s, %v", raw, err)
	}
	for end := time.Now().Add(10 * time.Second); OutSize(dir) == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if out, _ := os.ReadFile(filepath.Join(dir, FileOutLog)); string(out) != "s3cret\n" {
		t.Errorf("it was given %q", out)
	}
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM) // the holder's stop: it runs in this process
	<-code
	if e, err := ReadExit(dir); err != nil || e == nil || !e.Stopped || e.Code == nil || *e.Code != 0 {
		t.Errorf("exit of one told to stop: %+v, %v", e, err)
	}

	dir, code = held(t, "sh", "-c", "exit 0")
	<-code
	if e, err := ReadExit(dir); err != nil || e == nil || e.Stopped {
		t.Errorf("exit of one that ended by itself: %+v, %v", e, err)
	}
}

// Its directory gone, a holder ends what it holds and itself.
func TestDirectoryGone(t *testing.T) {
	defer func(d time.Duration) { goneEvery = d }(goneEvery)
	goneEvery = 50 * time.Millisecond
	dir, code := held(t, "sleep", "600")
	pid := ReadPID(dir)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	select {
	case <-code:
	case <-time.After(10 * time.Second):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Fatal("the holder stayed")
	}
	if err := syscall.Kill(pid, 0); err == nil {
		t.Errorf("process %d is still there", pid)
	}
}
