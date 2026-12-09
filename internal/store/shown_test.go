package store

import (
	"path/filepath"
	"testing"
)

// What the old archive flag hid (4) and no look found since goes (62); a channel's marker, of
// no agent too, stays.
func TestShownFromArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "iridium.db")
	db := openAt(t, path, 61)
	// 'old' as 4 made it of the archive flag.
	if _, err := db.Exec(`INSERT INTO shown (agent, session, shown, size, quiet_until, at) VALUES
		('', 'old', 0, -1, 0, 1), ('', 'chan', 1, 0, 0, 1), ('', 'chan-gone', 0, 0, 0, 1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, _ := s.Visibility()
	if _, ok := v.Row("", "old"); ok || len(v) != 2 || !v.Shown("", "chan") || v.Shown("", "chan-gone") {
		t.Fatalf("markers: %+v", v)
	}
	if _, ok, _ := s.ShownRow("pi", "old"); ok {
		t.Fatal("the old one under an agent")
	}
}
