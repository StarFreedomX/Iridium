package store

import (
	"database/sql"

	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/namepool"
)

type poolReader interface {
	Query(string, ...any) (*sql.Rows, error)
}

func (s *Store) poolSnapshot(q poolReader, exclude string) (namepool.Snapshot, error) {
	var p namepool.Snapshot
	custom, err := strs(q, `SELECT name FROM name_pool`)
	if err != nil {
		return p, err
	}
	active, err := s.activeNames(q)
	if err != nil {
		return p, err
	}
	p.Custom = custom
	p.Active = make(map[string]bool, len(active))
	for _, a := range active {
		if a.Member != exclude {
			p.Active[gate.NameKey(a.Name)] = true
		}
	}
	return p, nil
}

func (s *Store) ReadNamePool() (namepool.Snapshot, error) {
	p, err := s.poolSnapshot(s.db, "")
	if err != nil {
		return p, err
	}
	used, err := strs(s.db, `SELECT DISTINCT name FROM agent_names`)
	if err != nil {
		return p, err
	}
	p.UsedEver = make(map[string]bool, len(used))
	for _, name := range used {
		p.UsedEver[gate.NameKey(name)] = true
	}
	return p, nil
}

type poolTx struct {
	st         *Store
	tx         *sql.Tx
	id, member string
	claimed    bool
}

func (p *poolTx) Snapshot() (namepool.Snapshot, error) {
	return p.st.poolSnapshot(p.tx, p.member)
}

func (p *poolTx) Claim(name string) error {
	if err := p.st.checkName(p.tx, p.member, name); err != nil {
		return err
	}
	if err := putAgentName(p.tx, p.id, name); err != nil {
		return err
	}
	p.claimed = true
	return nil
}

func (s *Store) WithNameTx(id string, f func(namepool.Tx) error) error {
	p := poolTx{st: s, id: id, member: ident.AgentOf(s.Node(), id)}
	err := s.Tx(func(tx *sql.Tx) error {
		p.tx = tx
		return f(&p)
	})
	if err == nil && p.claimed {
		s.nameRevision.Add(1)
	}
	return err
}

func (s *Store) AddCustomNames(names []string) (int, error) {
	return s.writePool(names, `INSERT INTO name_pool(name,created_at) VALUES (?,?) ON CONFLICT(name) DO NOTHING`, now())
}

func (s *Store) RemoveCustomNames(names []string) (int, error) {
	return s.writePool(names, `DELETE FROM name_pool WHERE name=?`)
}

func (s *Store) writePool(names []string, query string, extra ...any) (int, error) {
	if len(names) == 0 {
		return 0, nil
	}
	count := 0
	err := s.Tx(func(tx *sql.Tx) error {
		args := append([]any{nil}, extra...)
		for _, name := range names {
			args[0] = name
			r, err := tx.Exec(query, args...)
			if err != nil {
				return err
			}
			n, err := r.RowsAffected()
			if err != nil {
				return err
			}
			count += int(n)
		}
		return nil
	})
	return count, err
}
