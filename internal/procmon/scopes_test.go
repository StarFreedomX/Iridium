//go:build linux

package procmon

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A session's scopes are found in any slice, another Iridium's and strangers' are not, and those
// of an agent no longer live are the rest.
func TestScopes(t *testing.T) {
	root, proc := t.TempDir(), t.TempDir()
	put := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	scope := func(dir, pid string, env ...string) string {
		put(filepath.Join(root, dir, "cgroup.procs"), pid+"\n")
		put(filepath.Join(proc, pid, "environ"), strings.Join(env, "\x00")+"\x00")
		return filepath.Join(root, dir)
	}
	run := scope("app.slice/run-1.scope", "11", "A=b", "IRIDIUM_SESSION=one")
	term := scope("w.slice/w-x.slice/iridium-term-1.scope", "12", "IRIDIUM_SOCKET=/ours", "IRIDIUM_SESSION=one", "IRIDIUM_TERM=t-1")
	person := scope("w.slice/w-y.slice/iridium-term-2.scope", "13", "IRIDIUM_TERM=t-2")
	ended := scope("app.slice/run-2.scope", "14", "IRIDIUM_SESSION=two")
	scope("app.slice/run-3.scope", "15", "HOME=/")
	scope("app.slice/run-4.scope", "16", "IRIDIUM_SOCKET=/other", "IRIDIUM_SESSION=one")
	scope("app.slice/run-5.scope", "17", "IRIDIUM_SESSION=stranger")
	scope("app.slice/x.service/in.scope", "18", "IRIDIUM_SESSION=one")

	s := &Scopes{Socket: "/ours", Known: func(id string) bool { return id == "one" || id == "two" }, Root: root, proc: proc}
	if got := s.Of("one"); !slices.Equal(got, []string{run, term}) {
		t.Errorf("one's: %q", got)
	}
	got := s.Rest(map[string]bool{"one": true})
	slices.Sort(got)
	if want := []string{ended, person}; !slices.Equal(got, want) {
		t.Errorf("the rest: %q, want %q", got, want)
	}
}
