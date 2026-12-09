package server

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
)

// An agent working across a Link (kumo, 2026-12-09, #4334) uses every host in the Link, whoever's
// turn it is, and the computers of the turn's person at that person's Iridium, as it decides.
// Here (A), in a turn another Iridium (B) called: A's host, and B's places as <computer>@<B> (its
// host @<B>), sent on to B (placeCaller); A's computers stay their owners'.

// linkOfWhose is the link of whose a session is run for (linkPeer.whose: its app here, or
// link:<ID>).
func (s *Server) linkOfWhose(whose string) (serverlink.Link, bool) {
	if s.links == nil {
		return serverlink.Link{}, false
	}
	if l, ok := s.links.ByApp(whose); ok {
		return l, true
	}
	if id, ok := strings.CutPrefix(whose, "link:"); ok {
		return s.links.Get(id)
	}
	return serverlink.Link{}, false
}

// callerNode is the app here of the Iridium link ir is to, and its name here; one it is no app
// of (it shares nothing back) by the link's name.
func (s *Server) callerNode(ir string) (app, name string) {
	if s.links != nil {
		if l, ok := s.links.Get(ir); ok {
			if l.App != "" {
				return l.App, s.nodeName(l.App)
			}
			return "", cmp.Or(l.Name, ir)
		}
	}
	return "", ir
}

// callerApp is the app here of the Iridium link ir is to ("" none).
func (s *Server) callerApp(ir string) string {
	app, _ := s.callerNode(ir)
	return app
}

// isCallerNode: name names the Iridium of link ir, for c in a turn it called: by its name here,
// or by its own name there (what it writes its places with: callerOwnName).
func (s *Server) isCallerNode(ctx context.Context, c caller, ir, name string) bool {
	if _, there := s.callerNode(ir); gate.NameKey(name) == gate.NameKey(there) {
		return true
	}
	own, err := s.callerOwnName(ctx, c, ir)
	return err == nil && own != "" && gate.NameKey(name) == gate.NameKey(own)
}

// callerApps is GET internal/apps at the Iridium link ir is to, as it answers the person c's turn
// is for.
func (s *Server) callerApps(ctx context.Context, c caller, ir string) (api.Apps, error) {
	var apps api.Apps
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	b, err := s.callerDo(ctx, c.session, ir, http.MethodGet, "/v1/internal/apps", nil)
	if err == nil {
		err = json.Unmarshal(b, &apps)
	}
	return apps, err
}

// callerOwnName is the own name of the Iridium link ir is to: a place there is written
// <computer>@<it> there.
func (s *Server) callerOwnName(ctx context.Context, c caller, ir string) (string, error) {
	apps, err := s.callerApps(ctx, c, ir)
	if err == nil && apps.OwnName == "" {
		err = fmt.Errorf("%w: the Iridium this turn was called from tells no name of its own (older)", errOffline)
	}
	return apps.OwnName, err
}

// callerPlace is place (<computer>@<node>, node the name here of the Iridium link ir is to) as
// written there: <computer>@<its own name>.
func (s *Server) callerPlace(ctx context.Context, c caller, ir, ref string) (string, error) {
	own, err := s.callerOwnName(ctx, c, ir)
	if err != nil {
		return "", err
	}
	comp, _, _ := place.Ref(ref)
	return place.At(comp, own), nil
}

// farComputer is a place at the Iridium that called a turn its person may use, as it lists them
// to that person: a computer, or its host (Name "").
type farComputer struct {
	Name, OS string
	Offline  bool
}

// callerComputers are the places at the Iridium link ir is to that the person c's turn is for may
// use, as it lists them (GET internal/apps): its host, then their computers (theirs: one is used
// by its users alone, kumo #4726), and its own name, which a place there is written with: the
// one name its channels' prompts give it (ir=, a folder's place). As a turn is called, that
// Iridium may not know yet whose it is.
func (s *Server) callerComputers(ctx context.Context, c caller, ir string) (node string, _ []farComputer, _ error) {
	who, _ := s.actsAs(c.session)
	apps, err := s.callerApps(ctx, c, ir)
	if err == nil && apps.OwnName == "" {
		err = fmt.Errorf("%w: the Iridium this turn was called from tells no name of its own (older)", errOffline)
	}
	if err != nil {
		return "", nil, err
	}
	out := []farComputer{{}}
	for _, a := range apps.Apps {
		switch {
		case a.Host:
			if a.Computer != nil {
				out[0].OS = a.Computer.OS
			}
		case a.Web || a.Computer == nil:
		case a.Owner != nil && a.Owner.ID == who.Login:
			out = append(out, farComputer{Name: cmp.Or(a.Name, a.ID), OS: a.Computer.OS, Offline: !a.Online})
		}
	}
	return apps.OwnName, out, nil
}

// callerDo is route at the Iridium link ir is to, as session's agent asks it: its answer's body,
// or its refusal (callerRefusal).
func (s *Server) callerDo(ctx context.Context, session, ir, method, route string, body []byte) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		rd = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://ir"+route, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := &bufWriter{h: http.Header{}}
	if s.ir == nil || !s.ir.Serve(w, req, ir, session) {
		return nil, fmt.Errorf("%w: the Iridium this turn was called from", errOffline)
	}
	if w.code == 0 {
		w.code = http.StatusOK
	}
	if w.code >= 300 {
		return nil, callerRefusal(w.code, w.b.Bytes())
	}
	return w.b.Bytes(), nil
}

// farPlaces says what c may use in its turn Iridium ir called: there, its person's; here, as
// localPlaces says (the host), each as a place is written there.
func (s *Server) farPlaces(c caller, ir string) string {
	names := s.localPlaces(c)
	if node, l, err := s.callerComputers(context.Background(), c, ir); err == nil {
		for _, x := range l {
			names = append(names, farLabel(place.At(x.Name, node), x.OS, x.Offline))
		}
	}
	if len(names) == 0 {
		return "None is yours to use"
	}
	return "Yours to use: " + strings.Join(names, ", ")
}

// farLabel is a place's name as listed with its system and state.
func farLabel(name, os string, offline bool) string {
	switch {
	case offline:
		return name + " (not connected)"
	case os == "windows":
		return name + " (Windows: ir cmd, ir ps)"
	}
	return name
}

// farComputersFor is relayFacts.Computers in a turn Iridium ir called, for person o there: what
// they may use there, as written there.
func (s *Server) farComputersFor(id, ir string, o gate.Identity) (string, []assemble.Computer, bool) {
	c := caller{Identity: o, agent: true, session: id}
	var out []assemble.Computer
	if node, l, err := s.callerComputers(context.Background(), c, ir); err == nil {
		for _, x := range l {
			out = append(out, assemble.Computer{Name: place.At(x.Name, node), OS: x.OS, Offline: x.Offline})
		}
	}
	return cmp.Or(o.Name, o.Login), out, true
}

// farRoute serves r, an agent's ir in a turn another Iridium (B) called, where it is about the
// computers and terminals: their lists, B's (and the terminals it opened here); ir sh at a place
// there, sent on, as B writes it; a terminal there, sent on. Answered: true. Else r served here.
func (s *Server) farRoute(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	c := callerOf(r)
	ir := s.calledAt(c)
	if ir == "" {
		return r, false
	}
	p := r.URL.Path
	switch {
	case r.Method == http.MethodGet && p == "/v1/internal/apps":
		s.farApps(w, r, c, ir)
		return r, true
	case r.Method == http.MethodGet && p == "/v1/internal/terms":
		s.farTerms(w, r, c, ir)
		return r, true
	case r.Method == http.MethodPost && p == "/v1/internal/terms/run":
		var req api.TermRun
		if !peekJSON(r, &req) {
			return r, false
		}
		at, err := s.placeRef(c, req.Computer)
		if err != nil || at.Kind != placeCaller {
			return r, false // here, or refused here
		}
		there, err := s.callerPlace(r.Context(), c, ir, at.ID)
		if err != nil {
			s.error(w, err)
			return r, true
		}
		req.Computer = there
		setJSON(r, req)
		return r, s.farRun(w, r, c, ir)
	case strings.HasPrefix(p, "/v1/internal/terms/"):
		id, _, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), "/v1/internal/terms/"), "/")
		id, _ = url.PathUnescape(id)
		if _, _, node := s.remoteID(id); node || s.terms != nil && s.terms.Get(id) != nil {
			return r, false // here, or at an Iridium linked here (nodeTerm)
		}
		return r, s.toCaller(w, r)
	}
	return r, false
}

// setJSON makes v r's body.
func setJSON(r *http.Request, v any) {
	b, _ := json.Marshal(v)
	r.Body = io.NopCloser(strings.NewReader(string(b)))
	r.ContentLength = int64(len(b))
	r.Header.Set("Content-Length", strconv.Itoa(len(b)))
}

// farApps is GET internal/apps in c's turn Iridium ir called: B's answer to its person, its host
// and computers named as written from here (@<B>, <computer>@<B>).
func (s *Server) farApps(w http.ResponseWriter, r *http.Request, c caller, ir string) {
	b, err := s.callerDo(r.Context(), c.session, ir, http.MethodGet, "/v1/internal/apps", nil)
	if callerRefused(w, err) {
		return
	}
	var out api.Apps
	if err != nil || json.Unmarshal(b, &out) != nil {
		out = api.Apps{Apps: []api.App{}, Logins: []api.Login{}, Invites: []api.PendingInvite{}}
	}
	_, node := s.callerNode(ir)
	for i, a := range out.Apps {
		switch {
		case a.Host:
			out.Apps[i].Name = place.At("", node)
		case a.Computer != nil || a.Type == api.TypeComputer:
			out.Apps[i].Name = place.At(a.Name, node)
		}
	}
	reply(w, http.StatusOK, out)
}

// farTerms is GET internal/terms in c's turn Iridium ir called: B's terminals as it lists them to
// the agent, then those it opened here.
func (s *Server) farTerms(w http.ResponseWriter, r *http.Request, c caller, ir string) {
	b, err := s.callerDo(r.Context(), c.session, ir, http.MethodGet, r.URL.RequestURI(), nil)
	if callerRefused(w, err) {
		return
	}
	out := []api.Term{}
	if err == nil {
		_ = json.Unmarshal(b, &out)
	}
	for _, t := range s.terms.List() {
		if t.Session == c.session {
			out = append(out, termInfo(t))
		}
	}
	reply(w, http.StatusOK, out)
}

// farRun sends ir sh at a place there on (toCaller); its "no such computer" says what c may use,
// as written from here (farPlaces).
func (s *Server) farRun(w http.ResponseWriter, r *http.Request, c caller, ir string) bool {
	b := &bufWriter{h: http.Header{}}
	r.Header.Del("Accept-Encoding") // its answer read here
	if !s.toCaller(b, r) {
		return false
	}
	var e api.Error
	if b.code == http.StatusUnprocessableEntity && json.Unmarshal(b.b.Bytes(), &e) == nil && e.Code == "no_such_computer" {
		msg, _, _ := strings.Cut(e.Message, ". ")
		refuse(w, b.code, e.Code, msg+". "+s.farPlaces(c, ir))
		return true
	}
	b.to(w)
	return true
}

// nodeOf is the name here of the Iridium link ir is to.
func (s *Server) nodeOf(ir string) string {
	_, name := s.callerNode(ir)
	return name
}
