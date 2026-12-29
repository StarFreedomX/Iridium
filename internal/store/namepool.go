package store

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
)

// The name pool (docs/channels.md "名字池"): the built-in names (names.json, common Japanese given
// names) and the ones added here (name_pool). A new agent draws a free one: no active agent or
// login goes by it.

//go:embed names.json
var namesJSON []byte

// builtinNames are the built-in names, as names.json lists them.
var builtinNames = func() []string {
	var out []string
	if err := json.Unmarshal(namesJSON, &out); err != nil {
		panic(err)
	}
	return out
}()

// BuiltinName says whether name (any case) is a built-in one.
func BuiltinName(name string) bool {
	return slices.ContainsFunc(builtinNames, func(n string) bool { return strings.EqualFold(n, name) })
}

type poolReader interface {
	Query(string, ...any) (*sql.Rows, error)
}

// NamePool lists built-in and custom names with their usage history.
func (s *Store) NamePool() ([]api.NamePoolEntry, error) {
	return readPool(s.db)
}

func readPool(q poolReader) ([]api.NamePoolEntry, error) {
	custom, err := strs(q, `SELECT name FROM name_pool`)
	if err != nil {
		return nil, err
	}
	used, err := strs(q, `SELECT DISTINCT name FROM agent_names`)
	if err != nil {
		return nil, err
	}
	usedEver := map[string]bool{}
	for _, n := range used {
		usedEver[gate.NameKey(n)] = true
	}
	seen := map[string]bool{}
	out := make([]api.NamePoolEntry, 0, len(builtinNames)+len(custom))
	add := func(name string, builtin bool) {
		k := gate.NameKey(name)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, api.NamePoolEntry{Name: name, Builtin: builtin, UsedEver: usedEver[k]})
	}
	for _, n := range builtinNames {
		add(n, true)
	}
	for _, n := range custom {
		add(n, false)
	}
	slices.SortFunc(out, func(a, b api.NamePoolEntry) int { return strings.Compare(gate.NameKey(a.Name), gate.NameKey(b.Name)) })
	return out, nil
}

// AddNamePool adds names (valid nicks) to the pool; a built-in or present one is not added again.
func (s *Store) AddNamePool(names []string) (added int, err error) {
	ts := now()
	err = s.Tx(func(tx *sql.Tx) error {
		for _, n := range names {
			if BuiltinName(n) {
				continue
			}
			res, err := tx.Exec(`INSERT INTO name_pool (name, created_at) VALUES (?, ?) ON CONFLICT (name) DO NOTHING`, n, ts)
			if err != nil {
				return err
			}
			k, err := res.RowsAffected()
			if err != nil {
				return err
			}
			added += int(k)
		}
		return nil
	})
	return added, err
}

// RemoveNamePool takes added names away (any case); the built-in ones stay (builtin).
func (s *Store) RemoveNamePool(names []string) (removed int, builtin []string, err error) {
	err = s.Tx(func(tx *sql.Tx) error {
		for _, n := range names {
			n = strings.TrimSpace(n)
			if BuiltinName(n) {
				builtin = append(builtin, n)
				continue
			}
			res, err := tx.Exec(`DELETE FROM name_pool WHERE name = ?`, n)
			if err != nil {
				return err
			}
			k, err := res.RowsAffected()
			if err != nil {
				return err
			}
			removed += int(k)
		}
		return nil
	})
	return removed, builtin, err
}

type NameRequest struct {
	Session, Nick string
	AutoNick      bool
}

// PoolDraw is the name given (Name; "" none free) and, for a draw (Auto), how many stay free.
type PoolDraw struct {
	Name      string
	Auto      bool
	Remaining int
}

// AssignPoolName claims the requested name or draws a free one under the same lock as manual renames.
func (s *Store) AssignPoolName(req NameRequest) (PoolDraw, error) {
	var draw PoolDraw
	member := ident.AgentOf(s.Node(), req.Session)
	err := s.Tx(func(tx *sql.Tx) error {
		if name := req.Nick; name != "" {
			if !deliver.ValidNick(name) {
				return fmt.Errorf("%q: %w", name, ErrNickTaken)
			}
			if err := s.checkName(tx, member, name); err == nil {
				draw.Name = name
				return putAgentName(tx, req.Session, name)
			} else if !req.AutoNick || !errors.Is(err, ErrNickTaken) {
				return err
			}
		}
		draw.Auto = true
		active, err := s.activeNames(tx)
		if err != nil {
			return err
		}
		taken := map[string]bool{}
		for _, a := range active {
			if a.Member != member {
				taken[gate.NameKey(a.Name)] = true
			}
		}
		pool, err := readPool(tx)
		if err != nil {
			return err
		}
		var free []string
		for _, e := range pool {
			if !taken[gate.NameKey(e.Name)] {
				free = append(free, e.Name)
			}
		}
		if len(free) == 0 {
			return nil
		}
		draw.Name = free[rand.IntN(len(free))]
		draw.Remaining = len(free) - 1
		return putAgentName(tx, req.Session, draw.Name)
	})
	if err == nil && draw.Name != "" {
		s.nameRevision.Add(1)
	}
	return draw, err
}
