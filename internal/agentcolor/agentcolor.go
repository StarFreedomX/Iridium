// Package agentcolor assigns a persistent colour when a channel agent is created.
package agentcolor

import (
	"cmp"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/colorseq"
)

// Store keeps session tags on the node that runs the agent.
type Store interface {
	SetColor(session, color string) error
	SessionColor(session string) string
}

type Service struct {
	store   Store
	palette colorseq.Palette
}

func New(st Store) *Service { return &Service{store: st} }

// LinkScope groups draws by origin and channel. Older peers send only a channel name.
func LinkScope(peer, id, name string) string {
	if ch := cmp.Or(id, name); ch != "" {
		return peer + "/" + ch
	}
	return peer
}

// AssignNew draws once for a new agent, avoiding the colours already in its channel.
func (s *Service) AssignNew(id, scope string, used map[api.Color]bool) error {
	return s.store.SetColor(id, string(s.palette.Next(scope, used)))
}

// Get reads the saved tag, including tags of agents created before automatic assignment.
func (s *Service) Get(id string) api.Color {
	return api.Color(s.store.SessionColor(id))
}
