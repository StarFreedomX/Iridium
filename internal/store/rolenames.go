package store

import (
	"database/sql"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// RoleNamesBack gives each session started as a role, with no name of its own, the role's name.
// 0.2.113 dropped which role a session was (session_roles) before names were made of it, and the
// 111 sessions of the main instance started as one were shown by their model (kumo, 2026-12-07:
// two "claude-opus-5-5" in one channel); migration 71 now does it first. Which role: the
// database's copy from before that migration (<path>.v<N>.bak holding session_roles, the newest),
// else the role whose whole memory the session holds (71 copied it to each). The names given.
func (s *Store) RoleNamesBack() (int, error) {
	roleOf, err := s.rolesBefore()
	if err != nil {
		return 0, err
	}
	if len(roleOf) == 0 {
		if roleOf, err = s.rolesByMemory(); err != nil {
			return 0, err
		}
	}
	n := 0
	for session, name := range roleOf {
		r, err := s.db.Exec(`INSERT OR IGNORE INTO agent_names (session, name) VALUES (?, ?)`, session, name)
		if err != nil {
			return n, err
		}
		if k, _ := r.RowsAffected(); k > 0 {
			n++
		}
	}
	return n, nil
}

// rolesBefore: session → its role's name, from the newest copy of the database that still has
// session_roles; none: empty.
func (s *Store) rolesBefore() (map[string]string, error) {
	if s.path == "" {
		return nil, nil
	}
	baks, _ := filepath.Glob(s.path + ".v*.bak")
	version := func(p string) int {
		v, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(p, s.path+".v"), ".bak"))
		return v
	}
	sort.Slice(baks, func(i, j int) bool { return version(baks[i]) > version(baks[j]) })
	for _, b := range baks {
		db, err := sql.Open("sqlite", "file:"+b+"?mode=ro")
		if err != nil {
			continue
		}
		out, ok := func() (map[string]string, bool) {
			defer db.Close()
			var t string
			if db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'session_roles'`).Scan(&t) != nil {
				return nil, false
			}
			rows, err := db.Query(`SELECT sr.session, r.name FROM session_roles sr JOIN roles r ON r.id = sr.role WHERE r.name != ''`)
			if err != nil {
				return nil, false
			}
			defer rows.Close()
			out := map[string]string{}
			for rows.Next() {
				var session, name string
				if rows.Scan(&session, &name) == nil {
					out[session] = name
				}
			}
			return out, rows.Err() == nil
		}()
		if ok {
			return out, nil
		}
	}
	return nil, nil
}

// rolesByMemory: session → the name of the one role whose memory (not none) the session holds
// whole; a session two roles' would fit, or none, is left out.
func (s *Store) rolesByMemory() (map[string]string, error) {
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='memories'`).Scan(&n); err != nil || n == 0 {
		return nil, err
	}
	type role struct {
		name string
		mem  map[string]bool
	}
	var roles []role
	rows, err := s.db.Query(`SELECT role_name, owner, text FROM memories WHERE role_name != '' ORDER BY owner`)
	if err != nil {
		return nil, err
	}
	last := ""
	for rows.Next() {
		var name, owner, text string
		if err := rows.Scan(&name, &owner, &text); err != nil {
			rows.Close()
			return nil, err
		}
		if owner != last {
			roles = append(roles, role{name: name, mem: map[string]bool{}})
			last = owner
		}
		roles[len(roles)-1].mem[text] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(roles) == 0 {
		return nil, err
	}
	held := map[string]map[string]bool{}
	rows, err = s.db.Query(`SELECT substr(owner, 3), text FROM memories WHERE owner LIKE 'c:%'`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var session, text string
		if err := rows.Scan(&session, &text); err != nil {
			rows.Close()
			return nil, err
		}
		if held[session] == nil {
			held[session] = map[string]bool{}
		}
		held[session][text] = true
	}
	rows.Close()
	out := map[string]string{}
	for session, mem := range held {
		match := ""
		for _, r := range roles {
			whole := true
			for t := range r.mem {
				if !mem[t] {
					whole = false
					break
				}
			}
			if whole {
				if match != "" {
					match = ""
					break
				}
				match = r.name
			}
		}
		if match != "" {
			out[session] = match
		}
	}
	return out, rows.Err()
}
