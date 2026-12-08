package store

import (
	"path/filepath"
	"testing"
)

func TestWorkspaces(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ws, err := s.CreateWorkspace("w", "/w")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateWorkspace("w2", "/w"); err != ErrWorkspacePath {
		t.Errorf("same folder: %v", err)
	}
	if err := s.Move("a", ws); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.AssignIfNew("a", 0); ok {
		t.Errorf("assigned again")
	}
	if ok, _ := s.AssignIfNew("b", 0); !ok {
		t.Errorf("b not assigned")
	}
	if n, _ := s.Adopt(ws, []string{"a", "b", "c"}); n != 2 {
		t.Errorf("adopted %d, want b and c", n)
	}
	if err := s.DeleteWorkspace(ws, false); err != nil {
		t.Fatal(err)
	}
	a, _ := s.Assignments()
	// All in none by hand, moved there or not: discovery leaves them; the folder marked.
	if len(a) != 3 || a["a"].Workspace != 0 || !a["a"].Manual || a["b"].Workspace != 0 || !a["b"].Manual {
		t.Errorf("after delete: %+v", a)
	}
	if u, _ := s.Ungrouped(); len(u) != 1 || u[0] != (Ungrouped{Path: "/w"}) {
		t.Errorf("ungrouped: %+v", u)
	}
	o, _ := s.Overlays()
	if o["a"].Workspace != 0 {
		t.Errorf("overlay: %+v", o["a"])
	}
	if err := s.DeleteWorkspace(ws, false); err != ErrNoWorkspace {
		t.Errorf("delete twice: %v", err)
	}
	if err := s.Regrouped("/w"); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.Ungrouped(); len(u) != 0 {
		t.Errorf("ungrouped after regrouped: %+v", u)
	}
	if err := s.RenameWorkspace(ws, "x"); err != ErrNoWorkspace {
		t.Errorf("rename gone: %v", err)
	}
	// Grouped by discovery: only one in none not moved there by you.
	ws2, _ := s.CreateWorkspace("w2", "/w2")
	if ok, _ := s.AssignAuto("b", ws2); ok {
		t.Error("b, in none since its group was removed, grouped")
	}
	if ok, _ := s.AssignIfNew("e", 0); !ok {
		t.Error("e not assigned")
	}
	if ok, _ := s.AssignAuto("e", ws2); !ok {
		t.Error("e not grouped")
	}
	if ok, _ := s.AssignAuto("e", ws); ok {
		t.Error("e grouped twice")
	}
	if ok, _ := s.AssignAuto("d", ws2); !ok {
		t.Error("d, new, not grouped")
	}
	s.Move("c", 0)
	if ok, _ := s.AssignAuto("c", ws2); ok {
		t.Error("c, moved to none by you, grouped")
	}
}
