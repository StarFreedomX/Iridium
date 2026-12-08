package store

// goneSchema is migration 80: the working folders found gone from disk (kumo, 2026-12-08): a
// channel or session whose folder is one of them is archived for that reason until it is back
// (session/gone.go). By the computer ("" this one) and the path as written there; since (ms):
// when it was first found gone. Kept so a restart does not show them back for a moment.
const goneSchema = `CREATE TABLE gone_folders (
		computer TEXT NOT NULL,
		path     TEXT NOT NULL,
		since    INTEGER NOT NULL,
		PRIMARY KEY (computer, path)
	);`

// GoneFolder is a folder at a computer ("" this one).
type GoneFolder struct{ Computer, Path string }

// GoneFolders is every folder found gone, with when it was first found so (ms).
func (s *Store) GoneFolders() (map[GoneFolder]int64, error) {
	rows, err := s.db.Query(`SELECT computer, path, since FROM gone_folders`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[GoneFolder]int64{}
	for rows.Next() {
		var f GoneFolder
		var at int64
		if err := rows.Scan(&f.Computer, &f.Path, &at); err != nil {
			return nil, err
		}
		out[f] = at
	}
	return out, rows.Err()
}

// SetGone marks folder f gone since at (ms), or (at 0) back. A folder already gone keeps its
// first time.
func (s *Store) SetGone(f GoneFolder, at int64) error {
	if at == 0 {
		_, err := s.db.Exec(`DELETE FROM gone_folders WHERE computer = ? AND path = ?`, f.Computer, f.Path)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO gone_folders (computer, path, since) VALUES (?, ?, ?) ON CONFLICT (computer, path) DO NOTHING`, f.Computer, f.Path, at)
	return err
}
