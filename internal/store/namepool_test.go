package store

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
)

// The built-in names: each a valid nick, each once (any case).
func TestBuiltinNames(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, n := range builtinNames {
		if !deliver.ValidNick(n) || strings.ContainsAny(n, "-_ ") {
			t.Errorf("invalid built-in name %q", n)
		}
		if seen[gate.NameKey(n)] {
			t.Errorf("built-in name %q twice", n)
		}
		seen[gate.NameKey(n)] = true
	}
}

// occupyAllBut leaves just the selected names free.
func occupyAllBut(t *testing.T, st *Store, keep ...string) {
	t.Helper()
	must(t, st.Tx(func(tx *sql.Tx) error {
		for i, n := range builtinNames {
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
	}))
}

// A draw gives a free name: none an active agent goes by,  none free,
// no name. Explicit duplicate names are refused.
func TestPoolDraw(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	occupyAllBut(t, st, "Sakura", "Hina")
	added, err := st.AddNamePool([]string{"Tomori", "Sakura"})
	must(t, err)
	if added != 1 {
		t.Fatalf("added %d, want 1 (Sakura is built in)", added)
	}
	draw := func(id string, req NameRequest) (PoolDraw, error) {
		t.Helper()
		_, err := st.Show("claude", id)
		must(t, err)
		req.Session = id
		return st.AssignPoolName(req)
	}
	var got []string
	for i, id := range []string{"s1", "s2", "s3"} {
		d, err := draw(id, NameRequest{})
		if err != nil || !d.Auto || d.Remaining != 2-i {
			t.Fatalf("draw %d: %+v %v", i, d, err)
		}
		got = append(got, d.Name)
	}
	slices.Sort(got)
	if strings.Join(got, " ") != "Hina Sakura Tomori" {
		t.Fatalf("drawn %v", got)
	}
	if d, err := draw("s4", NameRequest{}); err != nil || d.Name != "" || !d.Auto {
		t.Fatalf("empty pool: %+v %v", d, err)
	}
	if _, err := draw("s5", NameRequest{Nick: "hina"}); !errors.Is(err, ErrNickTaken) {
		t.Fatalf("taken nick: %v", err)
	}
	must(t, err)
	pool, err := st.NamePool()
	must(t, err)
	i := slices.IndexFunc(pool, func(e api.NamePoolEntry) bool { return e.Name == "Tomori" })
	if i < 0 || pool[i].Builtin || !pool[i].UsedEver {
		t.Fatalf("Tomori: %+v", pool)
	}
	removed, builtin, err := st.RemoveNamePool([]string{"tomori", "Sakura"})
	must(t, err)
	if removed != 1 || strings.Join(builtin, " ") != "Sakura" {
		t.Fatalf("remove: %d %v", removed, builtin)
	}
}

// Migration 94 takes away the names 90 seeded (built in now) and keeps the ones added; custom names survive later migrations.
func TestMigrateNamePool(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "iridium.db")
	db := openAt(t, path, 93)
	for _, q := range []string{
		`INSERT INTO name_pool (name, scopes, created_at, used_ever) VALUES ('Sakura', '[]', 1, 1), ('Tomori', '["claude"]', 2, 0)`,
		`INSERT INTO name_pool_groups (name, mode) VALUES ('Band', 'pick')`,
		`INSERT INTO name_pool_avatars (name, image, version) VALUES ('Tomori', x'00', 'v')`,
		`INSERT INTO roles (id, name, agent_name, agent, created_at) VALUES ('r1', 'Coder', 'Kaze', 'claude', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()
	st, err := Open(path)
	must(t, err)
	t.Cleanup(func() { st.Close() })
	names, err := strs(st.db, `SELECT name FROM name_pool`)
	must(t, err)
	if strings.Join(names, " ") != "Tomori" {
		t.Fatalf("name_pool after migration: %v", names)
	}
}
