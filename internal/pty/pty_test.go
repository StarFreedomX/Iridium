//go:build linux || darwin

package pty

import (
	"bytes"
	"io"
	"os"
	"strings"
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
