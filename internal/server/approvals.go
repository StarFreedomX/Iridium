package server

import (
	"cmp"
	"errors"
	"net/http"
	"slices"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"
)

// Approvals (kumo, 2026-12-01; api.Approval): what waits on a person's yes or no, of the turns
// that person began (the caller's own: whose turn raised each, origin.go), in one list: the desktop app pops each up in turn, in the corner
// where the system's notifications are; a page shows the same as its session's card.

func (s *Server) approvalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/internal/approvals", s.approvals)
	mux.HandleFunc("POST /v1/internal/sessions/{id}/confirm", s.use(s.askApproval))
	// Its old name, deprecated, kept one version for agents told of it before (kumo, 2026-12-07:
	// "approval" read as a step let through; the step is handed to a person to confirm).
	mux.HandleFunc("POST /v1/internal/sessions/{id}/approval", s.use(s.askApproval))
}

// askApproval: Claude, a step its auto mode denied, is put in manual mode for that one step
// (session.AskApproval); only the session's own agent asks it.
func (s *Server) askApproval(w http.ResponseWriter, r *http.Request) {
	c, id := callerOf(r), r.PathValue("id")
	if c.session != id {
		forbid(w, errors.New("only the session's own agent asks for its step (internal/sessions/<id>/confirm)"))
		return
	}
	var req api.ApprovalAsk
	if !readJSON(w, r, &req) {
		return
	}
	st, err := s.ss.AskApproval(r.Context(), id, req.Reason)
	if err != nil {
		s.error(w, err)
		return
	}
	reply(w, http.StatusOK, st)
}

// approvals lists what waits on the caller: the steps (and manual asks) its own turns raised, in
// the sessions it may answer, by sessions as the list has them; then those of the sessions
// another Iridium runs for this one, whose asks that one says are of the caller's turns
// (api.Ask.For: askOriginOf).
func (s *Server) approvals(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !c.person() {
		forbid(w, errors.New("a person's: what waits on them"))
		return
	}
	out := api.Approvals{Pending: []api.Approval{}}
	list, err := s.m.List(r.Context())
	if err != nil {
		s.error(w, err)
		return
	}
	for _, ss := range list {
		if ss.Status != api.StatusWaiting {
			continue
		}
		st, err := s.ss.State(ss.ID)
		if err != nil {
			continue
		}
		out.Pending = append(out.Pending, s.approvalsOf(c, ss, st.Asks)...)
	}
	if s.far != nil {
		far := s.far.FarStates()
		slices.SortFunc(far, func(a, b api.SessionState) int { return cmp.Compare(a.ID, b.ID) })
		for _, st := range far {
			if !st.Offline && len(st.Asks) > 0 {
				out.Pending = append(out.Pending, s.approvalsOf(c, st.Session, st.Asks)...)
			}
		}
	}
	reply(w, http.StatusOK, out)
}

// approvalsOf are the asks of session ss that wait on c: steps and manual asks its turns raised,
// where it may answer them.
func (s *Server) approvalsOf(c caller, ss api.Session, asks []api.Ask) []api.Approval {
	var out []api.Approval
	for _, a := range asks {
		if a.Kind != "permission" && a.Kind != session.AskManual {
			continue
		}
		// Told to the one whose turn raised it alone (origin.go; kumo, 2026-12-04: they
		// popped up at everyone who might answer; 2026-12-08: never at the host for a turn
		// another Iridium's person woke): another who may answer it has its card in the session.
		if o, ok := s.askOriginOf(ss.ID, a.RequestID); !ok || o.App != c.App || o.ID() != c.ID() {
			continue
		}
		if s.mayAnswerAsk(c, ss.ID, a.RequestID) != nil {
			break
		}
		if a.Card == nil {
			a.Card = session.CardOf(ss.ID, a)
		}
		ask := a
		out = append(out, api.Approval{ID: "step:" + ss.ID + ":" + a.RequestID, Kind: "step", Session: ss.ID, Name: s.askerName(ss), Agent: ss.Agent, Cwd: ss.Cwd, Ask: &ask})
	}
	return out
}

// askerName is what an ask of session ss is told as: its agent's shown name (channel.Shown: its
// name, else its model's), never its first input (kumo, 2026-12-08: an agent's session's title
// is the channel's words that woke it); a row of no agent, as the list has it.
func (s *Server) askerName(ss api.Session) string {
	if ss.Agent != "" && !ss.Channel && s.ch != nil {
		return s.ch.Shown(ss.ID)
	}
	return cmp.Or(ss.Name, ss.Title)
}
