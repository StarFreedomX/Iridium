package store

import "fmt"

// What older Iridiums kept in shapes no longer read, made over once by the server's upgrade steps
// (0.2.121-*): each is run again harmlessly, changing nothing.

// SecretScopesAll makes every secret's scope that is neither "all" nor "workspaces" ("owner",
// before 2026-11-27) "all"; how many it changed.
func (s *Store) SecretScopesAll() (int64, error) {
	res, err := s.db.Exec(`UPDATE secrets SET scope = 'all' WHERE scope NOT IN ('all', 'workspaces')`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MemoriesOwnChannel takes the channel out of each memory that names its own session's (a
// session was its own channel before 2026-12-06): a memory from no channel; how many it changed.
func (s *Store) MemoriesOwnChannel() (int64, error) {
	res, err := s.db.Exec(`UPDATE memories SET channel = '', seq = 0 WHERE channel != '' AND owner = 'c:' || channel`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ScriptMakersSystem makes a script's maker or last changer "iridium" (Iridium's own id before
// 0.2.115) "system" (api.SystemID); how many scripts it changed.
func (s *Store) ScriptMakersSystem() (int64, error) {
	const one = `CASE WHEN json_valid(%[1]s) AND json_extract(%[1]s, '$.member') = 'iridium' THEN json_set(%[1]s, '$.member', 'system') ELSE %[1]s END`
	res, err := s.db.Exec(`UPDATE channel_scripts SET made = ` + fmt.Sprintf(one, "made") + `, changed = ` + fmt.Sprintf(one, "changed") + `
		WHERE (json_valid(made) AND json_extract(made, '$.member') = 'iridium') OR (json_valid(changed) AND json_extract(changed, '$.member') = 'iridium')`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
