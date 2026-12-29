package server

import (
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Only the tags, not the members' identities, travel to a linked node.
func (s *Server) usedChannelAgentColors(ch string) map[api.Color]bool {
	ids := s.ch.Agents(ch)
	used := make(map[api.Color]bool, len(ids))
	for _, id := range ids {
		if c := s.agentColor(id, nil); c != "" {
			used[c] = true
		}
	}
	return used
}

// agentColor is an agent session's colour tag: its last state when run by another Iridium, else
// its tag stored here.
func (s *Server) agentColor(id string, over map[string]store.Overlay) api.Color {
	if s.far != nil {
		if st, ok := s.far.FarLast(id); ok {
			if st != nil {
				return st.Color
			}
			s.warmFarState(s.far.Far(id), id)
			return ""
		}
	}
	if over != nil {
		return api.Color(over[id].Color)
	}
	return s.agentColors.Get(id)
}
