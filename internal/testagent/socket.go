package testagent

import (
	"os"
	"path/filepath"
	"testing"
)

// temp is the temp folder as the tests began: some give the server another, by TMPDIR.
var temp = os.TempDir()

// Socket is a path for a test daemon's unix socket, in a folder of its own that has no test's name
// in it: such a path has 103 bytes on macOS, of which its temp folder (/var/folders/…/T) takes 49.
func Socket(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp(temp, "ir")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "ir.sock")
}
