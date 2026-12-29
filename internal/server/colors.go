package server

import "github.com/kumoSleeping/iridium/internal/api"

// assignSessionColor keeps an explicit tag without advancing the scope's sequence.
func (s *Server) assignSessionColor(id string, color api.Color, scope string, used map[api.Color]bool) error {
	if color == "" {
		color = s.colors.Next(scope, used)
	}
	return s.st.SetColor(id, string(color))
}
