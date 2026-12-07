package server

import (
	"testing"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// A person asked for by a name this machine itself has is made once (name-2), and is that one
// each time after: not one more each time the window logs in afresh (2026-12-08).
func TestLocalPersonNameOfHost(t *testing.T) {
	t.Parallel()
	s, _, _ := setup(t)
	name := "Tory"
	if _, err := s.gate().UpdateProfile(gate.HostID, gate.Profile{Name: &name}); err != nil {
		t.Fatal(err)
	}
	before := len(s.people(false))
	first, err := s.localPerson(api.LocalLogin{Name: "Tory"})
	if err != nil || first.Name != "Tory-2" {
		t.Fatalf("the first: %q %v", first.Name, err)
	}
	for range 3 {
		again, err := s.localPerson(api.LocalLogin{Name: "tory"})
		if err != nil || again.ID != first.ID {
			t.Fatalf("again: %q (%s, the first %s) %v", again.Name, again.ID, first.ID, err)
		}
	}
	if n := len(s.people(false)) - before; n != 1 {
		t.Errorf("%d people made, want 1", n)
	}
	// Another's name that only looks alike is not theirs.
	if other, err := s.localPerson(api.LocalLogin{Name: "Tor"}); err != nil || other.ID == first.ID || other.Name != "Tor" {
		t.Errorf("another name: %q %v", other.Name, err)
	}
}

// A name of the longest length, taken, is cut short for its number: the upgrade made its person
// after an 11-letter host name and stopped at "name too long" (2026-12-08).
func TestNewPersonLongName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"abcdefghij", "abcdefghijk", "abcdefghijkl", "十二个字的本机名字啊啊啊"} {
		s, _, _ := setup(t)
		if _, err := s.gate().UpdateProfile(gate.HostID, gate.Profile{Name: &name}); err != nil {
			t.Fatal(name, err)
		}
		var last gate.EndpointInfo
		for range 12 { // past -9: two digits after it
			info, err := s.newPerson(name)
			if err != nil || utf8.RuneCountInString(info.Name) > gate.MaxNameLen || info.ID == last.ID {
				t.Fatalf("%s: %q %v", name, info.Name, err)
			}
			last = info
		}
		again, err := s.localPerson(api.LocalLogin{Name: name})
		if err != nil || again.Name != numbered(name, 2) {
			t.Errorf("%s: asked for again: %q %v", name, again.Name, err)
		}
	}
}
