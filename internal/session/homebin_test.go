package session

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWithHomeBin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := withHomeBin("/usr/bin"); got != "/usr/bin" {
		t.Fatalf("no ~/.local/bin: got %q", got)
	}
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := withHomeBin("/usr/bin"); got != "/usr/bin:"+bin {
		t.Fatalf("got %q", got)
	}
	if got := withHomeBin(bin + ":/usr/bin"); got != bin+":/usr/bin" {
		t.Fatalf("already there: got %q", got)
	}
}
