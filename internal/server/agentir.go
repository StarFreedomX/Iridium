package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

// An agent's ir goes to the Iridium its turn's call came from (docs/route.md "接缝"): this one,
// or, for a session this one runs for another (B) in a turn B called, B, through the link to it.
// B says it takes it (sessions.TakesIr); one before 0.2.111 does not, and its agents' ir stays
// here as before.

// irAt is where an agent's ir goes when its turn's call is another Iridium's (route.Call.Ir).
type irAt interface {
	// Serve serves r at Iridium ir (a link's ID here) as the agent of session (its ID here).
	// False: that Iridium takes none (before 0.2.111, or not linked now); nothing written.
	Serve(w http.ResponseWriter, r *http.Request, ir, session string) bool
	// Takes: Iridium ir takes what (sessions.TakesIr, TakesLinks), as its hello said.
	Takes(ir, what string) bool
}

// linkIr is irAt over the links: B's answer, sent on with this Iridium's TOKEN for B.
type linkIr struct {
	s *Server
	// takes: by link ID, what B takes of this Iridium ([]string; its hello, linkPeer.Greeted).
	takes *sync.Map
}

func (x linkIr) Takes(ir, what string) bool {
	t, _ := x.takes.Load(ir)
	l, _ := t.([]string)
	return slices.Contains(l, what)
}

func (x linkIr) Serve(w http.ResponseWriter, r *http.Request, ir, id string) bool {
	if !x.Takes(ir, sessions.TakesIr) || x.s.links == nil {
		return false
	}
	// B's ID for it: "<whose>/<B's ID>" (session.DrivenKey).
	_, there, ok := strings.Cut(x.s.st.Kept(session.DrivenKey+id), "/")
	if !ok || there == "" {
		return false
	}
	return x.s.links.Forward(w, r, ir, there)
}

// Greeted: B's hello, what it takes of this Iridium (sessions.Peer).
func (p linkPeer) Greeted(h sessions.Hello) {
	if x, ok := p.s.ir.(linkIr); ok {
		x.takes.Store(p.l.ID, slices.Clone(h.Takes))
	}
}

// toCaller serves r where its agent's turn was called (irAt), when that is another Iridium:
// a Satori call of an agent's ir (or one about itself: callerSelf; or one about the terminals
// and computers there: callerPlace), in a turn of a call from there. False: served here.
func (s *Server) toCaller(w http.ResponseWriter, r *http.Request) bool {
	c := callerOf(r)
	ir := s.calledAt(c)
	return ir != "" && s.ir.Serve(w, r, ir, c.session)
}

// calledAt is the Iridium (a link's ID) that called c's turn, an agent's, when another one
// (route.Call.Ir) that takes its ir (sessions.TakesIr): where its ir goes (toCaller), and its
// computers are (placeCaller). "": this one.
func (s *Server) calledAt(c caller) string {
	if c.session == "" || !c.byAgent() || s.ir == nil {
		return ""
	}
	call, ok := s.route.WorkChannel(c.session)
	if !ok || call.Ir == "" || !s.ir.Takes(call.Ir, sessions.TakesIr) {
		return ""
	}
	return call.Ir
}

// callerSelf: r is one of Iridium's own routes an agent's ir asks of itself in the channels it is
// in, sent on with its Satori calls (toCaller): GET internal/self, POST
// internal/sessions/<id>/interrupt (the ids, the nicks, the channel's prompt gave it are that
// Iridium's). Not PATCH internal/self: its nick and its card are this Iridium's, which runs it
// (docs/link.md); the other shows what this one gives.
func callerSelf(r *http.Request) bool {
	rest, ok := strings.CutPrefix(r.URL.Path, "/v1/internal/")
	if !ok {
		return false
	}
	if rest == "self" {
		return r.Method == http.MethodGet
	}
	id, ok := strings.CutPrefix(rest, "sessions/")
	id, ok2 := strings.CutSuffix(id, "/interrupt")
	return ok && ok2 && id != "" && !strings.Contains(id, "/") && r.Method == http.MethodPost
}

// linkAgent is the caller of a request another Iridium (A) sent on for the agent of session id,
// one A runs for this one (irAt at A): A's own TOKEN (id, a linked Iridium's app), and the
// session one this one keeps as that app's. As a local agent's ir is (withAgent, socketHandler):
// the person here its turn is for (actsAs; kumo, 2026-12-09: 谁叫的给谁, 远端和本地一样), their
// computers, their class; a turn of that app's own (farSelf: one A began), as its TOKEN says. Its
// session's either way: what it may do is that session's, a member of the channels it is in;
// via says it runs at A, not here.
func (s *Server) linkAgent(id gate.Identity, sid string) (caller, bool) {
	info, ok := s.gate().Endpoint(id.App)
	if !ok || info.Kind != gate.KindChannel || info.Type != linkAppType {
		return caller{}, false
	}
	if r, ok := s.farOf(sid); !ok || r.App != id.App {
		return caller{}, false
	}
	c := caller{Identity: id, agent: true, session: sid, via: id.App}
	if o, ok := s.actsAs(sid); ok && o.App != id.App {
		c.Identity = o
	}
	c.Identity.Session = sid
	return c, true
}

// callerPlace: r, an agent's ir in a turn another Iridium (B) called, is about what of B's has
// no folder here (toCaller sends it there, B answering as to a local agent of the person its turn
// is for): the computers it may use (GET internal/apps), and the terminals, all there (that
// person is no termUser here): their list, one of them, ir sh at a computer there (placeCaller).
func (s *Server) callerPlace(r *http.Request) bool {
	switch {
	case r.Method == http.MethodGet && (r.URL.Path == "/v1/internal/apps" || r.URL.Path == "/v1/internal/terms"):
		return true
	case r.URL.Path == "/v1/internal/terms/run" && r.Method == http.MethodPost:
		var req api.TermRun
		if !peekJSON(r, &req) {
			return false
		}
		_, kind, err := s.placeRef(callerOf(r), req.Computer)
		return err == nil && kind == placeCaller
	}
	id, ok := strings.CutPrefix(r.URL.Path, "/v1/internal/terms/")
	return ok && id != "" && id != "run"
}

// peekJSON reads r's JSON body into v and puts it back for what serves r. False: none read.
func peekJSON(r *http.Request, v any) bool {
	if r.Body == nil {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = io.NopCloser(bytes.NewReader(b))
	return err == nil && json.Unmarshal(b, v) == nil
}
