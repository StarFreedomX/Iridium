// Package namepool assigns node-wide agent names and manages the node's pool.
package namepool

import (
	_ "embed"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
)

const LowWater = 5

var (
	ErrFixedName     = fault.New(fault.BadRequest, "an agent's name cannot be edited. Set nick with PATCH /v1/internal/channels/{id}/members/{member} (use self for your own nickname)")
	ErrInvalidNick   = fault.New(fault.BadNick, "a name is letters, digits, _ and -, at most 32")
	ErrNickTaken     = fault.New(fault.NickTaken, "name already in use")
	ErrFarNick       = fault.New(fault.FarNick, "another Iridium runs this agent: its name is set there")
	errNamesRequired = fault.New(fault.BadRequest, "names required")
)

//go:embed names.json
var namesJSON []byte

var builtinNames []string
var builtins = map[string]bool{}

func init() {
	if err := json.Unmarshal(namesJSON, &builtinNames); err != nil {
		panic(err)
	}
	for _, n := range builtinNames {
		builtins[gate.NameKey(n)] = true
	}
}

func Builtin(name string) bool { return builtins[gate.NameKey(name)] }
func BuiltinNames() []string   { return slices.Clone(builtinNames) }

// Active and UsedEver are keyed by the same case-folded spelling used for login names.
type Snapshot struct {
	Custom           []string
	Active, UsedEver map[string]bool
}

// A transaction is bound to the new agent. A concurrent rename cannot
// claim a name between reading the active set and writing the choice.
type Tx interface {
	Snapshot() (Snapshot, error)
	Claim(name string) error
}

type Store interface {
	ReadNamePool() (Snapshot, error)
	WithNameTx(id string, f func(Tx) error) error
	SetAgentCalled(id, name string) error
	AddCustomNames(names []string) (int, error)
	RemoveCustomNames(names []string) (int, error)
}

type Service struct{ store Store }

func New(st Store) *Service { return &Service{store: st} }

// Each spelling has one chance in the draw, including names added by hand.
func (p Snapshot) names() []string {
	names := BuiltinNames()
	seen := make(map[string]bool, len(p.Custom))
	for _, n := range p.Custom {
		key := gate.NameKey(n)
		if !builtins[key] && !seen[key] {
			names = append(names, n)
			seen[key] = true
		}
	}
	return names
}

func (p Snapshot) freeNames() []string {
	return slices.DeleteFunc(p.names(), func(name string) bool { return p.Active[gate.NameKey(name)] })
}

type Draw struct {
	Name             string
	Remaining        int
	Auto, Low, Empty bool
}

// Validate checks the spelling only. An empty name clears an override.
// The store checks reservations and ownership under the write lock.
func Validate(name string) error {
	if name != "" && !deliver.NickSyntax(name) {
		return ErrInvalidNick
	}
	return nil
}

// ChannelNick keeps an agent following its own name when the two match.
func ChannelNick(own, nick string) string {
	if nick == own {
		return ""
	}
	return nick
}

// Preview samples a name without claiming it. Other cards may have names
// from different hosts, so exclude their suggestions and explicit choices.
func (s *Service) Preview(exclude []string) (string, error) {
	pool, err := s.store.ReadNamePool()
	if err != nil {
		return "", err
	}
	return pool.Draw("", exclude...).Name, nil
}

// Draw picks from this snapshot without reserving a name. The caller
// performing an assignment commits the choice in the same transaction.
func (p Snapshot) Draw(preview string, exclude ...string) Draw {
	free := p.freeNames()
	if len(exclude) != 0 {
		skip := make(map[string]bool, len(exclude))
		for _, name := range exclude {
			skip[gate.NameKey(name)] = true
		}
		free = slices.DeleteFunc(free, func(name string) bool { return skip[gate.NameKey(name)] })
	}
	draw := Draw{Auto: true, Empty: len(free) == 0, Remaining: max(0, len(free)-1)}
	draw.Low = draw.Remaining <= LowWater
	if draw.Empty {
		return draw
	}
	if preview != "" {
		key := gate.NameKey(preview)
		if i := slices.IndexFunc(free, func(n string) bool { return gate.NameKey(n) == key }); i >= 0 {
			draw.Name = free[i]
			return draw
		}
	}
	draw.Name = free[rand.IntN(len(free))]
	return draw
}

// AssignNew draws only for a channel agent without a chosen name.
func (s *Service) AssignNew(id, nick, preview string, forChannel bool, skip ...string) (Draw, error) {
	if nick != "" {
		if err := Validate(nick); err != nil {
			return Draw{}, err
		}
		if err := s.store.SetAgentCalled(id, nick); err != nil {
			return Draw{}, err
		}
		return Draw{Name: nick}, nil
	}
	if !forChannel {
		return Draw{}, nil
	}
	var draw Draw
	err := s.store.WithNameTx(id, func(tx Tx) error {
		pool, err := tx.Snapshot()
		if err != nil {
			return err
		}
		draw = pool.Draw(preview, skip...)
		if draw.Empty {
			return nil
		}
		return tx.Claim(draw.Name)
	})
	if err != nil {
		return Draw{}, err
	}
	return draw, nil
}

func (s *Service) List() (api.NamePool, error) {
	p, err := s.store.ReadNamePool()
	if err != nil {
		return api.NamePool{}, err
	}
	names := p.names()
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(gate.NameKey(a), gate.NameKey(b)) })
	result := api.NamePool{Total: len(names), Entries: make([]api.NamePoolEntry, 0, len(names))}
	for _, n := range names {
		key := gate.NameKey(n)
		active := p.Active[key]
		if active {
			result.Active++
		}
		result.Entries = append(result.Entries, api.NamePoolEntry{Name: n, Builtin: builtins[key], UsedEver: p.UsedEver[key], Active: active})
	}
	result.Free = result.Total - result.Active
	return result, nil
}

func (s *Service) Add(raw []string) (api.NamePoolAddResult, error) {
	var out api.NamePoolAddResult
	var names []string
	supplied := false
	for _, value := range raw {
		n := strings.TrimSpace(value)
		if n == "" {
			continue
		}
		supplied = true
		if !deliver.ValidNick(n) {
			out.Invalid = append(out.Invalid, n)
		} else if !Builtin(n) {
			names = append(names, n)
		}
	}
	if !supplied {
		return out, errNamesRequired
	}
	added, err := s.store.AddCustomNames(names)
	if err != nil {
		return out, err
	}
	pool, err := s.List()
	out.Added, out.Total, out.Free = added, pool.Total, pool.Free
	return out, err
}

func (s *Service) Remove(raw []string) (api.NamePoolRemoveResult, error) {
	var out api.NamePoolRemoveResult
	if len(raw) == 0 {
		return out, errNamesRequired
	}
	var names []string
	for _, value := range raw {
		n := strings.TrimSpace(value)
		if Builtin(n) {
			out.Builtin = append(out.Builtin, n)
		} else if n != "" {
			names = append(names, n)
		}
	}
	removed, err := s.store.RemoveCustomNames(names)
	if err != nil {
		return out, err
	}
	pool, err := s.List()
	out.Removed, out.Total, out.Free = removed, pool.Total, pool.Free
	return out, err
}
