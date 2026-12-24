package store

import (
	"database/sql"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// The logins of the Iridiums linked here: their people, Bots and agents, each kept as it first
// speaks. This node's (its people and Bots) are the gate's (apps.go).

// AppLogin is a login of an app other than this node's.
type AppLogin struct {
	App        string
	ID         string
	Name       string
	CreatedAt  time.Time
	ApprovedAt time.Time // zero: waiting
	LastActive time.Time
	// Agent, Runs: another Iridium's agent's login, its kind (claude, codex…) and what it runs as
	// ("Opus 5.5 High"), as its Iridium told (SetLoginAgent); "" not told, or not an agent.
	Agent, Runs string
}

// loginCache is Logins as last read, and the count of changes it was read at (as faceCache): every
// event sent to an app's connection asks for them.
type loginCache struct {
	mu   sync.Mutex
	gen  atomic.Uint64
	read atomic.Pointer[loginsAt]
}

type loginsAt struct {
	gen  uint64
	list []AppLogin
}

// loginsChanged: a login of an app other than this node's was written; Logins reads them again.
// After the write: a read begun before it is never kept as the one after it.
func (s *Store) loginsChanged() { s.logins.gen.Add(1) }

// Login is login id of app, if there is one.
func (s *Store) Login(app, id string) (AppLogin, bool, error) {
	l := AppLogin{App: app, ID: id}
	if app != s.Node() {
		all, err := s.Logins()
		if err != nil {
			return l, false, err
		}
		if i := slices.IndexFunc(all, func(x AppLogin) bool { return x.App == app && x.ID == id }); i >= 0 {
			return all[i], true, nil
		}
		return l, false, nil
	}
	var created, active int64
	var approved sql.NullInt64
	err := s.db.QueryRow(`SELECT name, created_at, approved_at, last_active, agent, runs FROM logins WHERE app = ? AND id = ?`, app, id).
		Scan(&l.Name, &created, &approved, &active, &l.Agent, &l.Runs)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, nil
	}
	if err != nil {
		return l, false, err
	}
	l.CreatedAt, l.LastActive = fromNanos(created), fromNanos(active)
	if approved.Valid {
		l.ApprovedAt = fromNanos(approved.Int64)
	}
	return l, true, nil
}

// Logins lists the logins of the apps other than this node's, waiting ones too, oldest first:
// read once, kept till one changes (loginsChanged). The list is not to be changed.
func (s *Store) Logins() ([]AppLogin, error) {
	c := &s.logins
	if r := c.read.Load(); r != nil && r.gen == c.gen.Load() {
		return r.list, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	gen := c.gen.Load()
	if r := c.read.Load(); r != nil && r.gen == gen {
		return r.list, nil
	}
	list, err := s.readLogins()
	if err != nil {
		return nil, err
	}
	c.read.Store(&loginsAt{gen, list})
	return list, nil
}

func (s *Store) readLogins() ([]AppLogin, error) {
	rows, err := s.db.Query(`SELECT app, id, name, created_at, IFNULL(approved_at, 0), last_active, agent, runs FROM logins
		WHERE app <> ? ORDER BY created_at, app, id`, s.Node())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AppLogin
	for rows.Next() {
		var l AppLogin
		var created, approved, active int64
		if err := rows.Scan(&l.App, &l.ID, &l.Name, &created, &approved, &active, &l.Agent, &l.Runs); err != nil {
			return nil, err
		}
		l.CreatedAt, l.ApprovedAt, l.LastActive = fromNanos(created), fromNanos(approved), fromNanos(active)
		out = append(out, l)
	}
	return out, rows.Err()
}

// AddApprovedLogin keeps login id of app approved, as a person allowed it with its app (pairing):
// true if it is new; one there already stays as it is.
func (s *Store) AddApprovedLogin(app, id, name string, now time.Time) (bool, error) {
	if app == s.Node() {
		return false, nil
	}
	defer s.loginsChanged()
	res, err := s.db.Exec(`INSERT OR IGNORE INTO logins (app, id, name, created_at, approved_at) VALUES (?, ?, ?, ?, ?)`, app, id, name, nanos(now), nanos(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteLogin removes login id of app (not this node's: those are the gate's): false if there was none.
func (s *Store) DeleteLogin(app, id string) (bool, error) {
	defer s.loginsChanged()
	res, err := s.db.Exec(`DELETE FROM logins WHERE app = ? AND id = ? AND app <> ?`, app, id, s.Node())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// TouchLogin sets when login id of app last spoke.
func (s *Store) TouchLogin(app, id string, now time.Time) error {
	defer s.loginsChanged()
	_, err := s.db.Exec(`UPDATE logins SET last_active = ? WHERE app = ? AND id = ?`, nanos(now), app, id)
	return err
}

// SetLoginAgent says the kind of agent login id of app (not this node's) is and what it runs as:
// false if there is none.
func (s *Store) SetLoginAgent(app, id, agent, runs string) (bool, error) {
	defer s.loginsChanged()
	res, err := s.db.Exec(`UPDATE logins SET agent = ?, runs = ? WHERE app = ? AND id = ? AND app <> ?`, agent, runs, app, id, s.Node())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RenameLogin names login id of app (not this node's): false if there is none.
func (s *Store) RenameLogin(app, id, name string) (bool, error) {
	defer s.loginsChanged()
	res, err := s.db.Exec(`UPDATE logins SET name = ? WHERE app = ? AND id = ? AND app <> ?`, name, app, id, s.Node())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
