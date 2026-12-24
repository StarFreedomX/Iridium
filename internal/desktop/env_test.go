//go:build !windows

package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/launchd"
)

// With only launchd's PATH the service would find none of the person's programs: it takes the login
// shell's, whatever else the shell's files print. A PATH set up already stays as it is.
func TestLoginPath(t *testing.T) {
	sh := filepath.Join(t.TempDir(), "sh")
	if err := os.WriteFile(sh, []byte("#!/bin/sh\necho welcome\nexport PATH=\"/opt/tools:$PATH\"\neval \"$2\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", sh)
	for path, want := range map[string]string{
		launchd.DefaultPath: "/opt/tools:" + launchd.DefaultPath,
		"/x:/usr/bin:/bin":  "/x:/usr/bin:/bin",
	} {
		t.Setenv("PATH", path)
		LoginPath(t.Context(), t.Logf)
		if got := os.Getenv("PATH"); got != want {
			t.Errorf("PATH %s became %s, not %s", path, got, want)
		}
	}
}
