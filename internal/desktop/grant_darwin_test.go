package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

// The system says which program a process runs: the bar knows System Settings' window by it.
func TestProgramOf(t *testing.T) {
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	got, _ := filepath.EvalSymlinks(programOf(int32(os.Getpid())))
	if got != exe {
		t.Errorf("this process runs %q, read as %q", exe, got)
	}
}
