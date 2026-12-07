package server

import (
	"cmp"
	"errors"
	"net/http"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// The owner (docs/node.md "所有者"): one login of ir_web, marked. This machine's own window, the
// local ir and the page with no public origin all speak as it (gate.Identity.Local kept: the
// host's rights). A fresh install makes it as it first starts, named after the system account;
// one upgraded takes its first login not a guest. The management page gives it to another login
// not a guest (PUT internal/owner).

// ownerKey keeps the owner's login ID (meta).
const ownerKey = "owner"

// errOwnerLogin: what would take the owner's login away, or make it a guest.
var errOwnerLogin = errors.New("the owner's login: give the owner to another login first (PUT internal/owner)")

// ownerOf caches the owner's login ID (Server.owner).
type ownerOf struct{ id atomic.Pointer[string] }

// ownerID is the owner's login ID; "" before the server has one (no gate yet).
func (s *Server) ownerID() string {
	if p := s.owner.id.Load(); p != nil {
		return *p
	}
	return ""
}

func (s *Server) setOwnerID(id string) { s.owner.id.Store(&id) }

// ownerIdentity is who this machine's own ways in speak as: the owner's login, Local. Before
// there is one (a server with no gate), the host as the gate gives it.
func (s *Server) ownerIdentity() gate.Identity {
	id := s.ownerID()
	if id == "" || s.g == nil {
		return gate.HostIdentity
	}
	name := id
	if info, ok := s.gate().Endpoint(id); ok {
		name = info.Name
	}
	return gate.Identity{App: gate.WebApp, Login: id, Name: name, Local: true}
}

// asOwner is id with the host the gate gives (gate.HostIdentity, its Session kept) made the
// owner's login: everything after the gate sees one person, never "local".
func (s *Server) asOwner(id gate.Identity) gate.Identity {
	if id.App != gate.HostID {
		return id
	}
	o := s.ownerIdentity()
	o.Session = id.Session
	return o
}

// isOwner: c is the owner's login (here, or by a passkey elsewhere).
func (s *Server) isOwner(c gate.Identity) bool {
	o := s.ownerID()
	return o != "" && c.App == gate.WebApp && c.Login == o
}

// ownerMember is the owner as a channel's member ("ir_web/<login>").
func (s *Server) ownerMember() string { return gate.WebApp + "/" + s.ownerID() }

// systemAccount is this machine's account's names, as a fresh install's owner is called: its
// full name, then the login name (the desktop app's ownName alike). A var for tests.
var systemAccount = func() []string {
	u, err := user.Current()
	if err != nil {
		return []string{os.Getenv("USER")}
	}
	name := u.Username
	if i := strings.LastIndexAny(name, `\/`); i >= 0 { // Windows: DOMAIN\user
		name = name[i+1:]
	}
	return []string{strings.TrimSpace(strings.Split(u.Name, ",")[0]), name}
}

// ensureOwner settles the owner as the server opens: the one kept, if its login is still there;
// else the first login of ir_web not a guest; else a new login, named as this machine's person
// was (the host's own name, before 0.2.115), else after the system account.
func (s *Server) ensureOwner() error {
	if s.st == nil || s.g == nil {
		return nil
	}
	if id := s.st.Kept(ownerKey); id != "" {
		if info, ok := s.gate().Endpoint(id); ok && info.Kind == gate.KindPanel {
			s.setOwnerID(id)
			return nil
		}
	}
	var first gate.EndpointInfo
	for _, e := range s.gate().Access().Endpoints {
		if e.Kind != gate.KindPanel || e.ApprovedAt.IsZero() || s.guestLogin(e.ID) {
			continue
		}
		if first.ID == "" || e.CreatedAt.Before(first.CreatedAt) {
			first = e
		}
	}
	if first.ID == "" {
		var err error
		if first, err = s.newOwnerLogin(); err != nil {
			return err
		}
		s.logf("server: the owner's login made: %s", first.Name)
	}
	if s.guestLogin(first.ID) { // a login made here is a guest till said otherwise
		if _, err := s.setGuest(first.ID, false, nil, nil, false); err != nil {
			return err
		}
	}
	if err := s.st.Keep(ownerKey, first.ID); err != nil {
		return err
	}
	s.setOwnerID(first.ID)
	return nil
}

// newOwnerLogin makes the owner's login: the host's own name if it had one, else the system
// account's, else 所有者; with -2, -3… after it where another has it.
func (s *Server) newOwnerLogin() (gate.EndpointInfo, error) {
	base := ""
	for _, n := range append([]string{s.st.Kept("host:name")}, systemAccount()...) {
		if v, err := gate.NormalizeName(n); err == nil && n != "" {
			if _, err := s.gate().CheckLoginName(v); err == nil || errors.Is(err, gate.ErrNameTaken) {
				base = v
				break
			}
		}
	}
	base = cmp.Or(base, "所有者")
	name := base
	for i := 2; ; i++ {
		info, err := s.gate().CreateWebLogin(name)
		if !errors.Is(err, gate.ErrNameTaken) || i > 50 {
			return info, err
		}
		name = base + "-" + strconv.Itoa(i)
	}
}

// giveOwner is PUT /v1/internal/owner: the owner gives the mark to another login of ir_web, one
// not a guest. Only the owner, in person.
func (s *Server) giveOwner(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if c.byAgent() || !s.isOwner(c.Identity) {
		refuse(w, http.StatusForbidden, "no_permission", "only the owner gives the owner to another")
		return
	}
	var req api.SetOwnerLogin
	if !readJSON(w, r, &req) {
		return
	}
	info, ok := s.gate().Find(req.Login)
	if !ok || info.Kind != gate.KindPanel || info.ApprovedAt.IsZero() {
		refuse(w, http.StatusUnprocessableEntity, "no_such_login", "no such login of ir_web: "+req.Login)
		return
	}
	if s.guestLogin(info.ID) {
		refuse(w, http.StatusConflict, "guest", "a guest is not made the owner")
		return
	}
	if err := s.st.Keep(ownerKey, info.ID); err != nil {
		s.fault(w, err)
		return
	}
	s.setOwnerID(info.ID)
	s.logf("server: %s gave the owner to %s", c.Name, info.Name)
	s.terminalsChanged()
	reply(w, http.StatusOK, api.SetOwnerLogin{Login: info.ID})
}

// withOwner makes the host the gate gives (this machine's window, the page with no public origin,
// a session's own TOKEN at the host) the owner's login, before anything else looks at who it is.
func (s *Server) withOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := gate.FromContext(r.Context()); ok && id.App == gate.HostID {
			r = r.WithContext(gate.NewContext(r.Context(), s.asOwner(id)))
		}
		next.ServeHTTP(w, r)
	})
}
