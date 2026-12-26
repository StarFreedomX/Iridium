package store

import "strings"

// Appearance packs (docs/packs.md): their files are in a folder (internal/packs), who imported
// each and who has which on are here.

// PackBys is who imported each pack, by its ID; one put in the folder by hand is not in it.
func (s *Store) PackBys() (map[string]string, error) { return s.pairs(`SELECT id, by_who FROM packs`) }

// SetPackBy keeps who as the one that imported pack id; "": the pack is no more.
func (s *Store) SetPackBy(id, who string) error {
	if who == "" {
		_, err := s.db.Exec(`DELETE FROM packs WHERE id = ?`, id)
		return err
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO packs (id, by_who) VALUES (?, ?)`, id, who)
	return err
}

// PacksWorn is the packs each person or agent has on, the topmost first, by its ID.
func (s *Store) PacksWorn() (map[string][]string, error) {
	m, err := s.pairs(`SELECT who, packs FROM packs_worn`)
	out := make(map[string][]string, len(m))
	for who, ids := range m {
		out[who] = strings.Fields(ids)
	}
	return out, err
}

// WearPacks makes ids the packs who has on, the topmost first; none: no pack.
func (s *Store) WearPacks(who string, ids []string) error {
	if len(ids) == 0 {
		_, err := s.db.Exec(`DELETE FROM packs_worn WHERE who = ?`, who)
		return err
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO packs_worn (who, packs) VALUES (?, ?)`, who, strings.Join(ids, " "))
	return err
}

// DropWornPack takes pack id off everyone who has it on.
func (s *Store) DropWornPack(id string) error {
	worn, err := s.PacksWorn()
	if err != nil {
		return err
	}
	for who, ids := range worn {
		var kept []string
		changed := false
		for _, x := range ids {
			if x == id {
				changed = true
				continue
			}
			kept = append(kept, x)
		}
		if !changed {
			continue
		}
		if err := s.WearPacks(who, kept); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) pairs(q string) (map[string]string, error) {
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
