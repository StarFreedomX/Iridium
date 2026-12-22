//go:build darwin

package icu

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// registered is what LaunchServices has of this process; "" nothing.
func registered(t *testing.T) string {
	out, err := exec.Command("lsappinfo", "info", "-only", "ApplicationType", strconv.Itoa(os.Getpid())).CombinedOutput()
	if err != nil {
		t.Skip(err)
	}
	return strings.TrimSpace(string(out))
}

// Readying a background window, and giving the front back, leave this process unregistered with
// LaunchServices: no icon in the Dock, and opening its app opens a window.
func TestActivationRegistersNothing(t *testing.T) {
	cg, err := loadCG()
	if err != nil {
		t.Skip(err)
	}
	if registered(t) != "" {
		t.Skip("registered by a test before this one")
	}
	b := &darwinInput{darwinBackend: &darwinBackend{cg: cg}, window: Window{ID: 1, PID: -999}}
	if !b.postActivation(true) || !b.postActivation(false) {
		t.Fatal("no event")
	}
	if r := registered(t); r != "" {
		t.Fatalf("postActivation registered it: %s", r)
	}
	// The front application stays the one it is.
	front := frontPID()
	giveFront(front)
	if r := registered(t); r != "" {
		t.Fatalf("giveFront registered it: %s", r)
	}
	if got := frontPID(); got != front {
		t.Fatalf("front %d, was %d", got, front)
	}
}

// The helpers' copy of the program follows it: made once, again after an update.
func TestCopyOutside(t *testing.T) {
	root := t.TempDir()
	exe, dir := filepath.Join(root, "iridium"), filepath.Join(root, "icu")
	var before os.FileInfo
	for i, body := range []string{"one", "one", "two!"} {
		if i != 1 {
			if err := os.WriteFile(exe, []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		dst, err := copyOutside(exe, dir)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(dst)
		if err != nil || string(b) != body {
			t.Fatalf("%q (%v), want %q", b, err, body)
		}
		fi, err := os.Stat(dst)
		if err != nil || fi.Mode().Perm() != 0o755 {
			t.Fatalf("%v %v", fi, err)
		}
		if i == 1 && !os.SameFile(before, fi) {
			t.Fatal("copied again, the program the same")
		}
		before = fi
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Fatalf("left %v", left)
	}
}
