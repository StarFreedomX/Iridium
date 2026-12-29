package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/store"
)

type farTurnKey struct{ app, agent string }

type farTurnEntry struct {
	holders    string
	holdersSet bool
	seq        uint64
}

type mayLease struct {
	c    caller
	at   string
	need access.Need
	stop func()
}

const farSentDirty = "\x00"

type farSentEntry struct {
	enc string
	seq uint64
}

// mayState holds active admitted leases and live remote turn holder lists
// (docs/may.md). Lock ordering: never hold mu while calling may or stop.
type mayState struct {
	mu       sync.Mutex
	lastSeq  uint64
	leases   map[*mayLease]struct{}
	farTurns map[farTurnKey]farTurnEntry
	farSent  map[string]map[string]farSentEntry // session -> peerApp -> last encoded Holders sent
}

type linkHoldersPush struct {
	Agent   string   `json:"agent"`
	Holders []string `json:"holders"`
	Seq     uint64   `json:"seq,omitempty"`
}

func (s *Server) nextFarSeq() uint64 {
	if s == nil {
		return 0
	}
	s.mayState.mu.Lock()
	seq := s.nextFarSeqLocked()
	s.mayState.mu.Unlock()
	return seq
}

func (s *Server) nextFarSeqLocked() uint64 {
	now := uint64(time.Now().UnixNano())
	if now <= s.mayState.lastSeq {
		now = s.mayState.lastSeq + 1
	}
	s.mayState.lastSeq = now
	return now
}

func (s *Server) farTurnOf(app, agent string) (farTurnEntry, bool) {
	if s == nil || app == "" || agent == "" {
		return farTurnEntry{}, false
	}
	s.mayState.mu.Lock()
	e, ok := s.mayState.farTurns[farTurnKey{app, agent}]
	s.mayState.mu.Unlock()
	return e, ok
}

func (s *Server) setFarTurn(app, agent, holders string, set bool, seq uint64) bool {
	if s == nil || app == "" || agent == "" || !set {
		return false
	}
	k := farTurnKey{app, agent}
	s.mayState.mu.Lock()
	if s.mayState.farTurns == nil {
		s.mayState.farTurns = map[farTurnKey]farTurnEntry{}
	}
	prev, had := s.mayState.farTurns[k]
	if had && seq > 0 && prev.seq > 0 && seq < prev.seq {
		s.mayState.mu.Unlock()
		return false
	}
	if seq == 0 {
		seq = prev.seq
	}
	next := farTurnEntry{holders: holders, holdersSet: true, seq: seq}
	changed := !had || prev.holders != next.holders || prev.holdersSet != next.holdersSet
	s.mayState.farTurns[k] = next
	s.mayState.mu.Unlock()
	return changed
}

// seedFarTurn populates the remote turn table after a daemon restart if no
// newer entry has been recorded yet.
func (s *Server) seedFarTurn(app, agent, holders string, set bool) {
	if s == nil || app == "" || agent == "" || !set {
		return
	}
	k := farTurnKey{app, agent}
	s.mayState.mu.Lock()
	if s.mayState.farTurns == nil {
		s.mayState.farTurns = map[farTurnKey]farTurnEntry{}
	}
	if _, exists := s.mayState.farTurns[k]; !exists {
		s.mayState.farTurns[k] = farTurnEntry{holders: holders, holdersSet: true}
	}
	s.mayState.mu.Unlock()
}

func (s *Server) deleteFarTurn(app, agent string, seq uint64) bool {
	if s == nil || app == "" || agent == "" {
		return false
	}
	k := farTurnKey{app, agent}
	s.mayState.mu.Lock()
	prev, had := s.mayState.farTurns[k]
	if !had || (seq > 0 && prev.seq > 0 && seq < prev.seq) {
		s.mayState.mu.Unlock()
		return false
	}
	delete(s.mayState.farTurns, k)
	s.mayState.mu.Unlock()
	return true
}

func (s *Server) recordFarTurn(c caller) {
	if s == nil || c.linkCommand != nil || !s.isLinkCaller(c) || !strings.HasPrefix(c.Login, ident.AgentPrefix) {
		return
	}
	if !c.linkHoldersSet {
		if s.deleteFarTurn(c.App, c.Login, c.linkHoldersSeq) {
			s.recheckLeases()
		}
		return
	}
	if s.setFarTurn(c.App, c.Login, c.linkHolders, true, c.linkHoldersSeq) {
		s.recheckLeases()
	}
}

func (s *Server) noteFarSent(session, app string) {
	if s == nil || session == "" || app == "" {
		return
	}
	s.mayState.mu.Lock()
	if s.mayState.farSent == nil {
		s.mayState.farSent = map[string]map[string]farSentEntry{}
	}
	if s.mayState.farSent[session] == nil {
		s.mayState.farSent[session] = map[string]farSentEntry{}
	}
	if _, exists := s.mayState.farSent[session][app]; !exists {
		s.mayState.farSent[session][app] = farSentEntry{enc: farSentDirty}
	}
	s.mayState.mu.Unlock()
}

// forgetFarSession drops cached outbound peer tracking and remote turn holders
// for sessionID, rechecking admitted leases if any farTurns entry was removed.
func (s *Server) forgetFarSession(sessionID string) {
	if s == nil || sessionID == "" {
		return
	}
	agentID := ident.AgentPrefix + sessionID
	s.mayState.mu.Lock()
	delete(s.mayState.farSent, sessionID)
	dropped := false
	for k := range s.mayState.farTurns {
		if k.agent == agentID {
			delete(s.mayState.farTurns, k)
			dropped = true
		}
	}
	s.mayState.mu.Unlock()
	if dropped {
		s.recheckLeases()
	}
}

func parseHolderID(who, self string) (node, login string, ok bool) {
	node, login, ok = ident.Login(who)
	if !ok || node == self || !ident.ValidNode(node) || !validLogin(login) {
		return "", "", false
	}
	return node, login, true
}

// formatLinkHolders builds the outbound Holders list for app (excluding app's
// own logins and relay local IDs, while keeping both bound and original IDs).
func (s *Server) formatLinkHolders(hs []caller, app string) []string {
	list := make([]string, 0, len(hs)*2)
	seen := make(map[string]bool, len(hs)*2)
	add := func(who string) {
		node, login, ok := ident.Login(who)
		if !ok || !ident.ValidNode(node) || node == app || !validLogin(login) || seen[who] {
			return
		}
		seen[who] = true
		list = append(list, who)
	}
	for _, h := range hs {
		hFull, _, _ := s.outboundLinkPerson(h.Identity, app)
		if h.Node && !h.Web() && !h.Host() && h.App != app {
			if hFull != "" && hFull != s.personID(gate.HostID) {
				add(hFull)
			}
			add(h.ID())
		} else {
			add(hFull)
		}
	}
	if len(list) == 0 {
		return nil
	}
	return list
}

// pushFarHolders notifies every peer node that previously received sessionID's
// Holders list when its live holders change or are fully revoked. Peers that
// are offline or fail delivery stay dirty ("\x00") for retry on reconnect.
func (s *Server) pushFarHolders(sessionID string) {
	s.pushFarHoldersWhere(sessionID, "", false)
}

func (s *Server) pushFarHoldersAll() {
	if s == nil || s.linkc == nil {
		return
	}
	s.mayState.mu.Lock()
	sessions := make([]string, 0, len(s.mayState.farSent))
	for sid := range s.mayState.farSent {
		sessions = append(sessions, sid)
	}
	s.mayState.mu.Unlock()
	for _, sid := range sessions {
		s.pushFarHoldersWhere(sid, "", false)
	}
}

func (s *Server) pushFarHoldersFor(app string) {
	if s == nil || s.linkc == nil || app == "" {
		return
	}
	s.mayState.mu.Lock()
	var sessions []string
	for sid, peers := range s.mayState.farSent {
		if _, ok := peers[app]; ok {
			sessions = append(sessions, sid)
		}
	}
	s.mayState.mu.Unlock()
	for _, sid := range sessions {
		s.pushFarHoldersWhere(sid, app, true)
	}
}

func (s *Server) pushFarHoldersWhere(sessionID, onlyApp string, force bool) {
	if s == nil || s.linkc == nil || sessionID == "" {
		return
	}
	s.mayState.mu.Lock()
	peers := s.mayState.farSent[sessionID]
	if len(peers) == 0 {
		s.mayState.mu.Unlock()
		return
	}
	apps := make([]string, 0, len(peers))
	for app := range peers {
		if onlyApp == "" || app == onlyApp {
			apps = append(apps, app)
		}
	}
	// Allocate seq before reading holders so a concurrent revoke always gets a higher seq.
	seq := s.nextFarSeqLocked()
	s.mayState.mu.Unlock()

	agentID := ident.AgentPrefix + sessionID
	hs, allRev := s.holders(caller{agent: true, session: sessionID})
	if !allRev && (len(hs) == 0 || (hs[0].Login == "" && hs[0].App == "")) {
		return
	}
	for _, app := range apps {
		var list []string
		if allRev {
			list = []string{}
		} else {
			list = s.formatLinkHolders(hs, app)
			if list == nil {
				list = []string{}
			}
		}
		enc := strings.Join(list, " ")
		linkID, linked := s.linkc.Of(app)
		if !linked || !s.linkc.Online(linkID) {
			s.mayState.mu.Lock()
			if peers := s.mayState.farSent[sessionID]; peers != nil {
				if cur := peers[app]; seq >= cur.seq {
					peers[app] = farSentEntry{enc: farSentDirty, seq: seq}
				}
			}
			s.mayState.mu.Unlock()
			continue
		}
		s.mayState.mu.Lock()
		prev := s.mayState.farSent[sessionID][app]
		s.mayState.mu.Unlock()
		if prev.seq > seq || (!force && prev.enc == enc) {
			continue
		}

		body, _ := json.Marshal(linkHoldersPush{Agent: agentID, Holders: list, Seq: seq})
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/internal/link/holders", bytes.NewReader(body))
		delivered := false
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			if resp, err := s.linkc.Send(ctx, linkID, nil, req); err == nil {
				// Treat 404/405 as an older peer that does not implement this route.
				if (resp.StatusCode >= 200 && resp.StatusCode < 300) || resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
					delivered = true
				}
				_ = resp.Body.Close()
			}
		}
		cancel()

		s.mayState.mu.Lock()
		if peers := s.mayState.farSent[sessionID]; peers != nil {
			if cur := peers[app]; seq >= cur.seq {
				val := farSentDirty
				if delivered {
					val = enc
				}
				peers[app] = farSentEntry{enc: val, seq: seq}
			}
		}
		s.mayState.mu.Unlock()
	}
}

// receiveFarHolders is POST /v1/internal/link/holders: updates a peer agent's
// live turn holders and rechecks admitted leases. Older peers never call it.
func (s *Server) receiveFarHolders(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !s.ownLinkToken(c) {
		s.forbid(w, r, errLinkToken)
		return
	}
	var push linkHoldersPush
	if !readJSON(w, r, &push) {
		return
	}
	if !strings.HasPrefix(push.Agent, ident.AgentPrefix) || push.Holders == nil {
		refuse(w, fault.BadRequest, "invalid holders update")
		return
	}
	if s.setFarTurn(c.App, push.Agent, strings.Join(push.Holders, " "), true, push.Seq) {
		s.recheckLeases()
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// holders returns the active callers whose permissions c carries right now
// (never a stale request-start snapshot), and whether all permissions on the
// turn were revoked (docs/may.md).
func (s *Server) holders(c caller) (hs []caller, revoked bool) {
	if s == nil {
		return []caller{c}, false
	}
	// Link nested command or Link agent. Prefer the live remote turn table
	// (updated by incoming requests and POST internal/link/holders).
	if c.linkCommand != nil || (s.isLinkCaller(c) && strings.HasPrefix(c.Login, ident.AgentPrefix)) {
		app, agent := c.App, c.Login
		if c.linkCommand != nil {
			app, agent = c.linkCommand.App, c.linkCommand.Agent
		}
		holdersRaw, holdersSet := c.linkHolders, c.linkHoldersSet
		if e, ok := s.farTurnOf(app, agent); ok {
			holdersRaw, holdersSet = e.holders, e.holdersSet
		}
		if holdersSet {
			if strings.TrimSpace(holdersRaw) == "" {
				return nil, true
			}
			out := make([]caller, 0, 2)
			for who := range strings.FieldsSeq(holdersRaw) {
				if _, _, ok := parseHolderID(who, s.self); !ok {
					continue
				}
				h := c
				h.linkFor = who
				h.linkHolders = ""
				h.linkHoldersSet = false
				out = append(out, h)
			}
			return out, false
		}
		// Nested command without Holders stays with its opener; older Link peers
		// without Holders fall back to [For] (resolved by turnIdentity).
		return []caller{c}, false
	}
	// Local agent turn.
	if c.byAgent() && c.session != "" {
		live, allRev := s.liveTurnHolders(c.session)
		if allRev {
			return nil, true
		}
		if len(live) > 0 {
			out := make([]caller, 0, len(live))
			for _, h := range live {
				alt := c
				if !(h.App == c.App && h.Login == c.Login && h.Limited == c.Limited) {
					alt.Identity = h
					alt.Identity.Session = c.session
					alt.linkFor = ""
				}
				out = append(out, alt)
			}
			return out, false
		}
	}
	// Everything else: person, Bot, script, computer TOKEN, host entry, or ungoverned session.
	return []caller{c}, false
}

// allBackOrNoLoginHolders reports whether a linked agent's active holders are all either
// accounts of this node itself or placeholder logins without a concrete account (with no shared
// group grant on l), so Satori returns 403 with bind guidance instead of 422 no_such_guild.
func (s *Server) allBackOrNoLoginHolders(c caller, l serverlink.Link) bool {
	if !l.On {
		return false
	}
	hs, revoked := s.holders(c)
	if revoked {
		return false
	}
	if len(hs) == 0 {
		holdersRaw := c.linkHolders
		if e, ok := s.farTurnOf(c.App, c.Login); ok && e.holdersSet {
			holdersRaw = e.holders
		}
		if strings.TrimSpace(holdersRaw) == "" {
			return false
		}
		for who := range strings.FieldsSeq(holdersRaw) {
			if node, _, ok := ident.Login(who); !ok || node != s.self {
				return false
			}
		}
		return true
	}
	for _, h := range hs {
		node, login, ok := ident.Login(h.linkFor)
		if ok && node == s.self {
			continue
		}
		noLogin := (!ok && (h.linkFor == "" || h.linkFor == gate.HostID || h.linkFor == unknownOrigin)) ||
			(ok && node == l.App && (login == "" || login == gate.HostID || login == unknownOrigin))
		if !noLogin {
			return false
		}
		r, _ := s.rights(h, store.Host)
		if r.All || slices.ContainsFunc(r.Guilds, l.Shares) {
			return false
		}
	}
	return true
}

// rights returns what a single holder h holds on machine at (""/"host" or a
// personal computer ID/name) and the denial to surface if it does not satisfy
// the requested need. It is the single machine authorization entry that calls
// can and linkGrant (docs/may.md).
func (s *Server) rights(h caller, at string) (store.Access, *access.Denied) {
	id, valid := s.turnIdentity(h)
	l, _, linked := s.turnLink(h)
	own := s.ownName()
	if phoneID, isPhone := strings.CutPrefix(at, store.PhonePrefix); isPhone {
		if s.st == nil {
			return store.Access{}, &access.Denied{What: "using " + at + " on " + own, Rule: "no such phone"}
		}
		p, err := s.st.Phone(phoneID)
		if err != nil {
			return store.Access{}, &access.Denied{What: "using " + at + " on " + own, Rule: "no such phone"}
		}
		compGrant, denied := s.rights(h, p.Machine)
		if !compGrant.Bash {
			return store.Access{}, denied
		}
		list, err := s.st.AccessList(store.PhoneMachine(p.ID))
		if err != nil {
			return store.Access{}, &access.Denied{What: "using " + p.Name, Need: access.NeedBash}
		}
		if p.Machine == store.Host && h.Host() {
			return store.Access{Bash: true, All: true, Harness: []string{}}, nil
		}
		if !valid {
			return store.Access{}, &access.Denied{What: "using " + p.Name, Need: access.NeedBash}
		}
		if list.Master != "" && s.samePerson(id.ID(), list.Master) {
			return store.Access{Bash: true, All: true, Harness: []string{}}, nil
		}
		for who := range list.Users {
			if s.samePerson(id.ID(), who) {
				return store.Access{Bash: true, All: true, Harness: []string{}}, nil
			}
		}
		who := cmp.Or(id.Name, h.Name, id.ID())
		if linked {
			who = cmp.Or(s.peerLoginName(id.App, id.Login, caller{}), id.ID())
		}
		return store.Access{}, errNotOwner.Doing("using " + p.Name).Because(p.Name + " is not shared with " + who)
	}
	if at == "" || at == store.Host {
		if linked {
			peer := cmp.Or(s.nodeName(l.App), l.Name, l.App)
			if !l.On {
				return store.Access{}, &access.Denied{What: "using " + own, Rule: own + "'s Link to " + peer + " is off"}
			}
			if valid {
				return s.linkGrant(l, id, hasDefault(id.Login, h.Limited)), &access.Denied{What: "using " + own, Need: access.NeedBash}
			}
			return store.Access{}, &access.Denied{What: "using " + own, Need: access.NeedBash}
		}
		if valid {
			return s.can(id, store.Host), errNonGuestOnly.Doing("using " + own)
		}
		return store.Access{}, errNonGuestOnly.Doing("using " + own)
	}
	info, ok := s.computerInfo(at)
	if !ok {
		err := s.needNonGuest(h)
		if d, is := err.(*access.Denied); is {
			return store.Access{}, d.Doing("using " + at + " on " + own)
		}
		if err == nil { // a Member may, were it there
			err = errNoComputer
		}
		return store.Access{}, &access.Denied{What: "using " + at + " on " + own, Rule: err.Error()}
	}
	comp := cmp.Or(info.Name, info.ID) + " on " + own
	if linked && !l.On {
		peer := cmp.Or(s.nodeName(l.App), l.Name, l.App)
		return store.Access{}, &access.Denied{What: "using " + comp, Rule: own + "'s Link to " + peer + " is off"}
	}
	var got store.Access
	if valid {
		got = s.can(id, info.ID)
	}
	if by := s.speaker(h); by != "" && got.Bash && info.Owner != "" && !s.answersFor(by, id) && !s.takesWord(info.Owner, by) {
		// Only named by that Iridium, a third node's: its owner's to take (computernodes.go).
		peer := cmp.Or(s.nodeName(by), by)
		return store.Access{}, &access.Denied{What: "using " + comp, Need: access.NeedRule, Asks: info.ID, AsksFor: id.ID(),
			Rule: "its owner has not let " + peer + " act there for other nodes' people (" + id.ID() + "). The owner is asked on a card in " + own + ": tell your person, and try again once it is allowed"}
	}
	if h.bare() {
		return got, errComputerPerson.Doing("using " + comp)
	}
	if info.Owner == "" {
		return got, errNotOwner.Doing("using " + comp).Because(comp + " has no owner. Reconnect it from the intended login")
	}
	if id.Login == unknownOrigin {
		return got, errNotOwner.Doing("using " + comp).Because("this turn is no one's")
	}
	who := cmp.Or(id.Name, h.Name, id.ID())
	if linked {
		// The transport's name is the Link's alias, not a person's.
		who = cmp.Or(s.peerLoginName(id.App, id.Login, caller{}), id.ID())
	}
	if o, ok := s.gate().Endpoint(info.Owner); ok && s.seesUser(h, s.personID(o.ID)) {
		return got, errNotOwner.Doing("using " + comp).Because(comp + " is " + o.Name + "'s, not shared with " + who)
	}
	return got, errNotOwner.Doing("using " + comp).Because(comp + " is not shared with " + who)
}

func satisfiesNeed(a store.Access, need access.Need) bool {
	switch need {
	case access.NeedBash:
		return a.Bash
	case access.NeedICU:
		return a.ICU
	case access.NeedAdmin:
		return a.Admin
	case access.NeedUser:
		return a.All
	default:
		return false
	}
}

func (s *Server) mayLive(c caller, at string, need access.Need) error {
	hs, revoked := s.holders(c)
	if revoked {
		return errNonGuestOnly.Doing("using " + s.machineLabel(at)).Because("all permissions on this turn were revoked")
	}
	if len(hs) == 0 {
		return errNonGuestOnly.Doing("using " + s.machineLabel(at))
	}
	if need == access.NeedICU && (at == "" || at == store.Host) {
		need = access.NeedBash // this Iridium's own machine is given whole
	}
	var first error
	for _, h := range hs {
		a, denied := s.rights(h, at)
		if satisfiesNeed(a, need) {
			return nil
		}
		if need == access.NeedICU && a.Bash {
			denied = errNotOwner.Doing("Computer Use on " + s.machineLabel(at)).Because("it is shared for files and terminals, not for Computer Use")
		}
		if first == nil || denied.Asks != "" && !asksOwner(first) {
			first = denied
		}
	}
	return first
}

// may authorizes c for need on at (""/"host" or a personal computer ID/name).
// It passes when any active holder satisfies need; otherwise it returns the
// first holder's denial (docs/may.md).
func (s *Server) may(c caller, at string, need access.Need) error {
	s.recordFarTurn(c)
	return s.mayLive(c, at, need)
}

// admit checks may(c, at, need) once and registers stop to run on any future
// recheckLeases where may no longer passes. Call release when the operation
// ends on its own.
func (s *Server) admit(c caller, at string, need access.Need, stop func()) (release func(), err error) {
	s.recordFarTurn(c)
	if err := s.mayLive(c, at, need); err != nil {
		return nil, err
	}
	// Do not retain a stale Holders snapshot on the lease once recorded in farTurns.
	leaseCaller := c
	if leaseCaller.linkCommand == nil && s.isLinkCaller(leaseCaller) && strings.HasPrefix(leaseCaller.Login, ident.AgentPrefix) && leaseCaller.linkHoldersSet {
		leaseCaller.linkHolders = ""
		leaseCaller.linkHoldersSet = false
		leaseCaller.linkHoldersSeq = 0
	}
	l := &mayLease{c: leaseCaller, at: at, need: need, stop: stop}
	s.mayState.mu.Lock()
	if s.mayState.leases == nil {
		s.mayState.leases = map[*mayLease]struct{}{}
	}
	s.mayState.leases[l] = struct{}{}
	s.mayState.mu.Unlock()
	return func() {
		s.mayState.mu.Lock()
		delete(s.mayState.leases, l)
		s.mayState.mu.Unlock()
	}, nil
}

// recheckLeases re-evaluates every active lease admitted through admit and
// invokes stop (at most once, outside the lock) for each lease that no longer
// satisfies may. Named recheckLeases to avoid colliding with the existing
// HTTP handler (*Server).recheck (POST /v1/internal/sessions/{id}/recheck).
func (s *Server) recheckLeases() {
	if s == nil {
		return
	}
	s.mayState.mu.Lock()
	if len(s.mayState.leases) == 0 {
		s.mayState.mu.Unlock()
		return
	}
	all := make([]*mayLease, 0, len(s.mayState.leases))
	for l := range s.mayState.leases {
		all = append(all, l)
	}
	s.mayState.mu.Unlock()
	for _, l := range all {
		if s.mayLive(l.c, l.at, l.need) == nil {
			continue
		}
		var stop func()
		s.mayState.mu.Lock()
		if _, ok := s.mayState.leases[l]; ok {
			delete(s.mayState.leases, l)
			stop = l.stop
		}
		s.mayState.mu.Unlock()
		if stop != nil {
			stop()
		}
	}
}

// checkMachine enforces live machine authorization for c on machine
// (""/"host" or a personal computer ID/name).
func (s *Server) checkMachine(c caller, machine string) error {
	return s.may(c, machine, access.NeedBash)
}

func (s *Server) usesWhole(c caller, machine string) bool {
	return s.may(c, machine, access.NeedBash) == nil
}

// personHasMachineBash reports whether person login who currently holds terminal (bash)
// permission on machine (store.Host or a personal computer ID). Scripts, Bots, wildcards,
// and agents never qualify for phone rosters.
func (s *Server) personHasMachineBash(who, machine string) bool {
	if s.st == nil || s.g == nil || strings.HasSuffix(who, "/*") {
		return false
	}
	node, login, ok := ident.Login(who)
	if !ok || ident.KindOf(who) == ident.Script || ident.KindOf(who) == ident.Bot || ident.IsBotLogin(login) {
		return false
	}
	if node == s.self {
		e, ok := s.gate().Endpoint(login)
		if !ok || e.Kind != gate.KindPanel {
			return false
		}
		return s.can(gate.Identity{Self: s.self, App: s.self, Login: login, Node: true}, machine).Bash
	}
	if !ident.ValidNode(node) {
		return false
	}
	if machine == store.Host {
		if b, ok := s.boundOf(who); ok && b.Here != "" && b.Here != who {
			if s.personHasMachineBash(b.Here, store.Host) {
				return true
			}
		}
		if s.links != nil {
			rem := gate.Identity{Self: s.self, App: node, Login: login, Node: true}
			for _, v := range s.links.List() {
				l, ok := s.links.Outgoing(v.ID)
				if !ok || !l.On || l.App == "" {
					continue
				}
				if s.linkGrant(l, rem, false).Bash {
					return true
				}
			}
		}
		return false
	}
	return s.can(gate.Identity{Self: s.self, App: node, Login: login, Node: true}, machine).Bash
}

// phoneEligibleUsers returns every <node>/<login> currently holding terminal (bash)
// permission on machine, sorted for deterministic roster rendering.
func (s *Server) phoneEligibleUsers(machine string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(who string) {
		if who == "" || seen[who] {
			return
		}
		if s.personHasMachineBash(who, machine) {
			seen[who] = true
			out = append(out, who)
		}
	}
	if s.g != nil {
		for _, e := range s.gate().Access().Endpoints {
			if e.Kind == gate.KindPanel {
				add(s.personID(e.ID))
			}
		}
	}
	if machine == store.Host {
		if s.st != nil {
			for _, b := range s.bindRows() {
				add(b.There)
			}
		}
		if s.links != nil && s.st != nil {
			for _, v := range s.links.List() {
				l, ok := s.links.Outgoing(v.ID)
				if !ok || !l.On || l.App == "" {
					continue
				}
				if list, err := s.st.AccessList("link:" + l.ID); err == nil {
					for who := range list.Users {
						add(who)
					}
				}
			}
		}
	} else if s.st != nil {
		if list, err := s.st.AccessList(machine); err == nil {
			for who := range list.Users {
				add(who)
			}
		}
		for _, b := range s.bindRows() {
			add(b.There)
		}
	}
	slices.Sort(out)
	return out
}

// canManageComputerPhones reports whether caller c may add, inspect attached devices on,
// edit, remove, or manage rosters of phones attached to machine (in person only).
func (s *Server) canManageComputerPhones(c caller, machine string) bool {
	if c.byAgent() || !s.inPerson(c) || (!c.Host() && !c.Web()) {
		return false
	}
	if machine == store.Host {
		if c.Host() {
			return true
		}
		if list, err := s.st.AccessList(store.Host); err == nil && list.Master != "" && s.samePerson(c.ID(), list.Master) {
			return true
		}
		return s.canHost(c).Admin
	}
	info, ok := s.gate().Endpoint(machine)
	if !ok || !s.isComputer(info) {
		return false
	}
	return s.may(c, machine, access.NeedAdmin) == nil
}

func (s *Server) canManagePhone(c caller, p store.Phone) bool {
	return s.canManageComputerPhones(c, p.Machine)
}

// isLinkAdmin reports whether remote identity (app, login) — optionally arriving via link app
// via — holds Admin permission through the sanctioned Link access path (docs/may.md).
func (s *Server) isLinkAdmin(app, login, via string) bool {
	if s.links == nil || app == "" {
		return false
	}
	id := gate.Identity{Self: s.self, Node: true, App: app, Login: login}
	if l, ok := s.links.ByApp(app); ok {
		return s.can(id, "link:"+l.ID).Admin
	}
	if via != "" {
		if l, ok := s.links.ByApp(via); ok {
			return s.can(id, "link:"+l.ID).Admin
		}
	}
	return false
}
