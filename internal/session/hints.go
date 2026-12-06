package session

import (
	"slices"
	"strings"
	"sync"

	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
)

// Iridium's events waiting for a session's agent (kumo, 2026-12-01; docs/inputs.md): told in the
// Iridium's words (<iridium>) of the next input it is given, once, and kept in what it was given
// (given.go; a channel's call takes them in the middle layer: TakeHints). A credential a person
// stored from the session's composer is one (assemble.SecretStored). Not kept across a restart of
// the daemon.

// hints are the lines waiting, by session, each by its key (a credential's name: stored again,
// told once, as it is now).
type hints struct {
	mu sync.Mutex
	by map[string][]hint
}

type hint struct {
	key  string
	line string
}

// Hint keeps event line, by key, for session id's agent: told with the next input it is given.
func (m *Manager) Hint(id, key, line string) {
	m.hints.mu.Lock()
	defer m.hints.mu.Unlock()
	if m.hints.by == nil {
		m.hints.by = map[string][]hint{}
	}
	hs := slices.DeleteFunc(m.hints.by[id], func(h hint) bool { return h.key == key })
	m.hints.by[id] = append(hs, hint{key: key, line: line})
}

// TakeHints are the event lines waiting for session id's agent, gone from here; false: none.
func (m *Manager) TakeHints(id string) ([]string, bool) {
	m.hints.mu.Lock()
	hs := m.hints.by[id]
	delete(m.hints.by, id)
	m.hints.mu.Unlock()
	var out []string
	for _, h := range hs {
		out = append(out, h.line)
	}
	return out, len(out) > 0
}

// hintsAfter: a message of words takes the events waiting with it, unless it is a command
// (/compact…) or Iridium's or a channel's words, whose events the middle layer puts in.
func hintsAfter(words string) bool {
	return !strings.HasPrefix(words, "/") && !assemble.Framed(words)
}
