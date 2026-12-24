//go:build linux || darwin

package pty

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func readAll(t *testing.T, p *PTY) string {
	t.Helper()
	var b bytes.Buffer
	done := make(chan struct{})
	go func() { _, _ = io.Copy(&b, p); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the terminal's output never ended")
	}
	return b.String()
}

func TestTypedAndResized(t *testing.T) {
	p, err := Start([]string{"/bin/sh", "-c", "read a; stty size; echo got:$a"}, os.Environ(), "", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	out := readAll(t, p)
	_, _ = p.Wait()
	p.Close()
	if !strings.Contains(out, "30 100") || !strings.Contains(out, "got:hello") {
		t.Fatalf("output %q", out)
	}
}

// Kill of all ends what the command put in a group of its own (timeout does), which a kill of the
// first group leaves.
func TestKillAllEndsOtherGroups(t *testing.T) {
	p, err := Start([]string{"/bin/bash", "-c", `trap "" HUP; set -m; sleep 600 & echo "$!"; wait`}, os.Environ(), "", 80, 24)
	if err != nil {
		t.Skip(err)
	}
	defer p.Close()
	line, err := bufio.NewReader(p).ReadString('\n')
	pid, perr := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || perr != nil {
		t.Fatalf("%q, %v", line, err)
	}
	p.Kill(true)
	_, _ = p.Wait()
	for end := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("process %d is still there", pid)
		}
	}
}
