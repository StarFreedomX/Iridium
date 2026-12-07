package gate

import (
	"path/filepath"
	"slices"
	"testing"
)

// An app renamed keeps its old name as an alias (docs/node.md "名字"): it still finds the app,
// answers say the new name, till another app takes the old name. A pairing is a new app always;
// this node's own name is taken.
func TestAliases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gate.json")
	st, err := OpenJSONStore(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(Config{Store: st, NodeName: func() string { return "kumo-2" }})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	mac, _, err := g.CreateApp("mac", "computer")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.CreateApp("MAC", "computer"); err != ErrNameTaken {
		t.Fatalf("a second pairing by a name taken: %v", err)
	}
	if _, _, err := g.CreateApp("Kumo-2", "computer"); err != ErrNameTaken {
		t.Fatalf("this node's name taken by an app: %v", err)
	}
	for _, n := range []string{"studio", "work"} {
		if _, err := g.UpdateProfile(mac.ID, Profile{Name: &n}); err != nil {
			t.Fatal(err)
		}
	}
	for _, ref := range []string{"mac", "Studio", "work", mac.ID} {
		info, ok := g.FindApp(ref)
		if !ok || info.ID != mac.ID || info.Name != "work" {
			t.Fatalf("FindApp(%q) = %+v %v", ref, info, ok)
		}
	}
	if info, _ := g.Endpoint(mac.ID); !slices.Equal(info.Aliases, []string{"mac", "studio"}) {
		t.Fatalf("aliases %v", info.Aliases)
	}
	// Another app takes an old name: it is that one's now, and no longer an alias.
	other, _, err := g.CreateApp("mac", "computer")
	if err != nil {
		t.Fatalf("an old name is free to take: %v", err)
	}
	if info, _ := g.FindApp("mac"); info.ID != other.ID {
		t.Fatalf("mac finds %+v", info)
	}
	n := "studio"
	if _, err := g.UpdateProfile(other.ID, Profile{Name: &n}); err != nil {
		t.Fatal(err)
	}
	if info, _ := g.FindApp("studio"); info.ID != other.ID {
		t.Fatalf("studio finds %+v", info)
	}
	if info, _ := g.FindApp("mac"); info.ID != other.ID {
		t.Fatalf("mac, other's old name, finds %+v", info)
	}
	if info, _ := g.Endpoint(mac.ID); len(info.Aliases) != 0 {
		t.Fatalf("aliases left %v", info.Aliases)
	}
	// Back to its old name: no alias of the name it has.
	n = "mac"
	if _, err := g.UpdateProfile(other.ID, Profile{Name: &n}); err != nil {
		t.Fatal(err)
	}
	if info, _ := g.Endpoint(other.ID); !slices.Equal(info.Aliases, []string{"studio"}) {
		t.Fatalf("aliases %v", info.Aliases)
	}
	// Kept.
	g.Close()
	st2, err := OpenJSONStore(path)
	if err != nil {
		t.Fatal(err)
	}
	g2, err := New(Config{Store: st2})
	if err != nil {
		t.Fatal(err)
	}
	defer g2.Close()
	if info, ok := g2.FindApp("studio"); !ok || info.ID != other.ID {
		t.Fatalf("after a restart studio finds %+v", info)
	}
}
