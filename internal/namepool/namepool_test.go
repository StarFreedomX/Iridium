package namepool_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/namepool"
	"github.com/kumoSleeping/iridium/internal/store"
)

// The built-in names: each a valid nick, each once (any case).
func TestBuiltinNames(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, n := range namepool.BuiltinNames() {
		if !deliver.ValidNick(n) || strings.ContainsAny(n, "-_ ") {
			t.Errorf("invalid built-in name %q", n)
		}
		if seen[gate.NameKey(n)] {
			t.Errorf("built-in name %q twice", n)
		}
		seen[gate.NameKey(n)] = true
	}
}

// Concurrent starts compete for the same last names, including a custom name.
// Each successful claim must be visible before the next choice is made.
func TestPoolDraw(t *testing.T) {
	t.Parallel()
	st, err := store.Open(filepath.Join(t.TempDir(), "iridium.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	pool := namepool.New(st)
	keep := []string{"Sakura", "Hina", "Aika", "Aiko", "Aimi", "Akira"}
	err = st.Tx(func(tx *sql.Tx) error {
		for i, n := range namepool.BuiltinNames() {
			if slices.Contains(keep, n) {
				continue
			}
			id := "pool-" + strconv.Itoa(i)
			if _, err := tx.Exec(`INSERT INTO shown(agent,session,shown,size,quiet_until,at) VALUES ('claude',?,1,0,0,0)`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO agent_names(session,name) VALUES (?,?)`, id, n); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	added, err := pool.Add([]string{"Tomori", "sakura"})
	if err != nil || added.Added != 1 || added.Free != len(keep)+1 {
		t.Fatalf("add: %+v %v", added, err)
	}
	want := append(keep, "Tomori")
	results := make(chan namepool.Draw, len(want))
	for i := range want {
		id := "s" + strconv.Itoa(i)
		if _, err := st.Show("claude", id); err != nil {
			t.Fatal(err)
		}
		go func() {
			d, err := pool.AssignNew(id, "", "", true)
			if err != nil {
				t.Error(err)
			}
			results <- d
		}()
	}
	var got []string
	for range want {
		d := <-results
		if !d.Auto || d.Empty || d.Low != (d.Remaining <= 5) {
			t.Errorf("draw: %+v", d)
		}
		got = append(got, d.Name)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("drawn %v, want %v", got, want)
	}
	if d, err := pool.AssignNew("empty", "", "", true); err != nil || !d.Empty || !d.Low || d.Name != "" {
		t.Fatalf("empty: %+v %v", d, err)
	}
	if _, err := pool.AssignNew("taken", "hina", "", true); !errors.Is(err, store.ErrNickTaken) {
		t.Fatalf("taken: %v", err)
	}
	view, err := pool.List()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(view.Entries, func(e api.NamePoolEntry) bool { return e.Name == "Tomori" })
	if i < 0 || view.Entries[i].Builtin || !view.Entries[i].UsedEver || !view.Entries[i].Active {
		t.Fatal("missing active custom name")
	}
	removed, err := pool.Remove([]string{"tomori", "Sakura"})
	if err != nil || removed.Removed != 1 || !slices.Equal(removed.Builtin, []string{"Sakura"}) {
		t.Fatalf("remove: %+v %v", removed, err)
	}
}

// A channel nickname and an agent's own name share a namespace. Switching
// back to the own name releases the nickname, including across case changes.
func TestRename(t *testing.T) {
	t.Parallel()
	st, err := store.Open(filepath.Join(t.TempDir(), "names.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	names := namepool.New(st)
	for _, id := range []string{"a", "b"} {
		if _, err := st.Show("claude", id); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutChannelMember(store.ChannelMember{Channel: "room", Member: ident.AgentOf(st.Node(), "a")}); err != nil {
		t.Fatal(err)
	}
	if err := names.Rename("a", "Mina", false); err != nil {
		t.Fatal(err)
	}
	if err := names.Rename("a", "MINA", false); err != nil {
		t.Fatal(err)
	}
	if err := names.RenameInChannel("room", "a", "MINA", "OtherName", false); err != nil {
		t.Fatal(err)
	}
	if err := names.Rename("b", "othername", false); !errors.Is(err, namepool.ErrNickTaken) || strings.Contains(err.Error(), "Suggestions:") {
		t.Fatalf("person's conflict: %v", err)
	}
	if err := names.RenameInChannel("room", "a", "MINA", "MINA", false); err != nil {
		t.Fatal(err)
	}
	if err := names.Rename("b", "OtherName", false); err != nil {
		t.Fatal(err)
	}
	if err := names.RenameInChannel("room", "a", "MINA", "OTHERNAME", true); !errors.Is(err, namepool.ErrNickTaken) || !strings.Contains(err.Error(), "Suggestions:") {
		t.Fatalf("agent's conflict: %v", err)
	}
	if err := names.Rename("a", "bad name", true); !errors.Is(err, namepool.ErrInvalidNick) {
		t.Fatalf("invalid name: %v", err)
	}
	if err := names.Rename("a", "", false); err != nil {
		t.Fatal(err)
	}
	if err := names.Rename("b", "mina", false); err != nil {
		t.Fatalf("cleared name: %v", err)
	}
}
