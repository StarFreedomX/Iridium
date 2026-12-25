package server

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/secrets"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Bots (kumo, 2026-12-24): a Bot is made as a user is, by its name, colour and decor card, a login
// of this node ("bot:<id>") whose creator is its owner; only then is a program (Koishi and the
// like) put behind it, the standard Satori way: an address and a TOKEN filled in there, or by
// pairing (pairing.go). Each TOKEN is shown once; taken away, the Bot stays. An agent asks for a
// Bot or its TOKEN as it asks for a credential: a need a host admin allows, the TOKEN then stored
// as a credential (ir run --secret), never shown to the agent.

func (s *Server) appMakeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/internal/apps", s.makeBot)
	mux.HandleFunc("POST /v1/internal/apps/{id}/token", s.renewBotToken)
	mux.HandleFunc("DELETE /v1/internal/apps/{id}/token", s.dropBotToken)
	mux.HandleFunc("PUT /v1/internal/apps/{id}/color", s.setAppColor)
}

const appColorPrefix = "app-color:"

// appColor is Bot id's colour ("" none).
func (s *Server) appColor(id string) api.Color { return api.Color(s.st.Kept(appColorPrefix + id)) }

func (s *Server) keepAppColor(id string, c api.Color) error {
	if c == "" {
		return s.st.ForgetKept(appColorPrefix + id)
	}
	return s.st.Keep(appColorPrefix+id, string(c))
}

// setAppColor is PUT /v1/internal/apps/{id}/color {color}: a Bot's colour, as its profile is
// changed (who manages, its owner).
func (s *Server) setAppColor(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	id := r.PathValue("id")
	if !s.panel(c) && !s.ownBot(c, id) {
		s.forbid(w, r, errManageApps)
		return
	}
	var req api.AppColor
	if !readJSON(w, r, &req) {
		return
	}
	if !req.Color.Normalize() {
		s.error(w, r, errColor)
		return
	}
	info, ok := s.appRef(id)
	if !ok || !isBot(info) {
		refuse(w, fault.NoSuchApp, "no such Bot")
		return
	}
	if err := s.keepAppColor(info.ID, req.Color); err != nil {
		s.error(w, r, err)
		return
	}
	s.terminalsChanged()
	reply(w, http.StatusOK, s.appOf(info))
}

// madeBy: who may make or renew at once (a host admin in person, the host), or ask for it
// (an agent's ir); anyone else is refused here.
func (s *Server) madeBy(w http.ResponseWriter, r *http.Request, c caller) (agent, ok bool) {
	switch {
	case s.panel(c):
		return false, true
	case c.agent:
		return true, true
	}
	s.forbid(w, r, errApprove)
	return false, false
}

func (s *Server) appOwnerLogin(c caller) string {
	if c.member {
		return s.loginFor(c)
	}
	if s.inPerson(c) && c.Web() && c.Login != "" {
		return c.Login
	}
	if c.Host() {
		if c.Login != "" && c.Login != gate.HostID {
			return c.Login
		}
		return s.hostMasterLogin()
	}
	return ""
}

// makeBot is POST /v1/internal/apps {name, color?, decor?, secret?}: the Bot, with no TOKEN yet; an
// agent's, a need (app_make).
func (s *Server) makeBot(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	agent, ok := s.madeBy(w, r, c)
	if !ok {
		return
	}
	var req api.NewApp
	if !readJSON(w, r, &req) {
		return
	}
	if !req.Color.Normalize() {
		s.error(w, r, errColor)
		return
	}
	// A decor card: its agentName, colour and picture, where the request says none.
	var face []byte
	if req.Decor != "" {
		d, err := s.decorBy(req.Decor)
		if err != nil {
			s.error(w, r, err)
			return
		}
		req.Name = cmp.Or(strings.TrimSpace(req.Name), d.AgentName)
		req.Color = cmp.Or(req.Color, api.Color(d.Color))
		face, _, _, _ = s.st.Avatar(store.RoleProfileKey(d.ID))
	}
	if agent {
		if _, err := s.gate().CheckBotName(req.Name); err != nil {
			s.appNameDone(w, r, err)
			return
		}
		s.askForToken(w, r, c, api.Need{Kind: api.NeedAppMake, Name: strings.TrimSpace(req.Name)}, req.Secret)
		return
	}
	info, err := s.gate().CreateBot(req.Name, s.appOwnerLogin(c))
	if err != nil {
		s.appNameDone(w, r, err)
		return
	}
	s.logf("server: %s made the Bot %s", c.Name, info.Name)
	if req.Color != "" {
		if err := s.keepAppColor(info.ID, req.Color); err != nil {
			s.logf("server: %s's colour: %v", info.Name, err)
		}
	}
	if face != nil {
		if made, err := s.gate().UpdateProfile(info.ID, gate.Profile{Avatar: face}); err == nil {
			info = made
		} else {
			s.logf("server: %s's picture from its decor card: %v", info.Name, err)
		}
	}
	s.terminalsChanged()
	app := s.appOf(info)
	if err := s.fillApp(&app, info); err != nil {
		s.error(w, r, err)
		return
	}
	reply(w, http.StatusOK, app)
}

// renewBotToken is POST /v1/internal/apps/{id}/token: a new TOKEN for Bot {id}, once, its first or
// in place of the old one, which is void and its connections closed now; an agent's, a need
// (app_token).
func (s *Server) renewBotToken(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	info, found := s.appRef(r.PathValue("id"))
	owner := found && s.ownBot(c, info.ID)
	agent := false
	if !owner {
		var ok bool
		agent, ok = s.madeBy(w, r, c)
		if !ok {
			return
		}
	}
	if !found || !isBot(info) {
		refuse(w, fault.NoSuchApp, "no such Bot")
		return
	}
	if agent {
		var req api.RenewAppToken
		if r.ContentLength != 0 && !readJSON(w, r, &req) {
			return
		}
		app := s.appOf(info)
		s.askForToken(w, r, c, api.Need{Kind: api.NeedAppToken, Name: info.Name, App: &app}, req.Secret)
		return
	}
	s.accessMu.Lock()
	info, tok, err := s.newToken(c, info.ID)
	s.accessMu.Unlock()
	if err != nil {
		s.gateDone(w, r, err)
		return
	}
	s.logf("server: %s gave %s a new TOKEN", c.Name, info.Name)
	s.terminalsChanged()
	reply(w, http.StatusOK, api.AppToken{Token: tok})
}

// dropBotToken is DELETE /v1/internal/apps/{id}/token: Bot {id}'s TOKEN void and its connections
// closed now; the Bot stays as it is.
func (s *Server) dropBotToken(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	info, found := s.appRef(r.PathValue("id"))
	if !(found && s.ownBot(c, info.ID)) && !s.panel(c) {
		s.forbid(w, r, errApprove)
		return
	}
	if !found || !isBot(info) {
		refuse(w, fault.NoSuchApp, "no such Bot")
		return
	}
	s.accessMu.Lock()
	info, err := s.gate().DropToken(info.ID)
	s.accessMu.Unlock()
	if err != nil {
		s.gateDone(w, r, err)
		return
	}
	s.logf("server: %s took %s's TOKEN away", c.Name, info.Name)
	s.terminalsChanged()
	reply(w, http.StatusOK, s.appOf(info))
}

// newToken gives Bot id a new TOKEN, as c: it confers what the Bot may do on whoever holds it. One
// with no creator becomes c's person's: a Bot has its creator's rights, and with none enters no
// channel. The caller holds accessMu.
func (s *Server) newToken(c caller, id string) (gate.EndpointInfo, string, error) {
	if owner := s.appOwnerLogin(c); owner != "" {
		if info, ok := s.appRef(id); ok && info.Owner == "" {
			if _, err := s.gate().SetOwner(id, owner); err != nil {
				return gate.EndpointInfo{}, "", err
			}
		}
	}
	return s.gate().RenewToken(id)
}

// askForToken makes need nd of agent c, its TOKEN to be stored as the credential secret (none:
// <NAME>_TOKEN): 202 and the need, as a credential asked for is.
func (s *Server) askForToken(w http.ResponseWriter, r *http.Request, c caller, nd api.Need, secret string) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		secret = tokenSecretName(nd.Name)
	}
	if !secrets.ValidName(secret) {
		refuse(w, fault.BadRequest, "a secret's name is capitals, digits and _, a letter first, at most 64")
		return
	}
	_, err := s.st.Secret(secret)
	if err != nil && !errors.Is(err, store.ErrNoSecret) {
		s.error(w, r, err)
		return
	}
	nd.Secrets, nd.Replace, nd.Asker, nd.Session = []string{secret}, err == nil, c.Name, c.session
	cf := s.asks.addNeed(nd)
	s.logf("server: %s asks a person for %s %s (its TOKEN as %s), need %s", c.Name, nd.Kind, nd.Name, secret, cf.ID)
	reply(w, http.StatusAccepted, api.Pending{Need: cf})
}

// tokenAllowed does what an allowed app_make or app_token need nd asks, as person c allowing it:
// the Bot made or not, a new TOKEN for it, the TOKEN stored as the credential, c's as a credential c
// stored is. The caller holds accessMu. st, the need's state, says the Bot, the
// credential and the address; never the TOKEN.
func (s *Server) tokenAllowed(nd api.Need, c caller, st *api.NeedState) error {
	var info gate.EndpointInfo
	var tok string
	var err error
	if nd.Kind == api.NeedAppMake {
		info, err = s.gate().CreateBot(nd.Name, s.appOwnerLogin(c))
	} else if nd.App != nil {
		info = gate.EndpointInfo{ID: nd.App.ID}
	} else {
		err = errors.New("no Bot")
	}
	if err == nil {
		info, tok, err = s.newToken(c, info.ID)
	}
	if err != nil {
		return err
	}
	s.terminalsChanged()
	name := nd.Secrets[0]
	sec, err := s.st.Secret(name)
	if errors.Is(err, store.ErrNoSecret) {
		sec, err = store.Secret{Name: name, Scope: string(api.ScopeAll), Master: s.secretMaster(c)}, nil
	}
	if err != nil {
		return err
	}
	sec.Note, sec.By = "Satori TOKEN · "+info.Name, c.ID()
	if err := s.st.PutSecret(sec, tok); err != nil {
		return err
	}
	s.reloadSecrets()
	s.logf("server: %s allowed %s %s for %s, its TOKEN stored as %s", c.Name, nd.Kind, info.Name, nd.Asker, name)
	st.Name, st.App, st.Secret, st.Endpoint = info.Name, info.ID, name, s.satoriEndpoint()
	return nil
}

// tokenSecretName is the credential a Bot's TOKEN is stored as when the agent names none:
// <NAME>_TOKEN, its name in capitals, digits and _ (APP_TOKEN when nothing of it is left).
func tokenSecretName(app string) string {
	var b strings.Builder
	under := false
	for _, r := range strings.ToUpper(app) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			under = false
		} else if !under && b.Len() > 0 {
			b.WriteByte('_')
			under = true
		}
	}
	n := strings.TrimRight(b.String(), "_")
	if n == "" || n[0] >= '0' && n[0] <= '9' {
		n = "APP_" + n
	}
	n = strings.TrimRight(n, "_")
	if len(n) > 58 {
		n = strings.TrimRight(n[:58], "_")
	}
	return n + "_TOKEN"
}

// satoriEndpoint is the address a program connects at: the public origin, else this machine's
// listening address (a loopback one for an unspecified host).
func (s *Server) satoriEndpoint() string {
	if o := s.origin(); o != "" {
		return o
	}
	host, port, err := net.SplitHostPort(s.cfg.Listen)
	if err != nil {
		return "http://" + s.cfg.Listen
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// appNameDone answers a name the gate turned down: taken 409, else as gateDone (bad_name 422).
func (s *Server) appNameDone(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, gate.ErrNameTaken) {
		refuse(w, fault.NameTaken, err.Error())
		return
	}
	s.gateDone(w, r, err)
}

type botFaceData struct{ version, url string }

// botFace is Bot id's face as Satori says it (a data: URL); "" none. Every event sent asks for
// it: the image is read as its version changes only.
func (s *Server) botFace(id string) string {
	img, v := s.gate().AvatarOf(id)
	if len(img) == 0 {
		return ""
	}
	if u, ok := s.botFaces.Load(id); ok && u.(botFaceData).version == v {
		return u.(botFaceData).url
	}
	u := "data:" + http.DetectContentType(img) + ";base64," + base64.StdEncoding.EncodeToString(img)
	s.botFaces.Store(id, botFaceData{v, u})
	return u
}

// appChanged tells of the name or face of app id changed, by its own page or a manager's: a
// computer's folder groups say its name (api.Workspace.ComputerName); a Bot's program, or a linked
// Iridium, hears of its logins (login-updated).
func (s *Server) appChanged(id string) {
	info, ok := s.gate().Endpoint(id)
	switch {
	case !ok:
	case info.Kind == gate.KindPanel:
		s.publishBinds()
		s.cardsChanged(true)
		s.edgesSoon()
	case s.isComputer(info):
		s.m.PublishGuilds()
		s.placesChanged(id)
	case s.sat != nil && (isBot(info) || isNode(info)):
		for _, l := range (satoriBackend{s}).Logins(id) {
			s.sat.LoginEvent(id, "login-updated", l)
		}
	}
}

// tellLogin tells app's connections that its login changed.
func (s *Server) tellLogin(app, login string) {
	if s.sat == nil {
		return
	}
	for _, l := range (satoriBackend{s}).Logins(app) {
		if l.ID == login {
			s.sat.LoginEvent(app, "login-updated", l)
		}
	}
}

// An omitted face keeps the old one. Agent metadata changes the roster, but
// is not part of a Satori login. Only a changed name or face warrants an event.
type loginChange struct {
	name         string
	avatar       []byte
	version      string
	removeAvatar bool
	setAgent     bool
	agent, runs  string
}

func (s *Server) changeLogin(app, login string, change loginChange) error {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	old, found, err := s.st.Login(app, login)
	if err != nil || !found {
		return err
	}
	renamed := change.name != "" && change.name != old.Name
	metadata := change.setAgent && (old.Agent != change.agent || old.Runs != change.runs)
	if renamed {
		if _, err := s.st.RenameLogin(app, login, change.name); err != nil {
			return err
		}
	}
	if metadata {
		if _, err := s.st.SetLoginAgent(app, login, change.agent, change.runs); err != nil {
			return err
		}
	}
	face := false
	if change.removeAvatar || len(change.avatar) > 0 {
		key := s.loginAvatarKey(app, login)
		img, _, ok, err := s.st.Avatar(key)
		if err != nil {
			return err
		}
		if change.removeAvatar && ok {
			err = s.st.DeleteAvatar(key)
			face = true
		} else if !change.removeAvatar && !bytes.Equal(img, change.avatar) {
			err = s.st.PutAvatar(key, change.avatar, change.version)
			face = true
		}
		if err != nil {
			return err
		}
	}
	if renamed || face || metadata {
		s.terminalsChanged()
	}
	if renamed || face {
		s.tellLogin(app, login)
	}
	return nil
}

// loginNow is the name and face (a URL) login of app has now: a person of this node or a Bot, by
// the gate; a linked Iridium's, as it told. ok false: there is none.
func (s *Server) loginNow(app, login string) (name, avatar string, ok bool) {
	if app == s.self || ident.IsBotLogin(app) {
		info, ok := s.gate().Endpoint(login)
		return info.Name, info.Avatar, ok && info.Kind != gate.KindChannel
	}
	if s.st == nil {
		return "", "", false
	}
	l, ok, err := s.st.Login(app, login)
	return l.Name, s.loginAvatarURL(app, login), err == nil && ok
}

// nameNow is loginNow's name, else name.
func (s *Server) nameNow(app, login, name string) string {
	if n, _, ok := s.loginNow(app, login); ok && n != "" {
		return n
	}
	return name
}
