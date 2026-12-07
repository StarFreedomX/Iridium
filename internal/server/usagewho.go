package server

import (
	"context"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/session"
)

// Who a usage row is counted to, as the usage page names it (api.UsageWho): the one place that
// says a usage ID's name and face. The IDs are session.payer's: an app or a login of ir_web (the
// gate's endpoints), "<app>/<login>" a login of another app (usageLogin) or one who called at
// another Iridium linked (linkPeer.From: "<B>/<who there>"), "link:<ID>" such an Iridium that is
// no app here.

// usageWho is usage ID id's name and face; false: none known (one removed, or "").
func (s *Server) usageWho(id string) (api.UsageWho, bool) {
	if id == "" {
		return api.UsageWho{}, false
	}
	// What Iridium itself wrote, counted so before 2026-11-26 (session.payer): Iridium's own.
	if id == api.SystemID || id == "Iridium" {
		return api.UsageWho{Name: gate.HostName, App: api.SystemID}, true
	}
	if id == gate.HostID { // this machine's own way in as no one: Iridium's own
		return api.UsageWho{Name: gate.HostName, App: api.SystemID}, true
	}
	if info, ok := s.gate().Endpoint(id); ok && !info.Host() {
		return api.UsageWho{Name: info.Name, App: info.Identity().App, Avatar: info.Avatar, Type: info.Type}, true
	}
	// A login of an app other than ir_web (usageLogin): its name as that app has it; one at
	// another Iridium linked (linkPeer.From), as that Iridium named it. The face of either is
	// the login's (keepCallerFace takes the caller's there).
	if app, login, ok := strings.Cut(id, "/"); ok {
		if l, found, _ := s.st.Login(app, login); found {
			return api.UsageWho{Name: cmpOr(l.Name, login), App: app, Avatar: s.loginAvatarURL(app, login)}, true
		}
		// One of another Iridium's people or agents (linkUser; before, usageNameKey alone): its
		// name there, and that Iridium's.
		n := s.st.Kept(usageNameKey(id))
		if u, ok := s.linkUserOf(id); ok {
			n = u.Name
		}
		if n != "" {
			if node := s.linkName(app); node != "" {
				n += " · " + node
			}
			return api.UsageWho{Name: n, App: app, Avatar: s.loginAvatarURL(app, login)}, true
		}
		return api.UsageWho{}, false
	}
	// Another Iridium linked that is no app here (linkPeer.whose): the link's name.
	if lid, ok := strings.CutPrefix(id, "link:"); ok && s.links != nil {
		for _, l := range s.links.List() {
			if l.ID == lid {
				return api.UsageWho{Name: l.Name, App: id, Type: linkAppType}, true
			}
		}
	}
	return api.UsageWho{}, false
}

// farCaller is call c of session id, which another Iridium runs (sessions.Remote.Caller), with
// whose it is: who as this one counts the turn (Owner) where c says none (a call no one's input
// began: a script's, a subscription's, Iridium's own word to an agent), and that one's name and
// face, for that Iridium to count its use to them and show them (docs/link.md "用量").
func (s *Server) farCaller(id string, c session.Call) session.Call {
	if c.Who == "" {
		who, _ := s.Owner(id)
		if who == "" {
			return c
		}
		c.Who, c.Name = who, who
		if w, ok := s.usageWho(who); ok {
			c.Name = cmpOr(w.Name, who)
		}
	}
	if c.Face == "" {
		if w, ok := s.usageWho(c.Who); ok {
			c.Face = w.Avatar
		}
	}
	return c
}

// usageNameKey kept the name of a caller at another Iridium linked (id: "<whose>/<who>") before
// its row (linkUser): read still where there is none.
func usageNameKey(id string) string { return "usagename:" + id }

// keepUsageName keeps name as that of id ("<whose>/<who>"), one who called at another Iridium
// linked (linkPeer.From, linkUser.For), in its row (linkUser), if it is new: a row not joined
// where there is none.
func (s *Server) keepUsageName(id, name string) {
	if name == "" || s.st == nil {
		return
	}
	u, _ := s.linkUserOf(id)
	if u.Name == name {
		return
	}
	_, who, _ := strings.Cut(id, "/")
	u.ID, u.Member, u.Name = who, id, name
	s.keepLinkUser(u)
}

// linkName is the name of the Iridium linked here that whose is (linkPeer.whose: its app here,
// or "link:<ID>"), "" none.
func (s *Server) linkName(whose string) string {
	if lid, ok := strings.CutPrefix(whose, "link:"); ok && s.links != nil {
		if l, ok := s.links.Get(lid); ok {
			return l.Name
		}
		return ""
	}
	if info, ok := s.gate().Endpoint(whose); ok && isNode(info) {
		return info.Name
	}
	return ""
}

// usageFaceKey keeps where at another Iridium the face of caller id ("<whose>/<who>") was last
// taken from: its address there with its version.
func usageFaceKey(id string) string { return "usageface:" + id }

// keepCallerFace takes the face of who, one who called at the Iridium of link (whose: that one
// here, linkPeer.whose), from ref there (session.Call's Face; "" none), as the face of the login
// "<whose>/<who>" here (loginAvatarKey): once for each version, in the background.
func (s *Server) keepCallerFace(link, whose, who, ref string) {
	if s.st == nil {
		return
	}
	id := api.Sender(whose, who)
	if s.st.Kept(usageFaceKey(id)) == ref {
		return
	}
	if _, busy := s.faceTakes.LoadOrStore(id, true); busy {
		return
	}
	go func() {
		defer s.faceTakes.Delete(id)
		var img []byte
		if ref != "" {
			if s.links == nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			var err error
			if img, err = s.links.Image(ctx, link, ref); err != nil {
				s.logf("server: usage: the face of %s at link %s: %v", id, link, err)
				return // asked again with the next call
			}
		}
		key := loginAvatarKey(whose, who)
		var err error
		if len(img) == 0 {
			err = s.st.DeleteAvatar(key)
		} else {
			face, v, merr := gate.MakeAvatar(img)
			if merr != nil {
				s.logf("server: usage: the face of %s at link %s: %v", id, link, merr)
			} else {
				err = s.st.PutAvatar(key, face, v)
			}
		}
		if err == nil {
			err = s.st.Keep(usageFaceKey(id), ref)
		}
		if err != nil {
			s.logf("server: usage: keeping the face of %s: %v", id, err)
		}
	}()
}
