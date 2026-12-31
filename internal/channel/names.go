package channel

import (
	"cmp"

	"github.com/kumoSleeping/iridium/internal/agents"
)

// Name is the fixed name assigned to the session ("" if unassigned). A remote agent keeps the name it
// has there.
func (s *Service) Name(session string) string {
	if st, far := s.far(session); far {
		if st == nil {
			return ""
		}
		return st.AgentName
	}
	return s.members().names[session]
}

// Display is what session's agent is shown as while it has no name: its model's name, else its
// kind's (never kept as its name).
func (s *Service) Display(session string) string {
	// A channel preview must not wait on a remote session. Its name and
	// model come from the same snapshots the peer pushes to the sidebar.
	if st, far := s.far(session); far {
		if st == nil {
			return ""
		}
		return agents.ModelName(*st)
	}
	if s.ss == nil {
		return ""
	}
	st, err := s.ss.State(session)
	if err != nil {
		return ""
	}
	return agents.ModelName(*st)
}

// Shown is what session's agent is shown as outside a channel: its name, else Display.
func (s *Service) Shown(session string) string {
	if name := s.Name(session); name != "" {
		return name
	}
	return cmp.Or(s.Display(session), "agent")
}

// ShownIn is what session's agent is shown as in channel: its name there (Member.Shown), Shown
// where it is none of channel's.
func (s *Service) ShownIn(channel, session string) string {
	ms, _ := s.Members(channel)
	for _, m := range ms {
		if m.Session == session {
			if c := m.Called(); c != "" {
				return c
			}
			break
		}
	}
	return s.Shown(session)
}

// Named are channel's members (Members), each agent with its Display where it has no name.
func (s *Service) Named(channel string) ([]Member, error) {
	ms, err := s.Members(channel)
	if err != nil {
		return nil, err
	}
	for i, m := range ms {
		if m.Agent() && m.Called() == "" {
			ms[i].Display = s.Display(m.Session)
		}
	}
	return ms, nil
}
