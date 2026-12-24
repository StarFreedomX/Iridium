package server

import (
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// HeaderLogin is the header naming the login a node speaks as (Satori's): this one's web layer,
// one of its people; a linked Iridium, one of its people, Bots or agents. A Bot's TOKEN alone
// says which it is; the header, given, names no other.
const HeaderLogin = "Satori-User-ID"

const loginMaxLen = 64

// withLogin puts the login a node speaks as into the caller. A computer's own TOKEN is its
// executor's: it connects (/v1/internal/exec) and nothing more (kumo, 2026-12-04: it speaks for
// nobody; clichat.go).
func (s *Server) withLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		login := r.Header.Get(HeaderLogin)
		id, ok := gate.FromContext(r.Context())
		if !ok || id.App == "" || !s.isNodeApp(id.App) {
			r.Header.Del(serverlink.HopsHeader)
		} else {
			r.Header.Set(serverlink.HopsHeader, joinHops(appendUnique(parseHops(r.Header.Get(serverlink.HopsHeader)), id.App)))
		}
		if ok && id.Session == "" && s.computerToken(id) && r.URL.Path != execPath && r.URL.Path != execNamePath && r.URL.Path != execUpgradePath {
			refuse(w, fault.NoPermission, "a computer's TOKEN on "+s.ownName()+" is its executor's alone ("+execPath+"): log in with ir login")
			return
		}
		if ok && id.App == s.self && id.Session == "" && !id.Local {
			// This node's app speaks only for its logins (people), which joined by invites
			// (approved as they did).
			info, there := s.gate().Seen(login)
			if login == "" || !there {
				refuse(w, fault.LoginMismatch, s.ownName()+"'s own app must speak for one of its logins")
				return
			}
			id.Login, id.Name = info.ID, info.Name
			next.ServeHTTP(w, r.WithContext(gate.NewContext(r.Context(), id)))
			return
		}
		if login == "" || !ok || id.App == "" || id.Host() || id.Session != "" {
			next.ServeHTTP(w, r)
			return
		}
		if id.Bot {
			if login != id.Login && login != id.ID() {
				refuse(w, fault.LoginMismatch, "this TOKEN is of "+id.ID()+" on "+s.ownName())
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		// Another Iridium's agent's ir, sent on from there: its session's login, not the app's
		// (withAgent, linkAgent).
		if sid := r.Header.Get(HeaderSession); sid != "" {
			if _, ok := s.linkAgent(id, sid, r.Header.Get(serverlink.CallbackHeader)); ok {
				next.ServeHTTP(w, r)
				return
			}
		}
		if !validLogin(login) {
			refuse(w, fault.BadLogin, "a login's ID: 1 to 64 characters, no / and no control characters")
			return
		}
		// Let in as an app since renamed to its node ID or removed: no login of it is made.
		if _, ok := s.gate().Endpoint(id.App); !ok {
			refuse(w, fault.NoSuchApp.At(http.StatusConflict), "no such app (renamed or removed): ask again")
			return
		}
		if s.ownAgentLogin(id.App, login) {
			s.forbid(w, r, errOwnAgent)
			return
		}
		// Another Iridium's (docs/link.md "重新设计"): kept as it first speaks, no one asked.
		now := time.Now()
		l, there, err := s.st.Login(id.App, login)
		if err == nil && !there {
			var added bool
			if added, err = s.st.AddApprovedLogin(id.App, login, login, now); added {
				s.logf("server: %s speaks as a new login %s", id.App, login)
				if s.sat != nil {
					s.sat.LoginEvent(id.App, "login-added", satori.LoginInfo{ID: login, Name: login})
				}
				s.terminalsChanged()
			}
		}
		if err != nil {
			s.error(w, r, err)
			return
		}
		if there && now.Sub(l.LastActive) > time.Minute {
			_ = s.st.TouchLogin(id.App, login, now)
		}
		id.Login = login
		next.ServeHTTP(w, r.WithContext(gate.NewContext(r.Context(), id)))
	})
}

// validLogin: id may be a login's ID.
func validLogin(id string) bool {
	if id == "" || len(id) > loginMaxLen || !utf8.ValidString(id) || strings.Contains(id, "/") {
		return false
	}
	return !strings.ContainsFunc(id, unicode.IsControl)
}

// execPath is where an executor connects; execNamePath, where a computer renames itself.
const (
	execPath        = "/v1/internal/exec"
	execNamePath    = "/v1/internal/exec/name"
	execUpgradePath = "/v1/internal/exec/upgrade"
)

// computerToken reports whether id is a computer's own TOKEN (an app that is a computer).
func (s *Server) computerToken(id gate.Identity) bool {
	if id.App == "" || id.Host() || id.App == s.self {
		return false
	}
	info, ok := s.gate().Endpoint(id.App)
	return ok && s.isComputer(info)
}
