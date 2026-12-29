package store

import (
	"path/filepath"
	"strings"
	"testing"
)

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
