// Package namepool assigns and changes agent names and manages the node's pool.
package namepool

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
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
	SetChannelNick(channel, id, nick string) error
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

// Suggestions samples free names without reserving them.
func (s *Service) Suggestions(limit int) ([]string, error) {
	pool, err := s.store.ReadNamePool()
	if err != nil {
		return nil, err
	}
	free := pool.freeNames()
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	return free[:min(limit, len(free))], nil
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
	skip := make(map[string]bool, len(exclude))
	for _, name := range exclude {
		skip[gate.NameKey(name)] = true
	}
	free := slices.DeleteFunc(pool.freeNames(), func(name string) bool { return skip[gate.NameKey(name)] })
	if len(free) == 0 {
		return "", nil
	}
	return free[rand.IntN(len(free))], nil
}

// AssignNew draws only for a channel agent without a chosen name.
func (s *Service) AssignNew(id, nick, preview string, forChannel bool) (Draw, error) {
	if nick != "" {
		if err := s.Rename(id, nick, false); err != nil {
			return Draw{}, err
		}
		return Draw{Name: nick}, nil
	}
	if !forChannel {
		return Draw{}, nil
	}
	draw := Draw{Auto: true}
	err := s.store.WithNameTx(id, func(tx Tx) error {
		pool, err := tx.Snapshot()
		if err != nil {
			return err
		}
		free := pool.freeNames()
		draw.Empty = len(free) == 0
		draw.Remaining = max(0, len(free)-1)
		draw.Low = draw.Remaining <= LowWater
		if draw.Empty {
			return nil
		}
		// Claim only a name still in the free pool, with its stored spelling.
		if preview != "" {
			key := gate.NameKey(preview)
			if i := slices.IndexFunc(free, func(n string) bool { return gate.NameKey(n) == key }); i >= 0 {
				draw.Name = free[i]
			}
		}
		if draw.Name == "" {
			draw.Name = free[rand.IntN(len(free))]
		}
		return tx.Claim(draw.Name)
	})
	if err != nil {
		return Draw{}, err
	}
	return draw, nil
}

// Rename changes the agent's own name at the node hosting it.
func (s *Service) Rename(id, name string, byAgent bool) error {
	if err := Validate(name); err != nil {
		return err
	}
	err := s.store.SetAgentCalled(id, name)
	return s.conflict(err, byAgent, "Choose another with ir api PATCH internal/self name=<name>.")
}

// RenameInChannel changes only this channel's nickname.
func (s *Service) RenameInChannel(channel, id, own, nick string, byAgent bool) error {
	if err := Validate(nick); err != nil {
		return err
	}
	err := s.store.SetChannelNick(channel, id, ChannelNick(own, nick))
	return s.conflict(err, byAgent, "Choose another nickname.")
}

func (s *Service) conflict(err error, byAgent bool, hint string) error {
	if !byAgent || !errors.Is(err, ErrNickTaken) {
		return err
	}
	if names, _ := s.Suggestions(6); len(names) > 0 {
		hint += " Suggestions: " + strings.Join(names, ", ")
	}
	return fmt.Errorf("%w. %s", err, hint)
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
