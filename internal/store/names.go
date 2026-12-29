package store

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/namepool"
)

// ErrNickTaken rejects an explicit choice of a name already in use.
var ErrNickTaken = namepool.ErrNickTaken

// AgentNames includes archived agents and excludes sessions without a name.
func (s *Store) AgentNames() (map[string]string, error) {
	return s.sessionTexts(`SELECT session, name FROM agent_names`)
}

// SetAgentCalled writes the agent's own name. SetAgentName writes a session title.
func (s *Store) SetAgentCalled(id, name string) error {
	return s.WithNameTx(id, func(tx namepool.Tx) error { return tx.Claim(name) })
}

// Claim is shared by automatic assignment, explicit names and clearing a name.
func (p *poolTx) Claim(name string) error {
	var far bool
	if err := p.tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM meta WHERE key=? AND value<>'')`, "far:"+p.id).Scan(&far); err != nil {
		return err
	}
	if far {
		return namepool.ErrFarNick
	}
	if err := p.st.checkName(p.tx, p.member, name); err != nil {
		return err
	}
	var err error
	if name == "" {
		_, err = p.tx.Exec(`DELETE FROM agent_names WHERE session=?`, p.id)
	} else {
		_, err = p.tx.Exec(`INSERT INTO agent_names (session, name) VALUES (?, ?) ON CONFLICT (session) DO UPDATE SET name = excluded.name`, p.id, name)
	}
	if err == nil {
		p.claimed = true
	}
	return err
}

// SetChannelNick never creates a new member. The channel node owns this
// nickname even when a different node hosts the agent.
func (s *Store) SetChannelNick(channel, id, nick string) error {
	member := ident.AgentOf(s.Node(), id)
	err := s.Tx(func(tx *sql.Tx) error {
		if err := s.checkName(tx, member, nick); err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE channel_members SET nick = ? WHERE channel = ? AND member = ?`, nick, channel, member)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return fault.New(fault.NoSuchMember, "no such member")
		}
		return nil
	})
	if err == nil {
		s.nameRevision.Add(1)
	}
	return err
}

// ActiveName is a local login (a person, a Bot), an active agent's name or its explicit channel nickname.
type ActiveName struct {
	Member, Name, Channel string
}

// ActiveNames reads the same names the next write will check. A session hosted for
// another node is still active here, even though the sidebar omits it.
func (s *Store) ActiveNames() ([]ActiveName, error) { return s.activeNames(s.db) }

func (s *Store) activeNames(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]ActiveName, error) {
	rows, err := q.Query(`WITH active AS (
        SELECT session FROM shown WHERE shown = 1 AND agent <> ''
        AND NOT EXISTS (SELECT 1 FROM meta WHERE key = 'far:' || session AND value <> '')
    )
    SELECT ?1 || '/' || id, name, '' FROM logins WHERE app = ?1 AND id NOT LIKE 'agent:%'
    UNION ALL SELECT ?2 || session, name, '' FROM agent_names WHERE session IN active
    UNION ALL SELECT member, nick, channel FROM channel_members
        WHERE nick <> '' AND member IN (SELECT ?2 || session FROM active)`, s.Node(), ident.AgentOf(s.Node(), ""))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []ActiveName
	for rows.Next() {
		var n ActiveName
		if err := rows.Scan(&n.Member, &n.Name, &n.Channel); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// checkName runs under the same write lock as the name or visibility change.
func (s *Store) checkName(tx *sql.Tx, member, name string) error {
	if name == "" {
		return nil
	}
	names, err := s.activeNames(tx)
	if err != nil {
		return err
	}
	if deliver.Reserved(name) {
		return fmt.Errorf("%q: %w", name, ErrNickTaken)
	}
	for _, n := range names {
		if n.Member != member && strings.EqualFold(n.Name, name) {
			return fmt.Errorf("%q: %w", name, ErrNickTaken)
		}
	}
	return nil
}

// A restore or upgrade may release names without going through the channel
// service. Invalidate its index once, after the whole change is visible.
type nameTx struct {
	*sql.Tx
	cleared bool
}

func (s *Store) clearingNames(f func(*nameTx) error) error {
	var change nameTx
	err := s.Tx(func(tx *sql.Tx) error {
		change.Tx = tx
		return f(&change)
	})
	if err == nil && change.cleared {
		s.nameRevision.Add(1)
	}
	return err
}

// NameRevision invalidates cached names after assignments, renames, restores and upgrades.
func (s *Store) NameRevision() uint64 { return s.nameRevision.Load() }

// clearName releases only this agent's occurrences of a conflicting name.
// Other channel nicknames and other owners keep theirs.
func (s *Store) clearName(tx *nameTx, member, name string) error {
	id, ok := s.SessionOfMember(member)
	if !ok {
		return nil
	}
	tx.cleared = true
	result, err := tx.Exec(`DELETE FROM agent_names WHERE session = ? AND name = ?`, id, name)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 0 {
		// Ask for a name on the next call even if the last request was recent.
		if _, err := tx.Exec(`UPDATE ledgers SET data = json_remove(data, '$.nickAt') WHERE session = ? AND channel = ''`, id); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`UPDATE channel_members SET nick = '' WHERE member = ? AND nick = ?`, member, name)
	return err
}

// restoreNames keeps names that are still free. Earlier sessions in the same
// transaction are already visible to checkName.
func (s *Store) restoreNames(tx *nameTx, session string) error {
	member := ident.AgentOf(s.Node(), session)
	names, err := strs(tx, `SELECT name FROM agent_names WHERE session = ?
        UNION SELECT nick FROM channel_members WHERE member = ? AND nick <> ''`, session, member)
	if err != nil {
		return err
	}
	for _, name := range names {
		err := s.checkName(tx.Tx, member, name)
		if errors.Is(err, ErrNickTaken) {
			if err := s.clearName(tx, member, name); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

// UpgradeActiveNames removes generated channel nicknames and releases duplicate
// local names. A login keeps its name. Among agents the last active session wins.
func (s *Store) UpgradeActiveNames(updatedAt func(string) int64) error {
	result, err := s.db.Exec(`UPDATE channel_members SET nick = '', nick_given = 0 WHERE nick_given <> 0`)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	// Reading a session's state also reads the store. Resolve duplicates
	// after removing generated nicknames and before the write transaction.
	names, err := s.ActiveNames()
	if err != nil {
		return err
	}
	groups := make(map[string][]ActiveName)
	for _, n := range names {
		k := gate.NameKey(n.Name)
		groups[k] = append(groups[k], n)
	}
	var release []ActiveName
	for name, rows := range groups {
		if len(rows) == 1 && !deliver.Reserved(name) {
			continue
		}
		latest := make(map[string]int64)
		keep := ""
		for _, n := range rows {
			id, agent := s.SessionOfMember(n.Member)
			if !agent {
				keep = n.Member // a person always keeps their login name
				break
			}
			latest[n.Member] = updatedAt(id)
		}
		if keep == "" && !deliver.Reserved(name) {
			keep = slices.MinFunc(rows, func(x, y ActiveName) int {
				a, b := x.Member, y.Member
				return cmp.Or(cmp.Compare(latest[b], latest[a]), cmp.Compare(a, b))
			}).Member
		}
		for _, n := range rows {
			if n.Member != keep {
				release = append(release, n)
			}
		}
	}
	return s.clearingNames(func(tx *nameTx) error {
		tx.cleared = count > 0
		for _, n := range release {
			if err := s.clearName(tx, n.Member, n.Name); err != nil {
				return err
			}
		}
		// A previous release already moved some login keys to the local agent IDs.
		agents := ident.AgentOf(s.Node(), "*")
		if _, err := tx.Exec(`DELETE FROM profiles WHERE key GLOB ?`, PersonProfileKey(agents)); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM meta WHERE key GLOB ?`, "linkfor:"+agents)
		return err
	})
}
