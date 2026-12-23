package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kumoSleeping/iridium/internal/macright"
)

// What the bar reads of the system is there: a process's program, and the rights' own names.
func TestGrantReadsTheSystem(t *testing.T) {
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	got, _ := filepath.EvalSymlinks(programOf(int32(os.Getpid())))
	if got != exe {
		t.Errorf("this process runs %q, read as %q", exe, got)
	}
	for _, lang := range []string{"zh_CN", "en"} {
		for _, k := range macright.Keys {
			t.Logf("%s %s: %s / %s, had %v", lang, k, macright.Name(k, lang), macright.Short(k, lang), macright.Has(k))
			if macright.Name(k, lang) == "" || macright.Short(k, lang) == "" {
				t.Errorf("%s has no name in %s", k, lang)
			}
		}
	}
}
