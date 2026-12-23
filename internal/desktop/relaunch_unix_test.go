//go:build !windows

package desktop

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Mac's helper opens the app again only once the one before has ended: by itself, or, hung, ended
// by the helper.
func TestDarwinRelaunchHelper(t *testing.T) {
	dir := t.TempDir()
	outFile := filepath.Join(dir, "opened.txt")
	fakeOpen := filepath.Join(dir, "fake-open")
	// What open was given, and whether the one before was still there then.
	script := fmt.Sprintf("#!/bin/sh\nif kill -0 \"$OLD_CHECK_PID\" 2>/dev/null; then\n  echo \"ALIVE $*\" > %q\nelse\n  echo \"EXITED $*\" > %q\nfi\n", outFile, outFile)
	if err := os.WriteFile(fakeOpen, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	const never = 1 << 20 // ticks

	// Hung: ended at killAt, then opened.
	hung, _ := sleeper(t)
	t.Setenv("OLD_CHECK_PID", fmt.Sprint(hung))
	bundle := "/Applications/Iridium Test.app"
	if err := spawnDarwinRelaunchHelper(hung, bundle, "app", 3, never, "0.05", fakeOpen); err != nil {
		t.Fatal(err)
	}
	opened := func() string {
		t.Helper()
		var b []byte
		wait(t, func() bool { b, _ = os.ReadFile(outFile); return bytes.HasSuffix(b, []byte("\n")) })
		return strings.TrimSpace(string(b))
	}
	if got := opened(); got != "EXITED -n "+bundle {
		t.Fatalf("hung: %q", got)
	}

	// Ending by itself: opened then.
	_ = os.Remove(outFile)
	old, _ := sleeper(t)
	t.Setenv("OLD_CHECK_PID", fmt.Sprint(old))
	if err := spawnDarwinRelaunchHelper(old, bundle, "app", never, never, "0.05", fakeOpen); err != nil {
		t.Fatal(err)
	}
	if p, err := os.FindProcess(old); err == nil {
		_ = p.Kill()
	}
	if got := opened(); got != "EXITED -n "+bundle {
		t.Fatalf("ended by itself: %q", got)
	}
}
