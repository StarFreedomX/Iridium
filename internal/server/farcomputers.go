package server

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
)

// The computers of an agent this Iridium (A) runs for another (B), in a turn B called (kumo,
// 2026-12-09: an agent across a Link uses the machines in that Link): those the turn's person may
// use at B, as B says (placeCaller, sent on to B), and those its owner may use here, used as its
// owner (asOwner). A name of both is B's; <A's name>:<computer> names one here, <B's
// name>:<computer> one there. Resolved in placeRef alone (farRef).

// ownerAt is the person session id belongs to here: its opener, a person; for one run for
// another Iridium, the person who made that link (Link.By). False: none, and no computer here is
// for its agent (kumo, 2026-12-09: a server has no owner; the host is no person).
func (s *Server) ownerAt(id string) (gate.Identity, bool) {
	if o, ok := s.openerOf(id); ok && o.Web() {
		return o, true
	}
	if whose := s.drivenFor(id); whose != "" {
		if l, ok := s.linkOfWhose(whose); ok && l.By != "" {
			if info, ok := s.gate().Endpoint(l.By); ok && info.Kind == gate.KindPanel {
				return gate.Identity{App: gate.WebApp, Login: info.ID, Name: info.Name}, true
			}
		}
	}
	return gate.Identity{}, false
}

// errNoOwner says why no computer here is for c's agent: no person here owns it (ownerAt).
func (s *Server) errNoOwner() error {
	return &access.Denied{Reason: fmt.Sprintf("no person at %s owns this agent: no computer at %s is for it", s.ownName(), s.ownName())}
}

// hasOwner: c's session has an owner here (ownerAt).
func (s *Server) hasOwner(c caller) bool {
	_, ok := s.ownerAt(c.session)
	return ok
}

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

// asOwner is c, an agent's ir in a turn another Iridium called, as its owner here (ownerAt): how
// it uses this Iridium's computers, their cards its owner's; with none, as no one. Any other c
// as it is.
func (s *Server) asOwner(c caller) caller {
	if s.calledAt(c) == "" {
		return c
	}
	o, ok := s.ownerAt(c.session)
	if !ok {
		o = noOne() // no one's: no computer, no card
	}
	o.Session = c.session
	c.Identity = o
	return c
}

// callerNode is the app here of the Iridium link ir is to, and its name here.
// One it is no app of (it shares nothing back) by the link's name.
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

// isCallerNode: name names the Iridium of link ir, by its name here or its own (as its channels'
// words name it to c's agent: callerSelfName).
func (s *Server) isCallerNode(c caller, ir, name string) bool {
	app, there := s.callerNode(ir)
	if gate.NameKey(name) == gate.NameKey(there) {
		return true
	}
	if app != "" {
		if node, err := s.nodeRef(name); err == nil && node == app {
			return true
		}
	}
	own := s.callerSelfName(c, ir)
	return own != "" && gate.NameKey(name) == gate.NameKey(own)
}

// callerSelfName is the name the Iridium of link ir goes by itself (GET internal/nodes there, as
// c's agent asks it), kept a moment; "" not known.
func (s *Server) callerSelfName(c caller, ir string) string {
	key := ir + "\x00name"
	s.farSets.mu.Lock()
	if f, ok := s.farSets.m[key]; ok && time.Since(f.at) < farSetFor {
		s.farSets.mu.Unlock()
		return f.name
	}
	s.farSets.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var ns []api.Node
	b, err := s.callerDo(ctx, c.session, ir, http.MethodGet, "/v1/internal/nodes", nil)
	if err != nil || json.Unmarshal(b, &ns) != nil || len(ns) == 0 || ns[0].Kind != nodeSelf {
		return ""
	}
	s.farSets.mu.Lock()
	if s.farSets.m == nil {
		s.farSets.m = map[string]farSet{}
	}
	s.farSets.m[key] = farSet{at: time.Now(), name: ns[0].Name}
	s.farSets.mu.Unlock()
	return ns[0].Name
}

// farComputer is a computer at the Iridium that called a turn, as it lists it to its person.
type farComputer struct {
	ID, Name, OS string
	Offline      bool
	Usable       bool // the person may use it: theirs, or nobody's
	Host         bool // that Iridium's own: <its name>:host from here
}

// farSet is the computers there, as listed to whom.
type farSet struct {
	at   time.Time
	list []farComputer
	name string // callerSelfName's
}

func (f farSet) find(ref string) (farComputer, bool) {
	ref = strings.TrimSpace(ref)
	i := slices.IndexFunc(f.list, func(x farComputer) bool {
		return !x.Host && (x.ID == ref || gate.NameKey(x.Name) == gate.NameKey(ref))
	})
	if i < 0 {
		return farComputer{}, false
	}
	return f.list[i], true
}

// farSets keeps each turn's list a moment: a request resolves names more than once.
type farSets struct {
	mu sync.Mutex
	m  map[string]farSet
}

const farSetFor = 3 * time.Second

// callerComputers are the computers at the Iridium link ir is to, as it lists them (GET
// internal/apps) to the person session c's turn is for: those it shows (no host), each usable or
// not.
func (s *Server) callerComputers(ctx context.Context, c caller, ir string) ([]farComputer, error) {
	who, _ := s.actsAs(c.session)
	key := ir + "\x00" + c.session + "\x00" + who.App + "/" + who.Login
	s.farSets.mu.Lock()
	if f, ok := s.farSets.m[key]; ok && time.Since(f.at) < farSetFor {
		s.farSets.mu.Unlock()
		return f.list, nil
	}
	s.farSets.mu.Unlock()
	out, err := s.fetchCallerComputers(ctx, c, ir)
	if err != nil {
		return nil, err
	}
	s.farSets.mu.Lock()
	if s.farSets.m == nil {
		s.farSets.m = map[string]farSet{}
	}
	for k, f := range s.farSets.m {
		if time.Since(f.at) >= farSetFor {
			delete(s.farSets.m, k)
		}
	}
	s.farSets.m[key] = farSet{at: time.Now(), list: out}
	s.farSets.mu.Unlock()
	return out, nil
}

// fetchCallerComputers is callerComputers asked now, kept nowhere: as a turn is called, that
// Iridium may not yet know whose it is.
func (s *Server) fetchCallerComputers(ctx context.Context, c caller, ir string) ([]farComputer, error) {
	who, _ := s.actsAs(c.session)
	apps, err := s.callerApps(ctx, c.session, ir)
	if err != nil {
		return nil, err
	}
	var out []farComputer
	for _, a := range apps.Apps {
		// Its own computer to one who manages there (the whole list), as host there.
		if a.Host && apps.Full {
			x := farComputer{ID: a.ID, Name: place.Host, Usable: true, Host: true}
			if a.Computer != nil {
				x.OS = a.Computer.OS
			}
			out = append(out, x)
		}
		if a.Host || a.Web || a.Computer == nil && a.Type != api.TypeComputer {
			continue
		}
		x := farComputer{ID: a.ID, Name: cmp.Or(a.Name, a.ID), Offline: !a.Online}
		if a.Computer != nil {
			x.OS = a.Computer.OS
			x.Usable = a.Owner == nil || a.Owner.ID == who.Login
		}
		out = append(out, x)
	}
	return out, nil
}

// callerApps is GET internal/apps at the Iridium link ir is to, as session's agent asks it.
func (s *Server) callerApps(ctx context.Context, session, ir string) (api.Apps, error) {
	var apps api.Apps
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	b, err := s.callerDo(ctx, session, ir, http.MethodGet, "/v1/internal/apps", nil)
	if err == nil {
		err = json.Unmarshal(b, &apps)
	}
	return apps, err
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

// farRef is placeRef of ref (no node's name: placeRef has looked) in c's turn, one Iridium ir
// called: a computer there (placeCaller, by its name there) or here. <node>:<computer> says
// which; else the turn's person's there it may use, then its owner's here, then one there or here
// it may not (each refuses as it does).
func (s *Server) farRef(c caller, ir, ref string) (string, placeKind, error) {
	ref = strings.TrimSpace(ref)
	if side, name, ok := strings.Cut(ref, ":"); ok {
		name = strings.TrimSpace(name)
		switch {
		case s.isSelf(side):
			id, err := s.computerRef(name)
			if err == nil && id == "" {
				return "", placeHere, nil
			}
			if err == nil && !s.hasOwner(c) {
				err = s.errNoOwner()
			}
			return id, placeComputer, err
		case s.isCallerNode(c, ir, side):
			return name, placeCaller, nil
		}
		return "", placeComputer, fmt.Errorf("%w: %s. %s", errNoComputer, ref, s.farPlaces(c, ir))
	}
	there, err := s.callerComputers(context.Background(), c, ir)
	id, aerr := s.computerRef(ref)
	here := aerr == nil && id != ""
	uses := here && s.hasOwner(c) && s.usesComputer(s.asOwner(c), id) == nil
	if err != nil {
		if uses {
			return id, placeComputer, nil
		}
		return ref, placeCaller, nil // there, to say
	}
	f, at := farSet{list: there}.find(ref)
	switch {
	case at && f.Usable:
		return f.Name, placeCaller, nil
	case uses:
		return id, placeComputer, nil
	case at:
		return f.Name, placeCaller, nil
	case here && !s.hasOwner(c):
		return id, placeComputer, s.errNoOwner()
	case here:
		return id, placeComputer, nil
	}
	return ref, placeCaller, nil // none: there, to say (farRun names both)
}

// splitPlace is place.Split of p for c; in a turn another Iridium called, <node>:<computer>:<path>
// too, its place <node>:<computer> (farRef).
func (s *Server) splitPlace(c caller, p string) (name, path string, ok bool) {
	name, path, ok = place.Split(p)
	if !ok {
		return name, path, ok
	}
	if ir := s.calledAt(c); ir != "" {
		if n, rest, ok2 := place.Split(path); ok2 && s.sideHas(c, ir, name, n) {
			return name + ":" + n, rest, true
		}
	}
	return name, path, ok
}

// sideHas: side names this Iridium or the one link ir is to, and name a computer there.
func (s *Server) sideHas(c caller, ir, side, name string) bool {
	switch {
	case s.isSelf(side):
		id, err := s.computerRef(name)
		return err == nil && id != ""
	case s.isCallerNode(c, ir, side):
		if place.IsHost(name) {
			return true
		}
		there, err := s.callerComputers(context.Background(), c, ir)
		_, ok := farSet{list: there}.find(name)
		return err == nil && ok
	}
	return false
}

// farPlaces says the computers c may use in its turn Iridium ir called: the turn's person's there,
// its owner's here, each by its place.
func (s *Server) farPlaces(c caller, ir string) string {
	_, node := s.callerNode(ir)
	var there []string
	if l, err := s.callerComputers(context.Background(), c, ir); err == nil {
		for _, x := range l {
			switch {
			case x.Host:
				there = append(there, farLabel(node+":"+x.Name, x.OS, false))
			case x.Usable:
				there = append(there, farLabel(x.Name, x.OS, x.Offline))
			}
		}
	}
	slices.Sort(there)
	self := s.ownName()
	if !s.hasOwner(c) {
		if len(there) == 0 {
			return fmt.Sprintf("None is yours to use (no person at %s owns this agent)", self)
		}
		return fmt.Sprintf("Yours to use: at %s (this turn's person's): %s; at %s none: no person there owns this agent", node, strings.Join(there, ", "), self)
	}
	here := s.localPlaces(s.asOwner(c))
	if len(there) == 0 && len(here) == 0 {
		return "None is yours to use"
	}
	none := func(l []string) string {
		if len(l) == 0 {
			return "none"
		}
		return strings.Join(l, ", ")
	}
	return fmt.Sprintf("Yours to use: at %s (this turn's person's): %s; at %s (your owner's): %s. A name at both is %s's; %s:<name> names the one at %s", node, none(there), self, none(here), node, self, self)
}

// farLabel is a computer's name as listed with its system and state.
func farLabel(name, os string, offline bool) string {
	switch {
	case offline:
		return name + " (not connected)"
	case os == "windows":
		return name + " (Windows: ir cmd, ir ps)"
	}
	return name
}

// farComputersFor is relayFacts.Computers in a turn Iridium ir called, for person o there: theirs
// there and the owner's here, each named by its place.
func (s *Server) farComputersFor(id, ir string, o gate.Identity) (string, []assemble.Computer, bool) {
	c := caller{Identity: o, agent: true, session: id}
	_, node := s.callerNode(ir)
	owner, owned := s.ownerAt(id)
	owner.Session = id
	own := caller{Identity: owner, agent: true, session: id}
	var out []assemble.Computer
	if l, err := s.fetchCallerComputers(context.Background(), c, ir); err == nil {
		for _, x := range l {
			if x.Usable {
				out = append(out, assemble.Computer{Name: node + ":" + x.Name, OS: x.OS, Offline: x.Offline})
			}
		}
	}
	self := s.ownName()
	for cid, m := range s.computers() {
		info, ok := s.gate().Endpoint(cid)
		if !owned || !ok || !s.isComputer(info) || s.usesComputer(own, cid) != nil {
			continue
		}
		out = append(out, assemble.Computer{Name: self + ":" + cmp.Or(info.Name, cid), OS: m.OS, Offline: !m.Online})
	}
	slices.SortFunc(out, func(a, b assemble.Computer) int { return cmp.Compare(a.Name, b.Name) })
	return cmp.Or(o.Name, o.Login), out, true
}

// farRoute serves r, an agent's ir in a turn another Iridium (B) called, where it is about the
// computers and terminals (agentir.go's callerPlace before): their lists, both B's and this one's
// (each marked by its place); ir sh at a computer there sent on, its name as B has it; a terminal
// there sent on. Answered: true. Else r as served here: one about a computer here, files, a
// terminal here, as its owner (asOwner).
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
		ref, cwd := s.farRunPlace(c, ir, req.Computer, req.Cwd)
		id, kind, err := s.placeRef(c, ref)
		if err != nil {
			return s.withOwner(r, c), false // refused here, naming both
		}
		if kind == placeCaller {
			req.Computer, req.Cwd = id, cwd
			setJSON(r, req)
			return r, s.farRun(w, r, c, ir)
		}
		req.Computer, req.Cwd = place.Host, cwd
		if kind == placeComputer {
			req.Computer = place.Host + ":" + id
		}
		setJSON(r, req)
		return s.withOwner(r, c), false
	case strings.HasPrefix(p, "/v1/internal/terms/"):
		id, _, _ := strings.Cut(strings.TrimPrefix(p, "/v1/internal/terms/"), "/")
		if s.terms != nil && s.terms.Get(id) != nil {
			return s.withOwner(r, c), false
		}
		return r, s.toCaller(w, r)
	case strings.HasPrefix(p, "/v1/internal/files") || p == "/v1/internal/links":
		return s.withOwner(r, c), false
	}
	return r, false
}

// farRunPlace is ir sh's computer and folder as written (runPlace cut <node>:<computer>[:<dir>]
// at its first colon) put back: <node>:<computer> and the folder there.
func (s *Server) farRunPlace(c caller, ir, computer, cwd string) (string, string) {
	if computer == "" || cwd == "" || !(s.isSelf(computer) || s.isCallerNode(c, ir, computer)) {
		return computer, cwd
	}
	if n, rest, ok := place.Split(cwd); ok && s.sideHas(c, ir, computer, n) {
		return computer + ":" + n, rest
	}
	if !strings.ContainsAny(cwd, `/\:~`) && s.sideHas(c, ir, computer, cwd) {
		return computer + ":" + cwd, ""
	}
	return computer, cwd
}

// withOwner is r with its caller c as its owner here (asOwner).
func (s *Server) withOwner(r *http.Request, c caller) *http.Request {
	o := s.asOwner(c)
	return r.WithContext(context.WithValue(gate.NewContext(r.Context(), o.Identity), callerKey{}, o))
}

// setJSON makes v r's body.
func setJSON(r *http.Request, v any) {
	b, _ := json.Marshal(v)
	r.Body = io.NopCloser(strings.NewReader(string(b)))
	r.ContentLength = int64(len(b))
	r.Header.Set("Content-Length", strconv.Itoa(len(b)))
}

// farApps is GET internal/apps in c's turn Iridium ir called: B's answer to its person, its
// computers named <B>:<name>, and the computers here its owner may use, <this one>:<name>.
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
			out.Apps[i].Name = node + ":" + place.Host
		case a.Computer != nil || a.Type == api.TypeComputer:
			out.Apps[i].Name = node + ":" + a.Name
		}
	}
	all, err := s.allApps()
	if err != nil {
		s.error(w, err)
		return
	}
	own, owned := s.asOwner(c), s.hasOwner(c)
	self := s.ownName()
	for _, a := range all.Apps {
		if !owned || a.Host || a.Web || a.Computer == nil || s.usesComputer(own, a.ID) != nil {
			continue
		}
		a.Name = self + ":" + a.Name
		out.Apps = append(out.Apps, publicApps(api.Apps{Apps: []api.App{a}}).Apps...)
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

// farRun sends ir sh at a computer there on (toCaller); its "no such computer" says what c may
// use here too (farPlaces).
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
	for k, v := range b.h {
		w.Header()[k] = v
	}
	w.WriteHeader(cmp.Or(b.code, http.StatusOK))
	_, _ = w.Write(b.b.Bytes())
	return true
}
