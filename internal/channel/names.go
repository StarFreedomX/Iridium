package channel

import (
	"cmp"

	"github.com/kumoSleeping/iridium/internal/agents"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/ident"
)

// Name is the name session's agent chose ("" none yet). One another Iridium runs: the one it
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

// SetName changes the name where the agent runs. Empty removes it.
func (s *Service) SetName(session, name string) error {
	if name != "" && !deliver.NickSyntax(name) {
		return ErrNick
	}
	if _, far := s.far(session); far {
		return ErrFarNick
	}
	defer s.changed()
	return s.st.SetAgentCalled(session, name)
}

// SetMemberNick changes only the name used in this channel. Empty uses the agent's own name.
func (s *Service) SetMemberNick(channel, session, nick string) error {
	if nick != "" && !deliver.NickSyntax(nick) {
		return ErrNick
	}
	if !s.In(channel, session) {
		return ErrNoMember
	}
	if nick == s.Name(session) {
		nick = ""
	}
	defer s.changed()
	return s.st.SetMemberNick(channel, ident.AgentOf(s.st.Node(), session), nick)
}
