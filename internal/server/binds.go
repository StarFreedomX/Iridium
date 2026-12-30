package server

// A login of this node bound to logins of linked nodes (docs/link.md "账号绑定"): one person across
// the connected component of direct pairs and doubly-attested peer edges. Asked by the login here
// (POST internal/binds), told the other node over their Link (POST internal/link/binds, op ask),
// answered there by that login alone (its 请求: a link_bind need), told back (yes, no); each node
// keeps its own direct pairs and tells its linked peers of them (op edges), accepting a remote pair
// only when both of its linked endpoints attest it. Either side of a direct pair unbinds it on both
// (drop), detaching its branch cleanly. The bound set shares one chosen name and face (the latest
// LooksAt across the component), has on each machine the higher grant of its logins', and is one
// person everywhere by the login here (oneID, personProfile).

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/store"
)

// bindsKey is the carried state of the pairs (api.Binds).
const bindsKey = "binds"

// bindPath is where one node tells another of a pair (api.PeerBind).
const bindPath = "/v1/internal/link/binds"

func (s *Server) bindRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/internal/binds", s.bindAsk)
	mux.HandleFunc("DELETE /v1/internal/binds", s.bindDrop)
	mux.HandleFunc("PUT /v1/internal/binds/looks", s.bindLooks)
	mux.HandleFunc("GET /v1/internal/binds/github", s.bindGitHubs)
	mux.HandleFunc("POST /v1/internal/link/binds", s.peerBind) // bindPath
	s.linkAskRoutes(mux)
}

// bindRows is every direct pair as kept here (asked, sent, bound and drop).
func (s *Server) bindRows() []store.Bind {
	if s.st == nil {
		return nil
	}
	rows, err := s.st.Binds()
	if err != nil {
		s.logf("server: binds: %v", err)
		return nil
	}
	return rows
}

// peerBindRows is every direct bound pair attested by linked peers.
func (s *Server) peerBindRows() []store.PeerBind {
	if s.st == nil {
		return nil
	}
	rows, err := s.st.PeerBinds()
	if err != nil {
		s.logf("server: peer binds: %v", err)
		return nil
	}
	return rows
}

// peerBoundName is the display name a peer attested for login id ("<peer>/<login>"), or "".
func (s *Server) peerBoundName(id string) string {
	if id == "" {
		return ""
	}
	for _, e := range s.peerBindRows() {
		if e.Here == id && e.Name != "" {
			return e.Name
		}
	}
	return ""
}

type verifiedBindEdge struct {
	a, b               string
	nameNode, faceNode string
	looksAt            int64
	direct             *store.Bind
}

type boundTopology struct {
	all      []store.Bind
	byMember map[string]store.Bind
	memberAt map[[2]string]string
	pairs    map[string][]string
}

// boundGraph closes direct local BindBound pairs with remote pairs attested by both of their
// linked endpoint nodes, keeping at most one login per node in each person's component and picking
// the latest LooksAt across the component for NameNode and FaceNode.
func (s *Server) boundGraph() boundTopology {
	out := boundTopology{
		byMember: map[string]store.Bind{},
		memberAt: map[[2]string]string{},
	}
	rows := s.bindRows()
	peers := s.peerBindRows()
	if len(rows) == 0 && len(peers) == 0 {
		return out
	}

	validPeer := func(node string) bool {
		return node != "" && node != s.self && s.isNodeApp(node)
	}

	reported := make(map[[3]string]store.PeerBind, len(peers))
	for _, e := range peers {
		if validPeer(e.Peer) && ident.Node(e.Here) == e.Peer && ident.IsPerson(e.Here) && ident.IsPerson(e.There) {
			reported[[3]string{e.Peer, e.Here, e.There}] = e
		}
	}

	var edges []verifiedBindEdge
	for i := range rows {
		b := rows[i]
		if b.State != store.BindBound {
			continue
		}
		looksAt := cmp.Or(b.LooksAt, b.At)
		nameNode, faceNode := b.NameNode, b.FaceNode
		if pe, ok := reported[[3]string{b.Peer, b.There, b.Here}]; ok && pe.LooksAt > looksAt {
			nameNode, faceNode, looksAt = pe.NameNode, pe.FaceNode, pe.LooksAt
		}
		cp := b
		edges = append(edges, verifiedBindEdge{
			a:        b.Here,
			b:        b.There,
			nameNode: nameNode,
			faceNode: faceNode,
			looksAt:  looksAt,
			direct:   &cp,
		})
	}

	var remoteEdges []verifiedBindEdge
	for _, e1 := range peers {
		p, q := e1.Peer, ident.Node(e1.There)
		if p >= q || !validPeer(p) || !validPeer(q) || ident.Node(e1.Here) != p || !ident.IsPerson(e1.Here) || !ident.IsPerson(e1.There) {
			continue
		}
		e2, ok := reported[[3]string{q, e1.There, e1.Here}]
		if !ok {
			continue
		}
		best := e1
		if e2.LooksAt > e1.LooksAt {
			best = e2
		}
		remoteEdges = append(remoteEdges, verifiedBindEdge{
			a:        e1.Here,
			b:        e1.There,
			nameNode: best.NameNode,
			faceNode: best.FaceNode,
			looksAt:  best.LooksAt,
		})
	}
	slices.SortFunc(remoteEdges, func(x, y verifiedBindEdge) int {
		return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b))
	})
	edges = append(edges, remoteEdges...)
	if len(edges) == 0 {
		return out
	}

	type comp struct {
		parent string
		byNode map[string]string
		edges  []verifiedBindEdge
	}
	comps := map[string]*comp{}
	ensure := func(u string) string {
		if _, ok := comps[u]; !ok {
			comps[u] = &comp{parent: u, byNode: map[string]string{ident.Node(u): u}}
		}
		r := u
		for comps[r].parent != r {
			r = comps[r].parent
		}
		for cur := u; cur != r; {
			next := comps[cur].parent
			comps[cur].parent = r
			cur = next
		}
		return r
	}

	adj := map[string][]string{}
	directByPair := map[[2]string]store.Bind{}
	addAdj := func(u, v string) {
		if !slices.Contains(adj[u], v) {
			adj[u] = append(adj[u], v)
		}
		if !slices.Contains(adj[v], u) {
			adj[v] = append(adj[v], u)
		}
	}

	for _, e := range edges {
		if e.a == "" || e.b == "" || e.a == e.b {
			continue
		}
		ra, rb := ensure(e.a), ensure(e.b)
		if ra == rb {
			comps[ra].edges = append(comps[ra].edges, e)
			addAdj(e.a, e.b)
			if e.direct != nil {
				directByPair[[2]string{e.a, e.b}] = *e.direct
			}
			continue
		}
		conflict := false
		for node := range comps[rb].byNode {
			if _, exists := comps[ra].byNode[node]; exists {
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		for node, member := range comps[rb].byNode {
			comps[ra].byNode[node] = member
		}
		comps[ra].edges = append(comps[ra].edges, comps[rb].edges...)
		comps[ra].edges = append(comps[ra].edges, e)
		comps[rb].parent = ra
		addAdj(e.a, e.b)
		if e.direct != nil {
			directByPair[[2]string{e.a, e.b}] = *e.direct
		}
	}

	seenRoots := map[string]bool{}
	var roots []string
	for u := range comps {
		r := ensure(u)
		if !seenRoots[r] {
			seenRoots[r] = true
			roots = append(roots, r)
		}
	}
	slices.Sort(roots)

	for _, r := range roots {
		c := comps[r]
		here := c.byNode[s.self]
		if here == "" || len(c.byNode) < 2 {
			continue
		}
		for node, member := range c.byNode {
			out.memberAt[[2]string{here, node}] = member
		}
		var best verifiedBindEdge
		hasBest := false
		for _, e := range c.edges {
			if !hasBest || e.looksAt >= best.looksAt {
				best = e
				hasBest = true
			}
		}
		nameNode := best.nameNode
		if c.byNode[nameNode] == "" {
			nameNode = s.self
		}
		faceNode := best.faceNode
		if c.byNode[faceNode] == "" {
			faceNode = s.self
		}
		looksAt := best.looksAt

		// BFS from here for direct rows and shortest-path intermediate node (Via).
		dist := map[string]int{here: 0}
		firstHop := map[string]string{}
		q := []string{here}
		for len(q) > 0 {
			u := q[0]
			q = q[1:]
			for _, v := range adj[u] {
				if _, visited := dist[v]; visited {
					continue
				}
				dist[v] = dist[u] + 1
				if u == here {
					firstHop[v] = v
				} else {
					firstHop[v] = firstHop[u]
				}
				q = append(q, v)
			}
		}

		members := make([]string, 0, len(c.byNode))
		for _, m := range c.byNode {
			members = append(members, m)
		}
		slices.Sort(members)
		if out.pairs == nil {
			out.pairs = map[string][]string{}
		}
		for _, m := range members {
			others := make([]string, 0, len(members)-1)
			for _, o := range members {
				if o != m {
					others = append(others, o)
				}
			}
			out.pairs[m] = others
		}

		// Preserve direct rows' At order first, then indirect members sorted by peer/there.
		var compBinds []store.Bind
		for _, b := range rows {
			if b.State != store.BindBound || b.Here != here || c.byNode[b.Peer] != b.There {
				continue
			}
			b.NameNode = nameNode
			b.FaceNode = faceNode
			b.LooksAt = looksAt
			b.Via = ""
			compBinds = append(compBinds, b)
		}
		for _, m := range members {
			if m == here || dist[m] <= 1 {
				continue
			}
			if _, direct := directByPair[[2]string{here, m}]; direct {
				continue
			}
			peer := ident.Node(m)
			viaNode := ident.Node(firstHop[m])
			compBinds = append(compBinds, store.Bind{
				Here:     here,
				Peer:     peer,
				There:    m,
				State:    store.BindBound,
				Via:      s.nodeName(viaNode),
				NameNode: nameNode,
				FaceNode: faceNode,
				LooksAt:  looksAt,
			})
		}
		for _, b := range compBinds {
			out.all = append(out.all, b)
			out.byMember[b.There] = b
			if _, had := out.byMember[b.Here]; !had {
				out.byMember[b.Here] = b
			}
		}
	}
	return out
}

// boundAll is every effective bound pair here (direct and doubly-attested indirect).
func (s *Server) boundAll() []store.Bind {
	return s.boundGraph().all
}

// boundOf is the effective bound pair id (a whole ID) is one of.
func (s *Server) boundOf(id string) (store.Bind, bool) {
	if id == "" {
		return store.Bind{}, false
	}
	b, ok := s.boundGraph().byMember[id]
	return b, ok
}

// effectiveBindRow is the effective bound pair of here (a login of this node) with peer.
func (s *Server) effectiveBindRow(here, peer string) (store.Bind, bool) {
	for _, b := range s.boundAll() {
		if b.Here == here && b.Peer == peer {
			return b, true
		}
	}
	return store.Bind{}, false
}

// Person is who (session.Options.Person): the login here of a person bound to one, the Master's for
// the host itself, a login here without its node, as callerOwnerID gives them.
func (s *Server) Person(who string) string {
	if s == nil {
		return who
	}
	if b, ok := s.boundOf(who); ok && b.Here != "" {
		who = b.Here
	}
	if who == gate.HostID {
		return s.hostMasterLogin()
	}
	if node, login, ok := ident.Login(who); ok && node == s.self {
		return login
	}
	return who
}

// boundPairs are the bound sets' logins, each to the others of its set: a set of people
// (a wake list, approvers) naming one names the others too (deliver.Paired).
func (s *Server) boundPairs() map[string][]string {
	return s.boundGraph().pairs
}

// oneID is the ID person id is one by here: a bound set's login here, else id itself.
func (s *Server) oneID(id string) string {
	if b, ok := s.boundOf(id); ok {
		return b.Here
	}
	return id
}

// samePerson: a and b are one person here (the same ID, or in the same bound set).
func (s *Server) samePerson(a, b string) bool {
	return a == b || a != "" && b != "" && s.oneID(a) == s.oneID(b)
}

// isOrigin: c is the person o (a turn's origin) is, by the same login or another of its bound set.
func (s *Server) isOrigin(o gate.Identity, c caller) bool {
	return o.App == c.App && o.Login == c.Login || o.Login != "" && c.Login != "" && s.samePerson(o.ID(), c.ID())
}

// pairShown gives l, a login listed, its bound set's name and face, its own beside, and another
// Iridium's the login here it is bound to; one of no pair stays as it is.
func (s *Server) pairShown(l *api.Login) {
	b, ok := s.boundOf(l.App + "/" + l.ID)
	if !ok {
		return
	}
	l.OwnName, l.OwnAvatar = l.Name, l.Avatar
	l.Name, l.Avatar = s.bindShown(b)
	if l.App != s.self {
		l.Bound = b.Here
	}
}

// bindShown is what pair b shows: the chosen node's login's name and face across b.Here's bound set.
func (s *Server) bindShown(b store.Bind) (name, avatar string) {
	g := s.boundGraph()
	nameID := g.memberAt[[2]string{b.Here, b.NameNode}]
	if nameID == "" {
		if b.NameNode == b.Peer {
			nameID = b.There
		} else {
			nameID = b.Here
		}
	}
	faceID := g.memberAt[[2]string{b.Here, b.FaceNode}]
	if faceID == "" {
		if b.FaceNode == b.Peer {
			faceID = b.There
		} else {
			faceID = b.Here
		}
	}
	n, _ := s.ownProfile(nameID)
	f, _ := s.ownProfile(faceID)
	_, login, _ := ident.Login(nameID)
	return cmp.Or(n.Name, login), f.Avatar
}

// personProfile is person id's name and face here: a bound set's as it chose (bindShown).
func (s *Server) personProfile(id string) (api.Profile, bool) {
	p, ok := s.ownProfile(id)
	if b, bound := s.boundOf(id); bound {
		p.Name, p.Avatar = s.bindShown(b)
		p.Kind = api.CardKindPerson
		return p, true
	}
	return p, ok
}

// serveProfile wraps gate.ServeProfile / ServeProfileOf so a bound person editing their own name or
// face on this node automatically makes this node the bound set's chosen name/face source and syncs it.
func (s *Server) serveProfile(w http.ResponseWriter, r *http.Request, id string, of bool) {
	c := callerOf(r)
	target := cmp.Or(id, c.Endpoint())
	was, had := s.gate().Endpoint(target)
	if of {
		s.gate().ServeProfileOf(w, r, id)
	} else {
		s.gate().ServeProfile(w, r, id)
	}
	now, ok := s.gate().Endpoint(target)
	if !had || !ok || now.Kind != gate.KindPanel {
		return
	}
	nameChanged := now.Name != was.Name
	faceChanged := now.Avatar != was.Avatar
	if nameChanged || faceChanged {
		s.personProfileEdited(s.personID(now.ID), nameChanged, faceChanged)
	}
}

func (s *Server) nextLooksAt(here string) int64 {
	var cur int64
	if b, ok := s.boundOf(here); ok {
		cur = b.LooksAt
	}
	return max(time.Now().UnixMilli(), cur+1)
}

func (s *Server) personProfileEdited(here string, nameChanged, faceChanged bool) {
	if b, bound := s.boundOf(here); bound {
		nameNode, faceNode := cmp.Or(b.NameNode, s.self), cmp.Or(b.FaceNode, s.self)
		if nameChanged {
			nameNode = s.self
		}
		if faceChanged {
			faceNode = s.self
		}
		looksAt := s.nextLooksAt(here)
		_, _ = s.st.SetPersonLooks(here, nameNode, faceNode, looksAt)
		for _, row := range s.bindRows() {
			if row.Here != here || row.State != store.BindBound {
				continue
			}
			if (nameNode == s.self || nameNode == row.Peer) && (faceNode == s.self || faceNode == row.Peer) {
				_, from, _ := ident.Login(row.Here)
				_, to, _ := ident.Login(row.There)
				peer, hub := row.Peer, row.GitHubNode
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					_ = s.tellPeer(ctx, caller{}, peer, api.PeerBind{Op: "looks", From: from, To: to, NameNode: nameNode, FaceNode: faceNode, GitHubNode: hub})
				}()
			}
		}
		s.edgesSoon()
	}
	s.publishBinds()
	s.cardsChanged(faceChanged)
	s.terminalsChanged()
}

// hostGrantOf is what the host gives who (a whole ID) by itself: whether it is the Master, its grant.
func (s *Server) hostGrantOf(who string) (bool, store.Access) {
	m, err := s.st.AccessList(store.Host)
	if err != nil {
		return false, store.Access{}
	}
	if m.Master != "" && who == m.Master {
		return true, fullAccess
	}
	if a, ok := m.Users[who]; ok {
		return false, a
	}
	if node, login, ok := ident.Login(who); ok && node == s.self && ident.IsPerson(who) && s.gate() != nil {
		if e, ok := s.gate().Find(login); ok && e.Kind == gate.KindPanel {
			return false, hostDefault
		}
	}
	return false, store.Access{}
}

// linkRow is what link l's roster gives who by itself (its row, else its node's 默认权限 wildcard row
// where wildcard, capped by l's 开放范围).
func (s *Server) linkRow(l serverlink.Link, who string, wildcard bool) store.Access {
	m, err := s.st.AccessList("link:" + l.ID)
	if err != nil {
		return store.Access{}
	}
	if a, ok := m.Users[who]; ok {
		return a
	}
	if wildcard {
		return m.Users[ident.People(l.App)]
	}
	return store.Access{}
}

// boundHost is the host's grant to the login here of a bound set, raised to what this node's
// Links to the other nodes give the logins there, as the host has it (access.ToHost: the groups the
// Link shares, never admin or bash).
func (s *Server) boundHost(who string, a store.Access) store.Access {
	if who == "" {
		return a
	}
	cur := api.MachineGrant(a)
	for _, b := range s.boundAll() {
		if b.Here != who {
			continue
		}
		l, ok := s.linkOfWhose(b.Peer)
		if !ok || !l.On || l.App != b.Peer {
			continue
		}
		cur = access.Higher(cur, s.linkAsHost(l, b.There))
	}
	return store.Access(cur)
}

// linkAsHost is what link l's roster gives who, as the host has it (access.ToHost).
func (s *Server) linkAsHost(l serverlink.Link, who string) api.MachineGrant {
	return access.ToHost(api.MachineGrant(s.linkRow(l, who, true)), l.Declined)
}

// boundLink is link l's grant to the login there of a bound set, raised to the host's to the
// login here (the Master's as Member).
func (s *Server) boundLink(l serverlink.Link, who string, a store.Access) store.Access {
	b, ok := s.boundOf(who)
	if !ok || b.There != who || b.Peer != l.App {
		return a
	}
	master, h := s.hostGrantOf(b.Here)
	return store.Access(access.Higher(api.MachineGrant(a), access.FromHost(master, api.MachineGrant(h))))
}

// bindChanges is how binding here (this node's login) and there changes their tiers on this
// node's machines: the host's to here, this node's Link's to there.
func (s *Server) bindChanges(here, there string) []api.BindChange {
	var out []api.BindChange
	peer := ident.Node(there)
	l, linked := s.linkOfWhose(peer)
	linked = linked && l.On && l.App == peer
	var row store.Access
	if linked {
		row = s.linkRow(l, there, true)
	}
	master, h := s.hostGrantOf(here)
	node := s.ownName()
	if !master && linked {
		after := access.Higher(api.MachineGrant(h), s.linkAsHost(l, there))
		if from, to := access.Tier(false, api.MachineGrant(h)), access.Tier(false, after); from != to {
			out = append(out, api.BindChange{Node: node, Who: s.loginName(here), From: from, To: to})
		}
	}
	if linked {
		after := access.Higher(api.MachineGrant(row), access.FromHost(master, api.MachineGrant(h)))
		if from, to := access.Tier(false, api.MachineGrant(row)), access.Tier(false, after); from != to {
			out = append(out, api.BindChange{Node: node, Who: s.loginName(there), From: from, To: to})
		}
	}
	return out
}

// loginName is a login's own name here (not a pair's).
func (s *Server) loginName(id string) string {
	p, _ := s.ownProfile(id)
	_, login, _ := ident.Login(id)
	return cmp.Or(p.Name, login)
}

// bindView is pair b as the page has it.
func (s *Server) bindView(b store.Bind) api.Bind {
	hp, _ := s.ownProfile(b.Here)
	tp, _ := s.ownProfile(b.There)
	name, avatar := s.bindShown(b)
	return api.Bind{
		Here:        b.Here,
		There:       b.There,
		Peer:        b.Peer,
		PeerName:    s.nodeName(b.Peer),
		State:       api.BindState(b.State),
		Via:         b.Via,
		NameNode:    b.NameNode,
		FaceNode:    b.FaceNode,
		GitHubNode:  b.GitHubNode,
		LooksAt:     b.LooksAt,
		Name:        name,
		Avatar:      avatar,
		HereName:    s.loginName(b.Here),
		ThereName:   s.loginName(b.There),
		HereAvatar:  hp.Avatar,
		ThereAvatar: tp.Avatar,
	}
}

// publishBinds carries the pairs (effective bound ones and direct sent ones; asked ones are needs),
// and tells what shows or grants by them: the needs, the lists, the Links' rosters.
func (s *Server) publishBinds() {
	out := api.Binds{Binds: []api.Bind{}}
	for _, b := range s.boundAll() {
		out.Binds = append(out.Binds, s.bindView(b))
	}
	for _, b := range s.bindRows() {
		if b.State == store.BindSent {
			out.Binds = append(out.Binds, s.bindView(b))
		}
	}
	s.hub.Set(bindsKey, out)
	if s.asks != nil {
		s.asks.poke()
	}
}

// topologyChanged refreshes grants, rosters, cards and views when peer-attested bound edges change.
func (s *Server) topologyChanged() {
	s.publishBinds()
	s.pairPlacesSoon()
	s.publishAllLinkAccess()
	s.accessUpdated(store.Host, "")
	s.membersChanged()
	s.cardsChanged(true)
	s.listSoon()
}

// bindsChanged: pair here–there was made, changed or ended: its grants, its peer attestations and what shows it.
func (s *Server) bindsChanged(here, there string) {
	s.publishBinds()
	s.edgesSoon()
	s.pairPlacesSoon()
	if s.links != nil {
		if l, ok := s.linkOfWhose(ident.Node(there)); ok {
			s.accessUpdated("link:"+l.ID, there)
		}
		s.publishAllLinkAccess()
	}
	s.accessUpdated(store.Host, here)
	for _, app := range s.nodeApps() {
		s.invalidateRemoteViews(app, nil)
	}
	s.refreshAllTurnHolders()
	s.hub.Set("channels", s.channelsSeq.Add(1))
	s.publishNodeRows()
	s.membersChanged()
	s.cardsChanged(true)
	s.listSoon()
}

// localBindEdges are this node's direct BindBound pairs, carrying their bound set's winning looks
// and this login's own name and face so linked peers can verify edges and fetch faces.
func (s *Server) localBindEdges() []api.BindEdge {
	g := s.boundGraph()
	var out []api.BindEdge
	for _, b := range s.bindRows() {
		if b.State != store.BindBound {
			continue
		}
		nameNode, faceNode, looksAt := b.NameNode, b.FaceNode, cmp.Or(b.LooksAt, b.At)
		if eff, ok := g.byMember[b.Here]; ok {
			nameNode, faceNode, looksAt = eff.NameNode, eff.FaceNode, eff.LooksAt
		}
		hp, _ := s.ownProfile(b.Here)
		out = append(out, api.BindEdge{
			Here:       b.Here,
			There:      b.There,
			Name:       s.loginName(b.Here),
			Avatar:     hp.Avatar,
			NameNode:   nameNode,
			FaceNode:   faceNode,
			GitHubNode: b.GitHubNode,
			LooksAt:    looksAt,
		})
	}
	return out
}

// linkedPeerApps are every Iridium app registered here.
func (s *Server) linkedPeerApps() []string {
	if s.g == nil {
		return nil
	}
	var peers []string
	for _, e := range s.gate().Access().Endpoints {
		if e.ID != s.self && isNode(e) {
			peers = append(peers, e.ID)
		}
	}
	return peers
}

// tellEdges sends this node's direct bound edges to every connected linked peer. Older peers that
// do not recognize Op "edges" (< 500) or offline peers are skipped silently.
func (s *Server) tellEdges(ctx context.Context) {
	if s.linkc == nil || s.closed.Load() {
		return
	}
	peers := s.linkedPeerApps()
	if len(peers) == 0 {
		return
	}
	msg := api.PeerBind{Op: "edges", Edges: s.localBindEdges()}
	var wg sync.WaitGroup
	for _, peer := range peers {
		id, ok := s.linkc.Of(peer)
		if !ok || !s.linkc.Online(id) {
			continue
		}
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			err := s.tellPeer(pctx, caller{}, p, msg)
			var na *nodeAnswer
			if err != nil && !notReached(err) && !(errors.As(err, &na) && na.status < 500) && !s.closed.Load() {
				s.logf("server: edges to %s: %v", p, err)
			}
		}(peer)
	}
	wg.Wait()
}

// edgesSoon broadcasts this node's direct bound edges to connected peers off the caller's goroutine,
// coalescing concurrent triggers into one follow-up pass.
func (s *Server) edgesSoon() {
	if s.linkc == nil || s.closed.Load() {
		return
	}
	s.edges.mu.Lock()
	if s.edges.busy {
		s.edges.again = true
		s.edges.mu.Unlock()
		return
	}
	s.edges.busy = true
	s.edges.mu.Unlock()
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			s.tellEdges(ctx)
			cancel()
			s.edges.mu.Lock()
			if !s.edges.again || s.closed.Load() {
				s.edges.busy = false
				s.edges.again = false
				s.edges.mu.Unlock()
				return
			}
			s.edges.again = false
			s.edges.mu.Unlock()
		}
	}()
}

// bindsFor is the carried pairs as c sees them: the bound ones, and its own sent one.
func (s *Server) bindsFor(c caller, v []byte) []byte {
	var in api.Binds
	if json.Unmarshal(v, &in) != nil {
		return v
	}
	out := api.Binds{Binds: []api.Bind{}}
	for _, b := range in.Binds {
		if b.State == api.BindBound || c.Web() && b.Here == c.ID() {
			out.Binds = append(out.Binds, b)
		}
	}
	raw, _ := json.Marshal(out)
	return raw
}

// bindNeeds are the asks kept here, each a link_bind need of the login asked.
func (s *Server) bindNeeds() []api.Need {
	var out []api.Need
	for _, b := range s.bindRows() {
		if b.State != store.BindAsked {
			continue
		}
		var ask api.PeerBind
		_ = json.Unmarshal([]byte(b.Ask), &ask)
		hp, _ := s.ownProfile(b.Here)
		tp, _ := s.ownProfile(b.There)
		master, h := s.hostGrantOf(b.Here)
		_, login, _ := ident.Login(b.Here)
		name := cmp.Or(tp.Name, ask.Name, ask.From)
		bn := &api.BindNeed{There: b.There, Name: name, Avatar: tp.Avatar, Node: s.nodeName(b.Peer), Tier: ask.Tier,
			Here: b.Here, HereName: s.loginName(b.Here), HereAvatar: hp.Avatar, HereNode: s.ownName(), HereTier: access.Tier(master, api.MachineGrant(h))}
		// The asking node names the login here as it knows it: by its ID where it has not seen it
		// (loginName); here, by its name.
		theirs := slices.Clone(ask.Changes)
		for i, x := range theirs {
			if x.Who == login {
				theirs[i].Who = s.loginName(b.Here)
			}
		}
		bn.Changes = append(s.bindChanges(b.Here, b.There), theirs...)
		if bn.Changes == nil {
			bn.Changes = []api.BindChange{}
		}
		out = append(out, api.Need{ID: "bind:" + strings.Replace(b.There, "/", ":", 1), Kind: api.NeedLinkBind, Name: name, Asker: b.There, Login: login, CreatedAt: b.At, Bind: bn})
	}
	return out
}

// bindRow is the direct stored row of here (this node's login) with there's node.
func (s *Server) bindRow(here, peer string) (store.Bind, bool) {
	for _, b := range s.bindRows() {
		if b.Here == here && b.Peer == peer {
			return b, true
		}
	}
	return store.Bind{}, false
}

// tellPeer tells the node of a pair op, as c's login there where c is a person here.
func (s *Server) tellPeer(ctx context.Context, c caller, peer string, m api.PeerBind) error {
	if s.linkc == nil {
		return s.nodeDown(peer)
	}
	id, ok := s.linkc.Of(peer)
	if !ok || !s.linkc.Online(id) {
		return s.nodeDown(peer)
	}
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bindPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	var as *serverlink.Login
	if c.Web() {
		l := s.linkLogin(c, peer)
		as = &l
	}
	resp, err := s.linkc.Send(ctx, id, as, req)
	if errors.Is(err, serverlink.ErrOffline) {
		return s.nodeDown(peer)
	}
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return &nodeAnswer{status: resp.StatusCode, body: raw}
	}
	return nil
}

// bindFault answers err of a pair's change.
func (s *Server) bindFault(w http.ResponseWriter, r *http.Request, err error) {
	var na *nodeAnswer
	switch {
	case placeError(w, err):
	case errors.Is(err, store.ErrBound):
		refuse(w, fault.Bound, "bound already")
	case errors.As(err, &na):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(na.status)
		_, _ = w.Write(na.body)
	default:
		s.error(w, r, err)
	}
}

// bindAsk is POST internal/binds: the caller, a person here, asks a login of a linked node to be
// it there.
func (s *Server) bindAsk(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	var req api.NewBind
	if !webPerson(c) {
		s.forbid(w, r, &access.Denied{What: "binding an account", Need: access.NeedPerson, Rule: "a person of this Iridium binds their own login"})
		return
	}
	if !readJSON(w, r, &req) {
		return
	}
	peer, login, ok := ident.Login(req.There)
	if !ok || peer == s.self || !ident.IsPerson(req.There) {
		refuse(w, fault.BadThere, "not a person of a linked node")
		return
	}
	if info, ok := s.gate().Endpoint(peer); !ok || !isNode(info) {
		refuse(w, fault.BadThere, "not a person of a linked node")
		return
	}
	here := c.ID()
	if b, ok := s.bindRow(here, peer); ok && b.State == store.BindBound {
		bindFaultConflict(w)
		return
	}
	// What ended here and is not told there yet goes first: an ask in its place would forget it.
	if err := s.tellDrops(r.Context(), peer); err != nil {
		s.bindFault(w, r, err)
		return
	}
	if b, ok := s.bindRow(here, peer); ok && b.State == store.BindSent && b.There != req.There {
		_, old, _ := ident.Login(b.There)
		if err := s.tellPeer(r.Context(), c, peer, api.PeerBind{Op: "drop", From: c.Login, To: old}); err != nil {
			s.bindFault(w, r, err)
			return
		}
	}
	master, h := s.hostGrantOf(here)
	m := api.PeerBind{Op: "ask", From: c.Login, To: login, Name: s.loginName(here), Tier: access.Tier(master, api.MachineGrant(h)),
		Changes: s.bindChanges(here, req.There)}
	if err := s.tellPeer(r.Context(), c, peer, m); err != nil {
		s.bindFault(w, r, err)
		return
	}
	nameNode, faceNode := s.self, s.self
	var looksAt int64
	if cur, bound := s.boundOf(here); bound {
		nameNode, faceNode, looksAt = cmp.Or(cur.NameNode, s.self), cmp.Or(cur.FaceNode, s.self), cur.LooksAt
	}
	if err := s.st.PutBind(store.Bind{Here: here, Peer: peer, There: req.There, State: store.BindSent, NameNode: nameNode, FaceNode: faceNode, LooksAt: looksAt}); err != nil {
		s.bindFault(w, r, err)
		return
	}
	s.logf("server: %s asked %s to be bound", here, req.There)
	s.publishBinds()
	reply(w, http.StatusOK, api.Binds{Binds: []api.Bind{}})
}

func bindFaultConflict(w http.ResponseWriter) {
	refuse(w, fault.Bound, "bound already")
}

// bindDrop is DELETE internal/binds?there=: the caller's direct pair with there unbound (or its ask
// taken back), on both nodes.
func (s *Server) bindDrop(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !webPerson(c) {
		s.forbid(w, r, &access.Denied{What: "unbinding an account", Need: access.NeedPerson, Rule: "a person of this Iridium unbinds their own login"})
		return
	}
	there := r.URL.Query().Get("there")
	peer, _, _ := ident.Login(there)
	b, ok := s.bindRow(c.ID(), peer)
	if !ok || b.There != there || b.State == store.BindAsked {
		refuse(w, fault.NoSuchBind, "no such pair")
		return
	}
	if err := s.unbind(b); err != nil {
		s.error(w, r, err)
		return
	}
	s.logf("server: %s and %s unbound", b.Here, b.There)
	w.WriteHeader(http.StatusNoContent)
}

// unbind ends pair (or ask) b here at once; the other node is told now where it is reached, else
// as it next is (a BindDrop row till then: tellDrops).
func (s *Server) unbind(b store.Bind) error {
	if err := s.st.EndBind(b.Here, b.There); err != nil {
		return err
	}
	s.bindsChanged(b.Here, b.There)
	s.dropsSoon()
	return nil
}

// tellDrops tells peer ("" each one reached) of each pair ended here (BindDrop), forgetting each
// it took. A peer not reached: why (nodeDown), the rest kept for later.
func (s *Server) tellDrops(ctx context.Context, peer string) error {
	var offline error
	for _, b := range s.bindRows() {
		if b.State != store.BindDrop || peer != "" && b.Peer != peer {
			continue
		}
		_, from, _ := ident.Login(b.Here)
		_, to, _ := ident.Login(b.There)
		err := s.tellPeer(ctx, caller{}, b.Peer, api.PeerBind{Op: "drop", From: from, To: to})
		var na *nodeAnswer
		if err != nil && !(errors.As(err, &na) && na.status < 500) {
			offline = cmp.Or(offline, err)
			continue
		}
		if _, err := s.st.DropBind(b.Here, b.There); err != nil {
			return err
		}
	}
	return offline
}

// dropsSoon tells the pairs ended here to the nodes reached, off the caller's goroutine: as a
// pair ends, and as a Link's connection comes up (links.go OnChange). One run at a time; asked
// meanwhile, once more.
func (s *Server) dropsSoon() {
	if !slices.ContainsFunc(s.bindRows(), func(b store.Bind) bool { return b.State == store.BindDrop }) {
		return
	}
	s.drops.mu.Lock()
	if s.drops.busy {
		s.drops.again = true
		s.drops.mu.Unlock()
		return
	}
	s.drops.busy = true
	s.drops.mu.Unlock()
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			_ = s.tellDrops(ctx, "")
			cancel()
			s.drops.mu.Lock()
			if !s.drops.again {
				s.drops.busy = false
				s.drops.mu.Unlock()
				return
			}
			s.drops.again = false
			s.drops.mu.Unlock()
		}
	}()
}

// dropBinds ends the pairs of who: a login of this node (told to the other nodes as they are
// reached), or a linked node's app (its Link gone: nothing to tell).
func (s *Server) dropBinds(who string) {
	changed := false
	if s.st != nil && !strings.Contains(who, "/") && who != "" && who != s.self {
		if dropped, err := s.st.DropPeerBinds(who); err != nil {
			s.logf("server: dropping peer binds of %s: %v", who, err)
		} else if dropped {
			changed = true
		}
	}
	for _, b := range s.bindRows() {
		switch {
		case b.Here == who && b.State != store.BindDrop:
			if err := s.st.EndBind(b.Here, b.There); err != nil {
				s.logf("server: unbinding %s: %v", who, err)
			}
		case b.Peer == who:
			if _, err := s.st.DropBind(b.Here, b.There); err != nil {
				s.logf("server: unbinding %s: %v", who, err)
			}
		default:
			continue
		}
		changed = true
	}
	if changed {
		s.logf("server: the pairs of %s ended", who)
		s.publishBinds()
		s.edgesSoon()
		s.membersChanged()
		s.cardsChanged(true)
		s.dropsSoon()
	}
}

// theirChannel is channel ch (this node's, or "<peer>/<id>" one of peer's) as peer keys it: ""
// one of a third node's.
func (s *Server) theirChannel(ch, peer string) string {
	if app, id, remote := s.remoteID(ch); remote {
		if app == peer {
			return id
		}
		return ""
	}
	return s.self + "/" + ch
}

// tellPair tells the other logins of reader's bound set m (at, read) of channel ch, off the caller's
// way: what names or is read by one of the set here, the others' mark there.
func (s *Server) tellPair(reader, ch string, m api.PeerBind) {
	if reader == "" {
		return
	}
	for _, b := range s.boundAll() {
		if b.Here != reader {
			continue
		}
		msg := m
		if msg.Channel = s.theirChannel(ch, b.Peer); msg.Channel == "" {
			continue
		}
		_, msg.From, _ = ident.Login(b.Here)
		_, msg.To, _ = ident.Login(b.There)
		peer, there := b.Peer, b.There
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := s.tellPeer(ctx, caller{}, peer, msg); err != nil && !notReached(err) {
				s.logf("server: %s of %s on %s: %v", msg.Op, there, ch, err)
			}
		}()
	}
}

// placesChanged: computer id here came, went, was renamed, given to another login or removed: its
// owner's bound set and the people of other Iridiums on its roster are told (tellPlaces), so that a turn
// there lists it as it is (pairComputers).
func (s *Server) placesChanged(id string) {
	a, err := s.st.AccessList(id)
	if err != nil {
		s.logf("server: %s's roster: %v", id, err)
		return
	}
	s.rosterPlacesChanged(a)
}

// rosterPlacesChanged is placesChanged of the computer whose roster is, or was, a.
func (s *Server) rosterPlacesChanged(a store.MachineAccess) {
	who := map[string]bool{}
	for u := range a.Users {
		who[u] = true
	}
	for _, b := range s.boundAll() {
		if b.Here == a.Master {
			who[b.There] = true
		}
	}
	for u := range who {
		s.tellPlaces(u)
	}
}

// tellPlacesAt tells the people of Iridium app on the rosters of the computers here, as it connects:
// what changed while it was away.
func (s *Server) tellPlacesAt(app string) {
	who := map[string]bool{}
	for _, e := range s.gate().Access().Endpoints {
		if !s.isComputer(e) {
			continue
		}
		a, err := s.st.AccessList(e.ID)
		if err != nil {
			s.logf("server: %s's roster: %v", e.ID, err)
			return
		}
		for u := range a.Users {
			if ident.Node(u) == app {
				who[u] = true
			}
		}
	}
	for u := range who {
		s.tellPlaces(u)
	}
}

// tellPlaces tells the Iridium of who, a person of another one, to read again the computers here that
// are theirs to use (op places), off the caller's way. Not one of this node's: nothing. One not
// connected is told as it connects (tellPlacesAt).
func (s *Server) tellPlaces(who string) {
	peer, to, ok := ident.Login(who)
	if !ok || peer == s.self || !s.isNodeApp(peer) {
		return
	}
	m := api.PeerBind{Op: "places", From: s.self, To: to}
	if b, ok := s.boundOf(who); ok {
		_, m.From, _ = ident.Login(b.Here)
	}
	go func() {
		err := s.tellPeer(context.Background(), caller{}, peer, m)
		var no *nodeAnswer // an older one takes it of a pair alone, or the login is gone there
		if err != nil && !notReached(err) && !errors.As(err, &no) && !s.closed.Load() {
			s.logf("server: places of %s: %v", who, err)
		}
	}()
}

// linkedComputers combines the active holders' computers at other Iridiums (pairComputers) without
// a network request at the start of a turn.
func (s *Server) linkedComputers(c caller) []assemble.Computer {
	hs, _ := s.holders(c)
	var out []assemble.Computer
	for _, h := range hs {
		id := h.Identity
		if !id.Web() && !id.Limited {
			if b, ok := s.boundOf(id.ID()); ok {
				_, login, _ := ident.Login(b.Here)
				id = s.webWho(login, "")
			}
		}
		if !id.Web() {
			continue
		}
		out = append(out, s.pairComputers(id)...)
	}
	slices.SortFunc(out, func(a, b assemble.Computer) int { return cmp.Compare(a.Name, b.Name) })
	return slices.CompactFunc(out, func(a, b assemble.Computer) bool { return a.Name == b.Name })
}

// pairComputers are the computers at other nodes o, a person here, may use as their bound set there
// or as one on a computer's roster, each by its place there, as last read (pairPlaces): no network
// at a turn's start. ir sh, files and terminals at them go there as o (linkLogin), whose they are
// there (can).
func (s *Server) pairComputers(o gate.Identity) []assemble.Computer {
	who := o.ID()
	s.pairPCs.mu.Lock()
	var groups []pairPlacesOf
	for k, v := range s.pairPCs.of {
		if k[0] == who {
			groups = append(groups, v)
		}
	}
	s.pairPCs.mu.Unlock()
	if len(groups) == 0 {
		return nil
	}
	s.pairPlacesSoon() // read again for the next turn, not waited on
	var out []assemble.Computer
	for _, k := range groups {
		online := s.nodeOnline(k.Peer)
		for _, x := range k.Computers {
			// By the name the other node has here: a place in this node's own turns (placeRef).
			out = append(out, assemble.Computer{Name: place.At(x.Name, s.nodeName(k.Peer)), OS: x.OS, Offline: x.Offline || !online})
		}
	}
	slices.SortFunc(out, func(a, b assemble.Computer) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// pairPlaces keeps, by (person here, peer node app ID), the computers at the other node that are the
// person's to use: of each bound account, and of each one the other node told of (op places: they are
// on a computer's roster there, bound or not). Read there as that node lists them to the login here
// (GET internal/apps, as callerComputers does; computersOf), in the background as a Link's
// connection, a pair or a computer there changes. One read at a time; asked meanwhile, once more.
// Kept across a restart (pairPlacesKey). One in it is no right by that: that node decides each use,
// and a Bot is given a pair's alone (botTarget).
type pairPlaces struct {
	mu          sync.Mutex
	of          map[[2]string]pairPlacesOf
	told        map[[2]string]bool // told of (op places), not read yet
	busy, again bool
}

type pairPlacesOf struct {
	Here      string // the person here
	Peer      string // the other node's app ID here
	Node      string // the other node's own name, a place there is written with
	Computers []api.CallComputer
}

const pairPlacesKey = "pair-places"

// loadPairPlaces takes up what was last read before a restart.
func (s *Server) loadPairPlaces() {
	raw := s.st.Kept(pairPlacesKey)
	if raw == "" {
		return
	}
	var kept []pairPlacesOf
	if err := json.Unmarshal([]byte(raw), &kept); err != nil {
		s.logf("server: %s: %v", pairPlacesKey, err)
		return
	}
	s.pairPCs.of = map[[2]string]pairPlacesOf{}
	for _, k := range kept {
		s.pairPCs.of[[2]string{k.Here, k.Peer}] = k
	}
}

// pairPlace is computer comp of c's person at Iridium node (its app ID here) as that one writes
// it, <comp>@<its own name> (as last read: pairPlaces); false: that one lists them no such computer.
func (s *Server) pairPlace(c caller, node, comp string) (string, bool) {
	who := c.ID()
	if !c.Web() || c.Login == "" {
		if id, ok := s.turnIdentity(c); ok && id.Node && id.Login != "" && !c.Limited {
			if b, bound := s.boundOf(ident.PersonOf(id.App, id.Login)); bound {
				who = b.Here
			} else {
				return "", false
			}
		} else {
			return "", false
		}
	}
	s.pairPCs.mu.Lock()
	k, ok := s.pairPCs.of[[2]string{who, node}]
	s.pairPCs.mu.Unlock()
	if !ok {
		return "", false
	}
	for _, x := range k.Computers {
		if gate.NameKey(x.Name) == gate.NameKey(comp) {
			return place.At(x.Name, k.Node), true
		}
	}
	return "", false
}

func (s *Server) pairPlacesSoon() {
	s.pairPCs.mu.Lock()
	if len(s.pairPCs.of) == 0 && len(s.pairPCs.told) == 0 && len(s.boundAll()) == 0 {
		s.pairPCs.mu.Unlock()
		return
	}
	if s.pairPCs.busy {
		s.pairPCs.again = true
		s.pairPCs.mu.Unlock()
		return
	}
	s.pairPCs.busy = true
	s.pairPCs.mu.Unlock()
	go func() {
		for {
			s.readPairPlaces()
			s.pairPCs.mu.Lock()
			if !s.pairPCs.again {
				s.pairPCs.busy = false
				s.pairPCs.mu.Unlock()
				return
			}
			s.pairPCs.again = false
			s.pairPCs.mu.Unlock()
		}
	}()
}

// readPairPlaces reads each one's computers there (pairPlaces); one not reached keeps what was read,
// one refused has none, both read again by the next. One that is no pair is forgotten where nothing
// there is theirs.
func (s *Server) readPairPlaces() {
	s.pairPCs.mu.Lock()
	was, keys := s.pairPCs.of, s.pairPCs.told
	s.pairPCs.told = nil
	s.pairPCs.mu.Unlock()
	if keys == nil {
		keys = map[[2]string]bool{}
	}
	for key := range was {
		keys[key] = true
	}
	bound := map[[2]string]bool{}
	for _, b := range s.boundAll() {
		key := [2]string{b.Here, b.Peer}
		keys[key], bound[key] = true, true
	}
	next := map[[2]string]pairPlacesOf{}
	for key := range keys {
		_, login, _ := ident.Login(key[0])
		k := pairPlacesOf{Here: key[0], Peer: key[1]}
		if e, ok := s.gate().Endpoint(login); !ok || e.Kind != gate.KindPanel || !s.isNodeApp(k.Peer) {
			continue // the login or the Link is gone
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		var apps api.Apps
		err := s.nodeGetSent(ctx, caller{Identity: s.webWho(login, s.loginName(k.Here))}, k.Peer, "/v1/internal/apps", &apps)
		cancel()
		if err != nil {
			var no *nodeAnswer
			if !errors.As(err, &no) || no.status != http.StatusUnauthorized && no.status != http.StatusForbidden {
				k.Node, k.Computers = was[key].Node, was[key].Computers
			}
			next[key] = k
			continue
		}
		k.Node, k.Computers = cmp.Or(apps.OwnName, s.nodeName(k.Peer)), computersOf(apps)
		if bound[key] || len(k.Computers) > 0 {
			next[key] = k
		}
	}
	s.pairPCs.mu.Lock()
	s.pairPCs.of = next
	s.pairPCs.mu.Unlock()
	kept := slices.SortedFunc(maps.Values(next), func(a, b pairPlacesOf) int {
		return cmp.Or(cmp.Compare(a.Here, b.Here), cmp.Compare(a.Peer, b.Peer))
	})
	raw, err := json.Marshal(kept)
	if s.closed.Load() {
		return
	}
	if err == nil && s.st.Kept(pairPlacesKey) != string(raw) {
		err = s.st.Keep(pairPlacesKey, string(raw))
	}
	if err != nil {
		s.logf("server: keeping %s: %v", pairPlacesKey, err)
	}
}

// bindDrops: what tells the pairs ended here (dropsSoon) or edges changed here (edgesSoon) runs one at a time.
type bindDrops struct {
	mu          sync.Mutex
	busy, again bool
}

// bindLooks is PUT internal/binds/looks: whose name and face the caller's bound set shows across all
// bound nodes, and whose GitHub account a direct pair acts by.
func (s *Server) bindLooks(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	var req api.BindLooks
	if !webPerson(c) {
		s.forbid(w, r, &access.Denied{What: "setting a bound pair's name and face", Need: access.NeedPerson, Rule: "a person of this Iridium sets their own pair's"})
		return
	}
	if !readJSON(w, r, &req) {
		return
	}
	here := c.ID()
	g := s.boundGraph()
	cur, bound := g.byMember[here]
	if !bound {
		refuse(w, fault.NoSuchBind, "no such pair")
		return
	}
	var target store.Bind
	if req.There != "" {
		t, ok := g.byMember[req.There]
		if !ok || t.Here != here || t.There != req.There {
			refuse(w, fault.NoSuchBind, "no such pair")
			return
		}
		target = t
	} else {
		target = cur
	}
	name := cmp.Or(req.NameNode, cur.NameNode, s.self)
	face := cmp.Or(req.FaceNode, cur.FaceNode, s.self)
	if g.memberAt[[2]string{here, name}] == "" || g.memberAt[[2]string{here, face}] == "" {
		refuse(w, fault.BadNode, "a node of the bound set only")
		return
	}

	var directRow store.Bind
	var hasDirect bool
	if req.There != "" {
		peer, _, _ := ident.Login(req.There)
		directRow, hasDirect = s.bindRow(here, peer)
		hasDirect = hasDirect && directRow.State == store.BindBound && directRow.There == req.There
	}
	if req.GitHubNode != "" {
		if !hasDirect || (req.GitHubNode != s.self && req.GitHubNode != directRow.Peer) {
			refuse(w, fault.BadNode, "a node of the pair only")
			return
		}
	}

	looksAt := max(time.Now().UnixMilli(), cur.LooksAt+1)

	// Direct pair whose looks stay within {self, peer}: notify peer synchronously so legacy peers and
	// 2-node callers see the update immediately on return.
	if hasDirect && (name == s.self || name == directRow.Peer) && (face == s.self || face == directRow.Peer) {
		_, login, _ := ident.Login(directRow.There)
		hub := cmp.Or(req.GitHubNode, directRow.GitHubNode)
		if err := s.tellPeer(r.Context(), c, directRow.Peer, api.PeerBind{Op: "looks", From: c.Login, To: login, NameNode: name, FaceNode: face, GitHubNode: hub}); err != nil {
			if req.There != "" {
				s.bindFault(w, r, err)
				return
			}
		}
	}

	if _, err := s.st.SetPersonLooks(here, name, face, looksAt); err != nil {
		s.error(w, r, err)
		return
	}
	if hasDirect && req.GitHubNode != "" {
		if _, err := s.st.SetBindLooks(directRow.Here, directRow.There, name, face, req.GitHubNode, looksAt); err != nil {
			s.error(w, r, err)
			return
		}
		target.GitHubNode = req.GitHubNode
	}

	// Push updated edges with LooksAt to connected peers right away so 3-node sets converge immediately.
	s.tellEdges(r.Context())
	s.bindsChanged(here, target.There)
	if updated, ok := s.effectiveBindRow(here, target.Peer); ok {
		reply(w, http.StatusOK, s.bindView(updated))
		return
	}
	target.NameNode, target.FaceNode, target.LooksAt = name, face, looksAt
	reply(w, http.StatusOK, s.bindView(target))
}

// pairGitHubs are the GitHub accounts of b's two logins, the other's asked at its node. One of an
// Iridium that does not tell it before they are bound (from before it could) is not known: none.
func (s *Server) pairGitHubs(ctx context.Context, b store.Bind) (api.BindGitHub, error) {
	var out api.BindGitHub
	g, _, ok, err := s.st.GitHubToken(b.Here)
	if err != nil {
		return out, err
	}
	if ok {
		out.Here = &api.GitHubBinding{Member: b.Here, Name: s.loginName(b.Here), Login: g.Login, ID: g.ID, Avatar: g.Avatar, At: g.At}
	}
	_, login, _ := ident.Login(b.There)
	p, ok, err := s.peerGitHubLookup(ctx, b.Peer, login, false)
	if errors.Is(err, errPeerNoGitHub) {
		return out, nil
	}
	if err != nil {
		return out, s.nodeDown(b.Peer)
	}
	if ok {
		out.There = &api.GitHubBinding{Member: b.There, Name: s.loginName(b.There), Login: p.Login, ID: p.ID, Avatar: p.Avatar, At: p.At, Node: s.nodeName(b.Peer)}
	}
	return out, nil
}

// bindGitHubs is GET internal/binds/github?there=.
func (s *Server) bindGitHubs(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	if !webPerson(c) {
		s.forbid(w, r, &access.Denied{What: "reading a bound pair's GitHub accounts", Need: access.NeedPerson, Rule: "a person of this Iridium reads their own pair's"})
		return
	}
	there := r.URL.Query().Get("there")
	peer, _, _ := ident.Login(there)
	b, ok := s.bindRow(c.ID(), peer)
	if !ok || b.There != there || b.State != store.BindAsked && b.State != store.BindBound {
		if eff, eok := s.effectiveBindRow(c.ID(), peer); eok && eff.There == there {
			b, ok = eff, true
		} else {
			refuse(w, fault.NoSuchBind, "no such pair")
			return
		}
	}
	out, err := s.pairGitHubs(r.Context(), b)
	if err != nil {
		s.bindFault(w, r, err)
		return
	}
	reply(w, http.StatusOK, out)
}

// answerBind answers the link_bind need id ("bind:<node>:<login>" of the login there) as c, the login asked.
func (s *Server) answerBind(w http.ResponseWriter, r *http.Request, c caller, id string, a api.NeedAnswer) {
	allow := a.Allow
	there := strings.Replace(strings.TrimPrefix(id, "bind:"), ":", "/", 1)
	peer, login, _ := ident.Login(there)
	b, ok := s.bindRow(c.ID(), peer)
	if !webPerson(c) || !ok || b.There != there || b.State != store.BindAsked {
		refuse(w, fault.NoSuchNeed, "no such need waiting")
		return
	}
	st := api.NeedState{ID: id, Kind: api.NeedLinkBind, Name: s.loginName(there), State: "denied"}
	op := "no"
	if allow {
		op = "yes"
		if b.GitHubNode = a.GitHubNode; b.GitHubNode != "" && b.GitHubNode != s.self && b.GitHubNode != peer {
			refuse(w, fault.BadNode, "a node of the pair only")
			return
		}
		if b.GitHubNode == "" {
			if g, err := s.pairGitHubs(r.Context(), b); err != nil {
				s.bindFault(w, r, err)
				return
			} else if g.Here != nil && g.There != nil && g.Here.ID != g.There.ID {
				refuse(w, fault.GitHubChoice, "@"+g.Here.Login+" here, @"+g.There.Login+" there: choose one (githubNode)")
				return
			}
		}
	}
	err := s.tellPeer(r.Context(), c, peer, api.PeerBind{Op: op, From: c.Login, To: login, GitHubNode: b.GitHubNode})
	switch {
	case allow && err != nil:
		st.State, st.Error = "failed", err.Error()
	case allow:
		b.State, b.Ask, b.At, b.LooksAt = store.BindBound, "", 0, 0
		// Keep an existing bound group's looks when joining a new branch into it.
		if cur, bound := s.boundOf(c.ID()); bound {
			b.NameNode, b.FaceNode, b.LooksAt = cur.NameNode, cur.FaceNode, cur.LooksAt
		}
		if err = s.st.PutBind(b); err != nil {
			st.State, st.Error = "failed", err.Error()
		} else {
			st.State = "allowed"
		}
	case err != nil:
		// Not told there: as it is next reached.
		err = s.st.EndBind(b.Here, b.There)
	default:
		_, err = s.st.DropBind(b.Here, b.There)
	}
	s.logf("server: %s answered %s's bind: %s", c.ID(), there, st.State)
	s.bindsChanged(b.Here, b.There)
	reply(w, http.StatusOK, api.NeedReply{NeedState: st})
}

// receivePeerEdges stores peer's attested direct bound edges, refreshes peer login names/faces, and
// advances local looks when a peer reports a newer LooksAt on a shared bound set.
func (s *Server) receivePeerEdges(peer string, incoming []api.BindEdge) error {
	var clean []store.PeerBind
	localAdvanced := false
	for _, e := range incoming {
		if ident.Node(e.Here) != peer || !ident.IsPerson(e.Here) || !ident.IsPerson(e.There) {
			continue
		}
		_, who, _ := ident.Login(e.Here)
		if e.Name != "" {
			s.keepUsageName(peer, who, e.Name)
		}
		s.keepCallerFace("", peer, who, e.Avatar)
		clean = append(clean, store.PeerBind{
			Peer:       peer,
			Here:       e.Here,
			There:      e.There,
			NameNode:   e.NameNode,
			FaceNode:   e.FaceNode,
			GitHubNode: e.GitHubNode,
			LooksAt:    e.LooksAt,
			Name:       e.Name,
		})
		if ident.Node(e.There) == s.self && e.LooksAt > 0 {
			if b, ok := s.bindRow(e.There, peer); ok && b.State == store.BindBound && b.There == e.Here && e.LooksAt > cmp.Or(b.LooksAt, b.At) {
				if _, err := s.st.SetPersonLooks(e.There, cmp.Or(e.NameNode, b.NameNode), cmp.Or(e.FaceNode, b.FaceNode), e.LooksAt); err == nil {
					localAdvanced = true
				}
			}
		}
	}
	changed, err := s.st.PutPeerBinds(peer, clean)
	if err != nil {
		return err
	}
	if changed || localAdvanced {
		s.topologyChanged()
		if localAdvanced {
			s.edgesSoon()
		}
	}
	return nil
}

// peerBind is POST internal/link/binds: a linked node tells this one of a pair (api.PeerBind).
func (s *Server) peerBind(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	info, ok := s.gate().Endpoint(c.App)
	if c.byAgent() || c.Host() || c.Web() || c.App == "" || c.App == s.self || !ok || !isNode(info) {
		s.forbid(w, r, errLinkToken)
		return
	}
	var m api.PeerBind
	if !readJSON(w, r, &m) {
		return
	}
	peer := c.App
	if m.Op == "edges" {
		if err := s.receivePeerEdges(peer, m.Edges); err != nil {
			s.bindFault(w, r, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
		return
	}
	there := ident.PersonOf(peer, m.From)
	here := s.personID(m.To)
	if !ident.IsPerson(there) || !ident.IsPerson(here) || strings.Contains(m.From+m.To, "/") {
		refuse(w, fault.BadLogin, "bad login")
		return
	}
	b, had := s.bindRow(here, peer)
	had = had && b.There == there
	var err error
	switch m.Op {
	case "ask":
		if _, found, e := s.st.Login(s.self, m.To); e != nil || !found {
			refuse(w, fault.NoSuchLogin.At(http.StatusNotFound), "no such person here")
			return
		}
		if m.Name != "" {
			s.keepUsageName(peer, m.From, m.Name)
		}
		raw, _ := json.Marshal(m)
		err = s.st.PutBind(store.Bind{Here: here, Peer: peer, There: there, State: store.BindAsked, NameNode: peer, FaceNode: peer, Ask: string(raw)})
	case "yes":
		if !had || b.State != store.BindSent {
			refuse(w, fault.NoSuchBind, "not asked")
			return
		}
		if m.GitHubNode != "" && m.GitHubNode != s.self && m.GitHubNode != peer {
			refuse(w, fault.BadNode, "a node of the pair only")
			return
		}
		b.State, b.At, b.GitHubNode = store.BindBound, 0, m.GitHubNode
		err = s.st.PutBind(b)
	case "no", "drop":
		if had {
			_, err = s.st.DropBind(here, there)
		}
	case "at", "read":
		eff, ok := s.effectiveBindRow(here, peer)
		if (!ok || eff.There != there) && (!had || b.State != store.BindBound) || m.Channel == "" || m.Seq <= 0 {
			refuse(w, fault.NoSuchBind, "not bound")
			return
		}
		if m.Op == "at" {
			err = s.st.AddChannelAt(m.Channel, here, m.Seq, m.Everyone)
		} else {
			_, err = s.st.ClearChannelAts(m.Channel, here, m.Seq)
		}
		if err == nil {
			s.atsChanged()
			reply(w, http.StatusOK, struct{}{})
			return
		}
	case "places":
		// The computers there that are To's to use changed: read again (pairPlaces), not waited on.
		if e, found := s.gate().Endpoint(m.To); !found || e.Kind != gate.KindPanel {
			refuse(w, fault.NoSuchLogin.At(http.StatusNotFound), "no such person here")
			return
		}
		s.pairPCs.mu.Lock()
		if s.pairPCs.told == nil {
			s.pairPCs.told = map[[2]string]bool{}
		}
		s.pairPCs.told[[2]string{here, peer}] = true
		s.pairPCs.mu.Unlock()
		s.pairPlacesSoon()
		reply(w, http.StatusOK, struct{}{})
		return
	case "looks":
		for _, n := range []string{m.NameNode, m.FaceNode, cmp.Or(m.GitHubNode, s.self)} {
			if n != s.self && n != peer {
				refuse(w, fault.BadNode, "a node of the pair only")
				return
			}
		}
		if !had || b.State != store.BindBound {
			refuse(w, fault.NoSuchBind, "not bound")
			return
		}
		looksAt := s.nextLooksAt(here)
		_, err = s.st.SetPersonLooks(here, m.NameNode, m.FaceNode, looksAt)
		if err == nil {
			_, err = s.st.SetBindLooks(here, there, m.NameNode, m.FaceNode, cmp.Or(m.GitHubNode, b.GitHubNode), looksAt)
		}
	default:
		refuse(w, fault.BadOp, "bad op")
		return
	}
	if err != nil {
		s.bindFault(w, r, err)
		return
	}
	s.logf("server: %s tells %s of %s: %s", peer, here, there, m.Op)
	s.bindsChanged(here, there)
	reply(w, http.StatusOK, struct{}{})
}
