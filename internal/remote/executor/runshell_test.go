package executor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/cmdline"
)

// What runs a command line: sh, or on Windows cmd.exe or PowerShell (pwsh where it is on the
// PATH), as the run asks; a shell of another system refused.
func TestRunShell(t *testing.T) {
	if got, err := runShell("linux", "", "echo hi", "iridium", nil); err != nil || !slices.Equal(got, []string{"/bin/sh", "-c", "echo hi"}) {
		t.Errorf("linux: %q %v", got, err)
	}
	if got, err := runShell("darwin", cmdline.Sh, "echo hi", "iridium", nil); err != nil || got[0] != "/bin/sh" {
		t.Errorf("darwin sh: %q %v", got, err)
	}
	for _, sh := range []string{cmdline.Cmd, cmdline.PS, "bash"} {
		if _, err := runShell("linux", sh, "dir", "iridium", nil); err == nil {
			t.Errorf("linux ran %s", sh)
		}
	}
	// An Iridium before ir cmd says none: cmd.exe, as it always was.
	for _, sh := range []string{"", cmdline.Cmd} {
		if got, err := runShell("windows", sh, "dir & ver", "iridium", nil); err != nil || !slices.Equal(got, []string{"cmd.exe", "/d", "/s", "/c", "dir & ver"}) {
			t.Errorf("windows %q: %q %v", sh, got, err)
		}
	}
	if got, err := runShell("windows", cmdline.Sh, "ls", "iridium", nil); err != nil || !slices.Equal(got, []string{"iridium", "bash"}) {
		t.Errorf("windows sh: %q %v", got, err)
	}
	got, err := runShell("windows", cmdline.PS, "Get-Date", "iridium", []string{"PATH=" + t.TempDir()})
	if err != nil || got[0] != "powershell.exe" || got[len(got)-2] != "-Command" {
		t.Fatalf("windows ps: %q %v", got, err)
	}
	if script, _ := cmdline.Unwrap(got[len(got)-1]); !strings.Contains(script, "\nGet-Date\n") {
		t.Errorf("windows ps runs %q", script)
	}
	dir := t.TempDir()
	pwsh := filepath.Join(dir, "pwsh"+exts()[0])
	if err := os.WriteFile(pwsh, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, _ := runShell("windows", cmdline.PS, "Get-Date", "iridium", []string{"PATH=" + dir}); got[0] != pwsh {
		t.Errorf("pwsh on the PATH: %q", got)
	}
}
