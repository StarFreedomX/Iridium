package store

import (
	"path/filepath"
	"testing"
)

// Migration 113: a computer's row, which had Computer Use with its terminal, keeps it; no other
// machine's row has it.
func TestMigrateComputerUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "iridium.db")
	atSchema(t, path, 112, func(exec func(string, ...any)) {
		for _, m := range []string{"mac", "host", "link:l1", "secret:KEY"} {
			exec(`INSERT INTO access (machine, who, bash) VALUES (?, 'n/ada', 1)`, m)
		}
	})
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for m, want := range map[string]bool{"mac": true, "host": false, "link:l1": false, "secret:KEY": false} {
		l, err := s.AccessList(m)
		if err != nil {
			t.Fatal(err)
		}
		if a := l.Users["n/ada"]; !a.Bash || a.ICU != want {
			t.Errorf("%s: %+v, want icu %v", m, a, want)
		}
	}
}
