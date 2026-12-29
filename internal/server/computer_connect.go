package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
	"github.com/kumoSleeping/iridium/internal/store"
)

const (
	maxConnectNote = 200
	maxConnectPath = 500
)

type connectWait struct {
	shareOrigin bool
	at          time.Time
}

// computerConnectAsk is POST /v1/internal/computers/connect: an agent in a session sends a channel
// member an approval card to authorize connecting their personal computer to this Iridium.
func (s *Server) computerConnectAsk(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !c.byAgent() || c.session == "" {
		s.forbid(w, r, &access.Denied{
			What: "sending a computer connection card",
			Need: access.NeedRule,
			Rule: "only an agent in a session asks a member with a computer connection card",
		})
		return
	}
	var req api.NewComputerConnect
	if r.ContentLength != 0 {
		if !readJSON(w, r, &req) {
			return
		}
	}
	note := strings.TrimSpace(req.Note)
	path := strings.TrimSpace(req.Path)
	if utf8.RuneCountInString(note) > maxConnectNote || strings.ContainsAny(note, "\r\n") {
		refuse(w, fault.BadRequest, "note: one line, at most 200 characters")
		return
	}
	if utf8.RuneCountInString(path) > maxConnectPath || strings.ContainsAny(path, "\r\n") {
		refuse(w, fault.BadPath, "path: one line, at most 500 characters")
		return
	}
	shell := req.Shell == nil || *req.Shell

	ch, ok := s.connectChannelOf(c.session, req.Channel)
	if !ok {
		refuse(w, fault.NoSuchChannel, "the agent is not in that channel")
		return
	}

	originID, originName := s.connectOriginOf(c)
	targetLogin, targetName, err := s.resolveConnectTarget(c, ch, req.Who)
	if err != nil {
		s.error(w, r, err)
		return
	}
	targetID := s.personID(targetLogin)
	targetCaller := caller{Identity: s.webWho(targetLogin, targetName)}
	if !s.memberSeesConnectScope(targetCaller, c.session, ch) {
		refuse(w, fault.NoSuchMember, "that member cannot access this channel")
		return
	}

	if originID != "" && s.sameConnectPerson(originID, targetID) {
		originID, originName = "", ""
	}

	ask := &api.ComputerConnectAsk{
		Target:     targetID,
		TargetName: targetName,
		Server:     s.ownName(),
		Origin:     originID,
		OriginName: originName,
		Shell:      shell,
		Path:       path,
		Note:       note,
	}
	nd := s.bindApproval(api.Need{
		Kind:            api.NeedComputerConnect,
		Name:            s.ownName(),
		Asker:           s.agentShown(c.session),
		Session:         c.session,
		Login:           targetLogin,
		Origin:          originID,
		Shell:           shell,
		Path:            path,
		Note:            note,
		Channels:        []string{ch},
		ComputerConnect: ask,
	})
	nd, created := s.asks.addUnless(func(old api.Need) bool {
		return old.Kind == api.NeedComputerConnect &&
			old.Session == c.session &&
			old.Login == targetLogin &&
			old.Shell == shell &&
			old.Path == path &&
			old.Origin == originID
	}, nd)
	if created {
		s.logf("server: %s asked %s (%s) to connect a computer (shell %v, path %q): need %s", nd.Asker, targetName, targetLogin, shell, path, nd.ID)
	}
	reply(w, http.StatusAccepted, api.Pending{Need: nd})
}

func (s *Server) connectChannelOf(sessionID, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		if node, rest, cut := strings.Cut(raw, "/"); cut && s.isSelf(node) {
			raw = rest
		}
		if s.ch != nil && s.ch.In(raw, sessionID) {
			return raw, true
		}
		if raw == sessionID {
			if _, err := s.ss.State(sessionID); err == nil {
				return sessionID, true
			}
		}
		return "", false
	}
	if s.route != nil {
		if call, ok := s.route.WorkChannel(sessionID); ok && call.Ir == "" && call.Channel != "" {
			if call.Channel == sessionID || s.ch != nil && s.ch.In(call.Channel, sessionID) {
				return call.Channel, true
			}
		}
	}
	if s.ch != nil {
		if chs := s.ch.Of(sessionID); len(chs) > 0 {
			return chs[0], true
		}
	}
	if _, err := s.ss.State(sessionID); err == nil {
		return sessionID, true
	}
	return "", false
}

func (s *Server) memberSeesConnectScope(target caller, sessionID, ch string) bool {
	if s.ch != nil {
		if _, is := s.ch.Channel(ch); is {
			return s.inChannel(target, ch) == nil
		}
	}
	st, err := s.ss.State(sessionID)
	return err == nil && s.mayUse(target, st.Session)
}

func (s *Server) connectOriginOf(c caller) (id, name string) {
	pick := func(o gate.Identity) (string, string, bool) {
		if !s.isRealInitiator(o) {
			return "", "", false
		}
		switch {
		case o.Web() && o.Login != "":
			mid := s.personID(o.Login)
			return mid, cmp.Or(s.nameOfMember(mid), o.Name, o.Login), true
		case o.Node && o.Login != "" && ident.IsPerson(o.ID()):
			mid := o.ID()
			if b, ok := s.boundOf(mid); ok && b.Here != "" {
				return b.Here, cmp.Or(s.nameOfMember(b.Here), o.Name, o.Login), true
			}
			return mid, cmp.Or(s.nameOfMember(mid), o.Name, o.Login), true
		}
		return "", "", false
	}
	if inits := s.turnInitiators(c.session); len(inits) > 0 {
		if mid, mname, ok := pick(inits[0]); ok {
			return mid, mname
		}
	}
	if mid, mname, ok := pick(c.Identity); ok {
		return mid, mname
	}
	return "", ""
}

func (s *Server) sameConnectPerson(a, b string) bool {
	if a == b {
		return true
	}
	if ba, ok := s.boundOf(a); ok && (ba.Here == b || ba.There == b) {
		return true
	}
	if bb, ok := s.boundOf(b); ok && (bb.Here == a || bb.There == a) {
		return true
	}
	return false
}

func (s *Server) resolveConnectTarget(c caller, ch, raw string) (login, name string, err error) {
	who := strings.TrimSpace(raw)
	localInfo := func(loginID string) (string, string, bool) {
		if loginID == "" || loginID == "local" || strings.ContainsAny(loginID, ":/") || api.Agent(loginID).Known() {
			return "", "", false
		}
		if e, ok := s.gate().Endpoint(loginID); ok && e.Kind == gate.KindPanel {
			return e.ID, cmp.Or(e.Name, e.ID), true
		}
		return "", "", false
	}
	if who == "" {
		if c.Web() && c.Login != "" {
			if id, nm, ok := localInfo(c.Login); ok {
				return id, nm, nil
			}
		}
		for _, o := range s.turnInitiators(c.session) {
			switch {
			case o.Web() && o.Login != "":
				if id, nm, ok := localInfo(o.Login); ok {
					return id, nm, nil
				}
			case o.Node && o.Login != "":
				if b, ok := s.boundOf(o.ID()); ok {
					if _, l, ok2 := ident.Login(b.Here); ok2 {
						if id, nm, ok3 := localInfo(l); ok3 {
							return id, nm, nil
						}
					}
				}
			}
		}
		return "", "", fault.New(fault.NoSuchMember, "specify who (the channel member whose computer is needed)")
	}

	who = strings.TrimPrefix(who, "@")
	if node, l, cut := strings.Cut(who, "/"); cut {
		if s.isSelf(node) {
			if id, nm, ok := localInfo(l); ok {
				return id, nm, nil
			}
			return "", "", fault.New(fault.NoSuchMember, "no local member "+who)
		}
		full := node + "/" + l
		if appID, err := s.nodeRef(node); err == nil && appID != "" {
			full = appID + "/" + l
		}
		if b, ok := s.boundOf(full); ok {
			if _, hl, ok2 := ident.Login(b.Here); ok2 {
				if id, nm, ok3 := localInfo(hl); ok3 {
					return id, nm, nil
				}
			}
		}
		peerName := node
		if appID, _, _ := strings.Cut(full, "/"); appID != "" {
			peerName = cmp.Or(s.nodeName(appID), node)
		}
		return "", "", fault.New(fault.BadThere, fmt.Sprintf("%s is an account on %s without a local login on %s: their computer connects to %s", cmp.Or(s.nameOfMember(full), l), peerName, s.ownName(), peerName))
	}

	if id, nm, ok := localInfo(who); ok {
		return id, nm, nil
	}

	key := gate.NameKey(who)
	for _, e := range s.gate().Access().Endpoints {
		if e.Kind == gate.KindPanel && e.ID != "local" && (gate.NameKey(e.Name) == key || gate.NameKey(e.ID) == key) {
			return e.ID, cmp.Or(e.Name, e.ID), nil
		}
	}
	for _, p := range s.persons() {
		if gate.NameKey(p.name) != key && gate.NameKey(p.login) != key {
			continue
		}
		if p.app == s.self {
			if id, nm, ok := localInfo(p.login); ok {
				return id, nm, nil
			}
		}
		if b, ok := s.boundOf(p.member); ok {
			if _, hl, ok2 := ident.Login(b.Here); ok2 {
				if id, nm, ok3 := localInfo(hl); ok3 {
					return id, nm, nil
				}
			}
		}
		peerName := cmp.Or(s.nodeName(p.app), p.app)
		return "", "", fault.New(fault.BadThere, fmt.Sprintf("%s is an account on %s without a local login on %s: their computer connects to %s", cmp.Or(p.name, p.login), peerName, s.ownName(), peerName))
	}
	return "", "", fault.New(fault.NoSuchMember, "no member "+who+" in "+ch)
}

// answerComputerConnect handles POST /v1/internal/needs/{id} for a computer_connect card.
func (s *Server) answerComputerConnect(w http.ResponseWriter, r *http.Request, c caller, id string, a api.NeedAnswer) {
	cf, pending := s.asks.lookup(id, true)
	if !pending {
		// If onComputerConnected already resolved this card moments earlier when the executor's
		// hello arrived, return the completed state idempotently.
		if full, had := s.asks.lookup(id, false); had && full.Kind == api.NeedComputerConnect {
			if !s.mayHandleNeed(c, full) {
				s.forbid(w, r, needRefusal(c, full))
				return
			}
			if st, ok := s.asks.wait(r.Context(), id, 0); ok && (a.Allow && st.State == "allowed" || !a.Allow && st.State == "denied") {
				reply(w, http.StatusOK, api.NeedReply{NeedState: st})
				return
			}
		}
		refuse(w, fault.NoSuchNeed, "no such need waiting")
		return
	}
	if !s.mayHandleNeed(c, cf) {
		s.forbid(w, r, needRefusal(c, cf))
		return
	}
	if !a.Allow {
		s.joins.dropWait(id)
		cf, ok := s.asks.take(id)
		if !ok {
			refuse(w, fault.NoSuchNeed, "no such need waiting")
			return
		}
		st := api.NeedState{ID: id, Kind: cf.Kind, Name: cf.Name, State: "denied"}
		s.asks.finish(id, st)
		s.logf("server: %s denied computer_connect %s", c.Name, id)
		reply(w, http.StatusOK, api.NeedReply{NeedState: st})
		return
	}

	// Find the target online computer owned by c (explicitly named, or the sole/latest online one).
	compID, err := s.onlineOwnedComputer(c, a.Computer)
	if err != nil {
		s.error(w, r, err)
		return
	}
	if err := s.ensureComputerConnectScope(r.Context(), compID, cf, c.Name); err != nil {
		switch {
		case errors.Is(err, errGrantDeclined):
			refuse(w, fault.Declined, err.Error())
		case errors.Is(err, remote.ErrNoGrant):
			refuse(w, fault.NoGrant, err.Error())
		case errors.Is(err, wire.ErrOffline):
			refuse(w, fault.Offline, s.offlineText(compID))
		default:
			s.error(w, r, err)
		}
		return
	}
	st, ok := s.completeComputerConnect(id, compID, a.ShareOrigin)
	if !ok {
		refuse(w, fault.NoSuchNeed, "no such need waiting")
		return
	}
	s.logf("server: %s authorized computer %s for need %s", c.Name, compID, id)
	reply(w, http.StatusOK, api.NeedReply{NeedState: st})
}

func (s *Server) ownedComputerID(c caller, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fault.New(fault.BadRequest, "computer is required")
	}
	id, err := s.computerRef(ref)
	if err != nil {
		return "", err
	}
	if id == "" || !s.ownComputer(c, id) {
		return "", errNotOwner
	}
	return id, nil
}

func (s *Server) onlineOwnedComputer(c caller, ref string) (string, error) {
	id, err := s.ownedComputerID(c, ref)
	if err != nil {
		return "", err
	}
	if s.Remote == nil {
		return "", fault.New(fault.Offline, s.offlineText(id))
	}
	mc := s.Remote.Find(id)
	if mc == nil {
		return "", fault.New(fault.Offline, s.offlineText(id))
	}
	if _, ok := mc.Hello(); !ok {
		return "", fault.New(fault.Offline, s.offlineText(id))
	}
	return id, nil
}

func (s *Server) ensureComputerConnectScope(ctx context.Context, compID string, cf api.Need, by string) error {
	if s.Remote == nil {
		return wire.ErrOffline
	}
	mc := s.Remote.Find(compID)
	if mc == nil {
		return wire.ErrOffline
	}
	hi, ok := mc.Hello()
	if !ok || hi == nil {
		return wire.ErrOffline
	}
	needShell := cf.Shell && !hi.ShellOn()
	needPath := cf.Path != "" && len(hi.Roots) > 0 && !pathCoveredByRoots(hi.Sep, hi.Roots, cf.Path)
	if !needShell && !needPath {
		return nil
	}
	p := wire.GrantParams{By: by}
	if needShell {
		on := true
		p.Shell = &on
	}
	if needPath {
		p.Roots = []string{cf.Path}
	}
	_, err := s.grantAt(ctx, compID, p)
	return err
}

func pathCoveredByRoots(sep string, roots []string, target string) bool {
	if len(roots) == 0 || target == "" {
		return true
	}
	if sep == "" {
		sep = sepOf(target)
	}
	cleanTarget := strings.TrimRight(target, `/\`)
	fold := sep == `\`
	for _, root := range roots {
		r := strings.TrimRight(root, `/\`)
		if r == "" {
			return true
		}
		if fold {
			if strings.EqualFold(cleanTarget, r) || len(cleanTarget) > len(r) && strings.EqualFold(cleanTarget[:len(r)], r) && (cleanTarget[len(r)] == '\\' || cleanTarget[len(r)] == '/') {
				return true
			}
		} else if cleanTarget == r || strings.HasPrefix(cleanTarget, r+"/") {
			return true
		}
	}
	return false
}

// onComputerConnected completes a waiting computer_connect card explicitly bound to compID (via
// pairByCode or an explicit JoinCodeAsk.Computer) once compID completes its hello handshake.
func (s *Server) onComputerConnected(compID string) {
	if s.joins == nil || s.asks == nil {
		return
	}
	if s.computerOwner(compID) == "" {
		return
	}
	var hi *wire.Hello
	if s.Remote != nil {
		if mc := s.Remote.Find(compID); mc != nil {
			hi, _ = mc.Hello()
		}
	}
	matches := s.joins.takeConnectedWaits(compID, func(needID string, paired bool) bool {
		if paired {
			return true
		}
		cf, ok := s.asks.lookup(needID, true)
		if !ok || hi == nil {
			return false
		}
		if cf.Shell && !hi.ShellOn() {
			return false
		}
		if cf.Path != "" && len(hi.Roots) > 0 && !pathCoveredByRoots(hi.Sep, hi.Roots, cf.Path) {
			return false
		}
		return true
	}, time.Now())
	for _, m := range matches {
		if st, ok := s.completeComputerConnect(m.needID, compID, m.shareOrigin); ok {
			s.logf("server: computer %s (%s) connected, completing need %s (%s)", s.computerName(compID), compID, m.needID, st.State)
		}
	}
}

func (s *Server) completeComputerConnect(needID, compID string, shareOrigin bool) (api.NeedState, bool) {
	s.joins.dropWait(needID)
	cf, ok := s.asks.take(needID)
	if !ok {
		if st, found := s.asks.wait(context.Background(), needID, 0); found && st.State == "allowed" {
			return st, true
		}
		return api.NeedState{}, false
	}
	origin := cf.Origin
	if cf.ComputerConnect != nil && cf.ComputerConnect.Origin != "" {
		origin = cf.ComputerConnect.Origin
	}
	if shareOrigin && origin != "" && s.st != nil {
		var changed bool
		s.accessMu.Lock()
		if list, err := s.st.AccessList(compID); err == nil {
			had := list.Users[origin]
			a := store.Access{Admin: had.Admin, Bash: true, ICU: had.ICU || had.Admin, Harness: []string{}}
			if err := s.st.ChangeAccess(compID, origin, list.Master, &a); err != nil {
				s.logf("server: granting %s use of computer %s: %v", origin, compID, err)
			} else {
				changed = true
			}
		}
		s.accessMu.Unlock()
		if changed {
			s.accessUpdated(compID, origin)
		}
	}
	st := api.NeedState{
		ID:    needID,
		Kind:  cf.Kind,
		Name:  s.computerName(compID),
		App:   compID,
		State: "allowed",
	}
	s.asks.finish(needID, st)
	return st, true
}
