// Package agentcolor assigns and updates agent colours on their hosting node.
package agentcolor

import (
	"cmp"
	"slices"
	"sync"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/colorseq"
	"github.com/kumoSleeping/iridium/internal/fault"
)

// Store keeps session tags on the node that runs the agent.
type Store interface {
	SetColor(session, color string) error
	SessionColor(session string) string
}

type Service struct {
	store     Store
	palette   colorseq.Palette
	assigning sync.Map // scope -> chan struct{}, closed once the tag is visible
}

func New(st Store) *Service { return &Service{store: st} }

// Lock covers the caller's read of occupied tags through the assignment.
// An agent can be in multiple channels, so acquire them in the same order.
func (s *Service) Lock(scopes ...string) func() {
	keys := slices.Clone(scopes)
	slices.Sort(keys)
	keys = slices.Compact(keys)
	done := make(chan struct{})
	for _, scope := range keys {
		for {
			prev, busy := s.assigning.LoadOrStore(scope, done)
			if !busy {
				break
			}
			<-prev.(chan struct{})
		}
	}
	return func() {
		for _, scope := range keys {
			s.assigning.Delete(scope)
		}
		close(done)
	}
}

// LinkScope groups draws by origin and channel. Older peers send only a channel name.
func LinkScope(peer, id, name string) string {
	if ch := cmp.Or(id, name); ch != "" {
		return peer + "/" + ch
	}
	return peer
}

var (
	ErrInvalidColor = fault.New(fault.BadColor, `color: a preset, #rgb, #rrggbb, rgb(r,g,b) or ""`)
	ErrColorTaken   = fault.New(fault.ColorTaken, "colour too close to another agent's in the channel")
)

// CheckChoice validates an explicit choice. Clearing the tag is always allowed.
func CheckChoice(raw api.Color, used map[api.Color]bool) (api.Color, error) {
	color, ok := api.ParseColor(string(raw))
	if !ok {
		return "", ErrInvalidColor
	}
	if colorseq.Conflicts(color, used) {
		return "", ErrColorTaken
	}
	return color, nil
}

// Preview never offers a conflicting colour, even if the palette is crowded.
func (s *Service) Preview(scope string, used map[api.Color]bool) (api.Color, error) {
	return CheckChoice(s.palette.Next(scope, used), used)
}

// AssignNew keeps an available preview, otherwise drawing against the current channel.
func (s *Service) AssignNew(id, scope string, chosen, preview api.Color, used map[api.Color]bool) error {
	if chosen != "" {
		return s.Recolor(id, chosen, used)
	}
	color, err := CheckChoice(preview, used)
	if err != nil || color == "" {
		color = s.palette.Next(scope, used)
	}
	return s.store.SetColor(id, string(color))
}

func (s *Service) Recolor(id string, raw api.Color, used map[api.Color]bool) error {
	color, err := CheckChoice(raw, used)
	if err != nil {
		return err
	}
	return s.store.SetColor(id, string(color))
}

// Get reads the saved tag, including tags of agents created before automatic assignment.
func (s *Service) Get(id string) api.Color {
	return api.Color(s.store.SessionColor(id))
}
