package store

import (
	"path/filepath"
	"testing"
)

// A marker read from memory is the one last written, by each of its writers.
func TestShownCache(t *testing.T) {
	t.Parallel()
	s, err := Open(filepath.Join(t.TempDir(), "iridium.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const old, next = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	want := func(what, id string, there, shown bool) {
		t.Helper()
		r, ok, err := s.ShownRow("claude", id)
		if err != nil || ok != there || r.Shown != shown {
			t.Fatalf("%s: there %v shown %v (%v), want %v %v", what, ok, r.Shown, err, there, shown)
		}
		v, err := s.Visibility()
		if err != nil || v.Shown("claude", id) != shown {
			t.Fatalf("%s: every marker: %v (%v)", what, v, err)
		}
	}
	want("none", old, false, false)
	if _, err := s.Show("claude", old); err != nil {
		t.Fatal(err)
	}
	want("shown", old, true, true)
	if _, err := s.RenameSession(old, next); err != nil {
		t.Fatal(err)
	}
	want("renamed: the old", old, false, false)
	want("renamed: the new", next, true, true)
	if err := s.Hide("claude", next, 7, 0); err != nil {
		t.Fatal(err)
	}
	want("hidden", next, true, false)
	r, _, _ := s.ShownRow("claude", next)
	if r.Size != 7 {
		t.Fatalf("hidden at size %d", r.Size)
	}
	if err := s.DropArchive("claude", map[string]int64{next: r.At}, "held:", false, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	want("dropped", next, false, false)
}
