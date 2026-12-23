package executor

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// openFor is how many files right in dir this process has open.
func openFor(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, ent := range entries {
		path, err := os.Readlink("/proc/self/fd/" + ent.Name())
		if err == nil && filepath.Dir(path) == dir {
			count++
		}
	}
	return count
}

// An agent runs for days and an executor holds many: a live one costs the executor no open log, and
// what it prints is in its logs once it ended.
func TestChildOwnsLogs(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads /proc/self/fd")
	}
	e, err := New(Options{State: t.TempDir(), Shell: true, MachineID: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, err = e.start("fd", spec{Argv: []string{"/bin/sh", "-c", `read line; echo "$line"; echo done >&2`}}); err != nil {
		t.Fatal(err)
	}
	h := e.holder("fd")
	if n := openFor(t, h.dir); n != 0 {
		t.Errorf("executor kept %d log descriptors while child was alive", n)
	}
	if _, err = h.write(1, "hello"); err != nil {
		t.Fatal(err)
	}
	<-h.ended
	for file, want := range map[string]string{fileOut: "hello\n", fileErr: "done\n"} {
		if b, err := os.ReadFile(filepath.Join(h.dir, file)); err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", file, b, err)
		}
	}
}
