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
	"github.com/kumoSleeping/iridium/internal/place"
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
// a Satori call of an agent's ir (or one about itself: callerSelf; or one naming a computer
// there: callerPlace), in a turn of a call from there. False: served here.
func (s *Server) toCaller(w http.ResponseWriter, r *http.Request) bool {
	c, ok := r.Context().Value(callerKey{}).(caller)
	if !ok || c.session == "" || !c.byAgent() || s.ir == nil {
		return false
	}
	call, ok := s.route.WorkChannel(c.session)
	if !ok || call.Ir == "" {
		return false
	}
	return s.ir.Serve(w, r, call.Ir, c.session)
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
// computers, their class; a turn of none here's (one A began itself), that app. Its session's
// either way: what it may do is that session's, a member of the channels it is in; linked says
// it runs at A, not here.
func (s *Server) linkAgent(id gate.Identity, sid string) (caller, bool) {
	info, ok := s.gate().Endpoint(id.App)
	if !ok || info.Kind != gate.KindChannel || info.Type != linkAppType {
		return caller{}, false
	}
	if r, ok := s.farOf(sid); !ok || r.App != id.App {
		return caller{}, false
	}
	c := caller{Identity: id, agent: true, session: sid, linked: id.App}
	if o, ok := s.actsAs(sid); ok {
		c.Identity = o
	}
	c.Identity.Session = sid
	return c, true
}

// callerPlace: r, an agent's ir in a turn another Iridium (B) called, is about B's computers
// (toCaller sends it there, where the person its turn is for has their computers, B's answer
// as a local agent of that turn gets it): the computers it may use (GET internal/apps), the
// terminals (GET internal/terms, ir sh), ir sh at a computer (POST internal/terms/run), one of
// its terminals there (internal/terms/{id}, none here), a folder there listed (GET
// internal/files), a file there linked (POST internal/links). Not the agent's own computer
// (host, no prefix: here), nor another Iridium linked here (its shared folders are read from
// here). ir cp between B's computers and here is here's, through callerFolder.
func (s *Server) callerPlace(r *http.Request) bool {
	switch {
	case r.Method == http.MethodGet && (r.URL.Path == "/v1/internal/apps" || r.URL.Path == "/v1/internal/terms"):
		return true
	case r.Method == http.MethodGet && r.URL.Path == "/v1/internal/files":
		name, _, ok := place.Split(r.URL.Query().Get("path"))
		return ok && s.elsewhere(name)
	case r.URL.Path == "/v1/internal/terms/run" && r.Method == http.MethodPost:
		var req api.TermRun
		return peekJSON(r, &req) && s.elsewhere(req.Computer)
	case r.URL.Path == "/v1/internal/links" && r.Method == http.MethodPost:
		var req api.AttachPath
		if !peekJSON(r, &req) || req.Ref != "" {
			return false
		}
		name, _, ok := place.Split(req.Path)
		return ok && s.elsewhere(name)
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/v1/internal/terms/")
	if !ok {
		return false
	}
	id, _, _ := strings.Cut(rest, "/")
	return id != "" && id != "run" && s.terms.Get(id) == nil
}

// elsewhere: computer name ref, as an agent's ir in a turn B called writes it, is B's: not this
// one's own (host, "", its name), nor another Iridium linked here.
func (s *Server) elsewhere(ref string) bool {
	if s.isSelf(ref) {
		return false
	}
	_, err := s.nodeRef(ref)
	return err != nil
}

// computerHere: place p names a computer here (computerRef), not this one's own.
func (s *Server) computerHere(p string) bool {
	name, _, ok := place.Split(p)
	if !ok {
		return false
	}
	id, err := s.computerRef(name)
	return err == nil && id != ""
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
