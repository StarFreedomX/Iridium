package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// A person of A asks B's to be bound (docs/link.md "账号绑定"): B's login alone has the ask in its
// 请求, confirms it, and both nodes keep the pair; the looks set at one are the other's too; one
// side unbinds it on both.
func TestBindPair(t *testing.T) {
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	aMe, bMe := a.s.personID(a.s.meID()), b.s.personID(b.s.meID())
	a.want(200, "web", "POST", "/v1/internal/binds", api.NewBind{There: bMe}, nil)
	if r, ok := a.s.bindRow(aMe, b.s.self); !ok || r.State != store.BindSent || r.There != bMe {
		t.Fatalf("A's ask: %+v", r)
	}
	// A names B's login by its ID in the changes it sends (it has not seen it: loginName); B
	// shows its name.
	row, ok := b.s.bindRow(bMe, a.s.self)
	if !ok {
		t.Fatal("no ask at B")
	}
	var ask api.PeerBind
	json.Unmarshal([]byte(row.Ask), &ask)
	ask.Changes = append(ask.Changes, api.BindChange{Node: "A", Who: b.s.meID(), From: "user", To: "admin"})
	raw, _ := json.Marshal(ask)
	row.Ask = string(raw)
	if err := b.s.st.PutBind(row); err != nil {
		t.Fatal(err)
	}
	var needs api.Needs
	b.want(200, "web", "GET", "/v1/internal/needs", nil, &needs)
	i := slices.IndexFunc(needs.Pending, func(n api.Need) bool { return n.Kind == api.NeedLinkBind })
	if i < 0 || needs.Pending[i].Bind == nil || needs.Pending[i].Bind.There != aMe || needs.Pending[i].Bind.Here != bMe {
		t.Fatalf("B's needs: %+v", needs.Pending)
	}
	if ch := needs.Pending[i].Bind.Changes; !slices.ContainsFunc(ch, func(x api.BindChange) bool { return x.Who == b.s.loginName(bMe) }) ||
		slices.ContainsFunc(ch, func(x api.BindChange) bool { return x.Who == b.s.meID() }) {
		t.Errorf("B's login in the changes: %+v", ch)
	}
	// Not another login's to see or answer.
	if b.s.mayHandleNeed(caller{Identity: b.s.webWho(b.addGuest("other"), "other")}, needs.Pending[i]) {
		t.Fatal("another login may answer the ask")
	}
	b.want(200, "web", "POST", "/v1/internal/needs/"+needs.Pending[i].ID, api.NeedAnswer{Allow: true}, nil)
	for _, l := range []*live{a, b} {
		if p, ok := l.s.boundOf(aMe); !ok || p.Here != l.s.oneID(bMe) || !l.s.samePerson(aMe, bMe) {
			t.Fatalf("%s: not bound: %+v", l.s.self, p)
		}
		// The page's stream carries the pairs.
		if carried, ignored := l.s.stateKeys(caller{Identity: l.s.webWho(l.s.meID(), meName)}, []string{bindsKey}); len(carried) != 1 || len(ignored) != 0 {
			t.Fatalf("%s: binds not carried: %v", l.s.self, ignored)
		}
	}
	// One name, one face: A's by default (the asker's), then B's as set at A.
	pa, _ := a.s.personProfile(bMe)
	if own, _ := a.s.ownProfile(aMe); pa.Name != own.Name {
		t.Fatalf("A shows %q for B's login, not A's %q", pa.Name, own.Name)
	}
	// B's computer of its login: A's turns of the pair have it, as last read (no network at a
	// turn's start).
	pc, _, err := b.s.gate().CreateApp("box", api.TypeComputer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.gate().SetOwner(pc.ID, b.s.meID()); err != nil {
		t.Fatal(err)
	}
	// Use the same serialized refresh as the running server. Calling the
	// reader directly could race the refresh started by binding.
	waitPlaces := func(want int) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			a.s.pairPCs.mu.Lock()
			n := len(a.s.pairPCs.of[[2]string{aMe, b.s.self}].Computers)
			a.s.pairPCs.mu.Unlock()
			if n == want {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("A's pair computers: got %d, want %d", n, want)
			}
		}
	}
	a.s.pairPlacesSoon()
	waitPlaces(1)
	o := a.s.webWho(a.s.meID(), meName)
	got := a.s.pairComputers(o)
	if len(got) != 1 || got[0].Name != "box@"+a.s.nodeName(b.s.self) {
		t.Fatalf("A's turn of the pair: %+v", got)
	}
	// ir sh at it from A: asked at B as A's login, B's to decide (it lets the pair's owner in:
	// box has no executor, not connected there), not refused at A as another's computer.
	var e struct{ Code, Message string }
	a.do("web", "POST", "/v1/internal/terms/run", api.TermRun{Computer: got[0].Name, Line: "true"}, &e)
	if e.Code != "offline" || !strings.Contains(e.Message, "box") {
		t.Fatalf("ir sh at the pair's computer: %+v", e)
	}
	// A computer of B's login coming (WatchMachines): B tells A, which reads them again, no turn
	// asking (pairComputers would read again itself).
	pc2, _, err := b.s.gate().CreateApp("box2", api.TypeComputer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.gate().SetOwner(pc2.ID, b.s.meID()); err != nil {
		t.Fatal(err)
	}
	b.s.placesChanged(pc2.ID)
	waitPlaces(2)
	// Named at A: marked at B too, by A's channel as B keys it; read at A, the mark goes.
	a.s.tellPair(aMe, "ch1", api.PeerBind{Op: "at", Seq: 3})
	key := a.s.self + "/ch1"
	marked := func(want bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if _, ok := b.s.marksOf(bMe)[key]; ok == want {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("B's mark of %s: want %v, %+v", key, want, b.s.marksOf(bMe))
			}
		}
	}
	marked(true)
	a.s.tellPair(aMe, "ch1", api.PeerBind{Op: "read", Seq: 3})
	marked(false)
	a.want(200, "web", "PUT", "/v1/internal/binds/looks", api.BindLooks{There: bMe, NameNode: b.s.self}, nil)
	if p, _ := b.s.boundOf(bMe); p.NameNode != b.s.self || p.FaceNode != a.s.self {
		t.Fatalf("B's looks: %+v", p)
	}
	b.want(204, "web", "DELETE", "/v1/internal/binds?there="+aMe, nil, nil)
	if _, ok := b.s.boundOf(aMe); ok {
		t.Fatal("B: still bound")
	}
	// A is told off the request's way.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		_, bound := a.s.boundOf(aMe)
		_, kept := b.s.bindRow(bMe, a.s.self)
		if !bound && !kept {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("A still bound %v, B's drop kept %v", bound, kept)
		}
	}
}

// The pair has on each machine the higher grant of its two logins': the host's to the login
// here, the Link's to the login there (the Master's as Member); unbound, each its own again.
func TestBindGrants(t *testing.T) {
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	lid, ok := a.s.links.Of(b.s.self)
	if !ok {
		t.Fatal("no Link")
	}
	own, err := a.s.st.AddWorkspace("own", a.work+"/own")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := a.s.st.AddWorkspace("shared", a.work+"/shared")
	if err != nil {
		t.Fatal(err)
	}
	l, _ := a.s.links.Get(lid)
	g := a.addGuest("Gina")
	if err := a.s.setHostAccess(g, store.Access{Guilds: []int64{own}}); err != nil {
		t.Fatal(err)
	}
	there := b.s.personID("h")
	remote := gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: "h"}
	if err := a.s.st.ChangeAccess("link:"+lid, there, "", &store.Access{Guilds: []int64{shared}}); err != nil {
		t.Fatal(err)
	}
	if got := a.s.can(a.s.webWho(g, "Gina"), store.Host); got.All || got.Admin || !slices.Equal(got.Guilds, []int64{own}) {
		t.Fatalf("unbound User[Guild]: %+v", got)
	}
	bind := store.Bind{Here: a.s.personID(g), Peer: b.s.self, There: there, State: store.BindBound}
	if err := a.s.st.PutBind(bind); err != nil {
		t.Fatal(err)
	}
	// Work here is one person's, by either name.
	if here, far := a.s.Person(a.s.personID(g)), a.s.Person(there); here != g || far != g {
		t.Errorf("person: %q and %q, want %q", here, far, g)
	}
	if got := a.s.Person(gate.HostID); got != a.s.hostMasterLogin() {
		t.Errorf("the host: %q", got)
	}
	// Bound to one the Link gives User: on the host, the Link's shared groups more, nothing else.
	if got := a.s.can(a.s.webWho(g, "Gina"), store.Host); got.All || got.Admin || got.Bash || !slices.Equal(got.Guilds, []int64{own, shared}) {
		t.Fatalf("bound User[Guild] on the host: %+v", got)
	}
	// Admin by the Link is no admin of the host.
	if err := a.s.st.ChangeAccess("link:"+lid, there, "", &store.Access{Admin: true, Guilds: []int64{shared}}); err != nil {
		t.Fatal(err)
	}
	if got := a.s.can(a.s.webWho(g, "Gina"), store.Host); got.All || got.Admin || got.Bash {
		t.Fatalf("bound to a Link admin, on the host: %+v", got)
	}
	// The Master bound: Member by the Link, its own row only User (the wildcard).
	if _, err := a.s.st.DropBind(bind.Here, bind.There); err != nil {
		t.Fatal(err)
	}
	other := b.s.personID("x")
	if got := a.s.linkGrant(l, gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: "x"}, true); got.Admin {
		t.Fatalf("unbound wildcard: %+v", got)
	}
	if err := a.s.st.PutBind(store.Bind{Here: a.s.personID(a.s.meID()), Peer: b.s.self, There: other, State: store.BindBound}); err != nil {
		t.Fatal(err)
	}
	if got := a.s.linkGrant(l, gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: "x"}, true); !got.Bash || !got.Admin {
		t.Fatalf("bound to the Master: %+v", got)
	}
	if got := a.s.linkGrant(l, remote, true); !got.Admin || !got.Bash {
		t.Fatalf("h's own row: %+v", got)
	}
	// The Master's computer here is its pair's too (a turn there uses it as here).
	pc, _, err := a.s.gate().CreateApp("box", api.TypeComputer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.s.gate().SetOwner(pc.ID, a.s.meID()); err != nil {
		t.Fatal(err)
	}
	if got := a.s.can(gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: "x"}, pc.ID); !got.Bash {
		t.Fatalf("the pair there on the computer here: %+v", got)
	}
	if got := a.s.can(remote, pc.ID); got.Bash || got.All {
		t.Fatalf("another there on the computer here: %+v", got)
	}
	// Given to one there and one here, the list says both.
	for _, who := range []string{there, a.s.personID(g)} {
		if err := a.s.st.ChangeAccess(pc.ID, who, a.s.personID(a.s.meID()), &store.Access{Bash: true}); err != nil {
			t.Fatal(err)
		}
	}
	var apps api.Apps
	a.want(200, "web", "GET", "/v1/internal/apps", nil, &apps)
	if i := slices.IndexFunc(apps.Apps, func(x api.App) bool { return x.ID == pc.ID }); i < 0 || len(apps.Apps[i].Users) != 2 || !slices.Contains(apps.Apps[i].Users, there) || !slices.Contains(apps.Apps[i].Users, g) {
		t.Fatalf("shared with: %+v", apps.Apps)
	}
	// The Link off: nothing by it.
	off := false
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+lid, api.ServerLinkPatch{On: &off}, nil)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if l, _ := a.s.links.Get(lid); !l.On {
			if got := a.s.linkGrant(l, gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: "x"}, true); got.All {
				t.Fatalf("Link off: %+v", got)
			}
			break
		}
		if time.Now().After(end) {
			t.Fatal("Link not off")
		}
	}
}

// Binding a local Master or Member to a peer login must inherit their personal host Harness while
// NEVER leaking local folder groups (All/Guilds) onto the Link: which folders cross a Link come
// strictly from link:<id>.
func TestBindDoesNotLeakLocalGroupsOverLink(t *testing.T) {
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	lid, ok := a.s.links.Of(b.s.self)
	if !ok {
		t.Fatal("no Link")
	}
	own, err := a.s.st.AddWorkspace("own", a.work+"/own")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := a.s.st.AddWorkspace("shared", a.work+"/shared")
	if err != nil {
		t.Fatal(err)
	}
	// Replace every existing row on link:<lid> with explicit group-scoped rows (none with All=true).
	cur, err := a.s.st.AccessList("link:" + lid)
	if err != nil {
		t.Fatal(err)
	}
	for who := range cur.Users {
		if err := a.s.st.ChangeAccess("link:"+lid, who, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	bMaster := b.s.personID(b.s.meID())
	bUnlisted := b.s.personID("unlisted")
	if err := a.s.st.ChangeAccess("link:"+lid, bMaster, "", &store.Access{Admin: true, Bash: true, Guilds: []int64{shared}, Harness: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	// Bind local Master to bMaster (explicit row with only [shared] and [claude]) and local Member to bUnlisted (no Link row).
	if err := a.s.st.PutBind(store.Bind{Here: a.s.personID(a.s.meID()), Peer: b.s.self, There: bMaster, State: store.BindBound}); err != nil {
		t.Fatal(err)
	}
	member := a.addGuest("Member")
	if err := a.s.setHostAccess(member, store.Access{Admin: true, Bash: true, All: true, Harness: []string{"claude", "pi"}}); err != nil {
		t.Fatal(err)
	}
	if err := a.s.st.PutBind(store.Bind{Here: a.s.personID(member), Peer: b.s.self, There: bUnlisted, State: store.BindBound}); err != nil {
		t.Fatal(err)
	}

	l, _ := a.s.links.Get(lid)
	// Explicit bound Master inherits every host Harness (*), keeps Admin+Bash, and stays strictly within [shared] folders.
	gotMaster := a.s.linkGrant(l, gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: b.s.meID()}, true)
	if !gotMaster.Admin || !gotMaster.Bash || gotMaster.All || !slices.Equal(gotMaster.Guilds, []int64{shared}) || !slices.Equal(gotMaster.Harness, []string{api.AllHarness}) {
		t.Fatalf("bound Master explicit Link row: %+v", gotMaster)
	}
	// Unlisted bound Member inherits its host Harness ([claude, pi]) and Admin+Bash, while leaking ZERO folders.
	gotUnlisted := a.s.linkGrant(l, gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: "unlisted"}, true)
	if !gotUnlisted.Admin || !gotUnlisted.Bash || gotUnlisted.All || len(gotUnlisted.Guilds) != 0 || !slices.Equal(gotUnlisted.Harness, []string{"claude", "pi"}) {
		t.Fatalf("bound Member with no Link row: %+v", gotUnlisted)
	}
	// linkAccess & linkHasGroup must expose ONLY [shared], never [own] or All.
	snap, err := a.s.linkAccess(l)
	if err != nil {
		t.Fatal(err)
	}
	if snap.All || !slices.Equal(snap.Groups, []int64{shared}) || a.s.linkHasGroup(l, own) || !a.s.linkHasGroup(l, shared) {
		t.Fatalf("linkAccess leaked local folders: all=%v groups=%v own=%v shared=%v", snap.All, snap.Groups, a.s.linkHasGroup(l, own), a.s.linkHasGroup(l, shared))
	}
	// On the receiver side, receivedGrant must deliver the bound Member's inherited Harness without inflating folders to All=true,
	// while an unbound peer login still gets neither Harness nor folders.
	b.s.receivedAccess.Store(a.s.self, snap)
	rg, ok := b.s.receivedGrant(caller{Identity: b.s.webWho("unlisted", "Unlisted")}, a.s.self)
	if !ok || rg.All || len(rg.Guilds) != 0 || !slices.Equal(rg.Harness, []string{"claude", "pi"}) {
		t.Fatalf("receiver bound unlisted admin grant: ok=%v grant=%+v", ok, rg)
	}
	if other, ok := b.s.receivedGrant(caller{Identity: b.s.webWho("stranger", "Stranger")}, a.s.self); !ok || other.Admin || other.All || len(other.Guilds) != 0 || len(other.Harness) != 0 {
		t.Fatalf("unbound peer login must not inherit bound harness: ok=%v grant=%+v", ok, other)
	}
	// A local login with no explicit host row (hostDefault: every Harness, no groups) also passes its personal Harness to its bound peer login without leaking groups.
	plain := a.addPanel("Plain")
	// Clear any explicit row addPanel might write so plain relies on hostDefault.
	if err := a.s.st.ChangeAccess(store.Host, a.s.personID(plain), "", nil); err != nil {
		t.Fatal(err)
	}
	bPlain := b.s.personID("plain")
	if err := a.s.st.PutBind(store.Bind{Here: a.s.personID(plain), Peer: b.s.self, There: bPlain, State: store.BindBound}); err != nil {
		t.Fatal(err)
	}
	gotPlain := a.s.linkGrant(l, gate.Identity{Self: a.s.self, Node: true, App: b.s.self, Login: "plain"}, true)
	if gotPlain.Admin || gotPlain.Bash || gotPlain.All || len(gotPlain.Guilds) != 0 || !slices.Equal(gotPlain.Harness, []string{api.AllHarness}) {
		t.Fatalf("bound hostDefault login grant: %+v", gotPlain)
	}
	// Bound Master managing node A's settings over Link (nodes/{node}/settings/machines/link:<lid>/access/<who>) may edit their own Link row.
	b.want(200, "web", "PUT", "/v1/internal/nodes/"+a.s.self+"/settings/machines/link:"+lid+"/access/"+url.QueryEscape(bMaster),
		api.MachineGrant{Admin: false, Guilds: []int64{shared}, Harness: []string{"claude", "pi"}}, nil)
}

// Unbinding never waits for the other node: ended here at once, told there as it is next reached.
// A login removed ends its pairs; a new one is none of them.
func TestBindEnds(t *testing.T) {
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	aMe, bMe := a.s.personID(a.s.meID()), b.s.personID(b.s.meID())
	if err := a.s.st.PutBind(store.Bind{Here: aMe, Peer: b.s.self, There: bMe, State: store.BindBound}); err != nil {
		t.Fatal(err)
	}
	g := a.addGuest("Gina")
	gone := store.Bind{Here: a.s.personID(g), Peer: b.s.self, There: b.s.personID("h"), State: store.BindBound}
	if err := a.s.st.PutBind(gone); err != nil {
		t.Fatal(err)
	}
	if err := a.s.gate().Revoke(g); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.s.boundOf(gone.Here); ok {
		t.Fatal("a removed login still bound")
	}
	if _, ok := a.s.boundOf(gone.There); ok {
		t.Fatal("its pair there still bound here")
	}
	b.stop()
	a.want(204, "web", "DELETE", "/v1/internal/binds?there="+bMe, nil, nil)
	if _, ok := a.s.boundOf(aMe); ok {
		t.Fatal("still bound, the other node away")
	}
	if r, ok := a.s.bindRow(aMe, b.s.self); !ok || r.State != store.BindDrop {
		t.Fatalf("not kept to be told: %+v", r)
	}
}

// A computer's roster names a person of another node with no binding and no role on the Link: turns
// there list it to them (pairPlaces), across a restart, with what was shared while that node was
// away, and no more once they are off the roster. It is listed alone: no Bot of theirs is given it.
func TestSharedComputersListed(t *testing.T) {
	c := start(t)
	rB := newRestartRig(t)
	b, stopB := rB.up()
	pairBoth(t, b, c)
	computer := func(name string) string {
		t.Helper()
		pc, _, err := c.s.gate().CreateApp(name, api.TypeComputer)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.s.gate().SetOwner(pc.ID, c.s.meID()); err != nil {
			t.Fatal(err)
		}
		return pc.ID
	}
	pc := computer("box")
	info, err := b.s.gate().CreateWebLogin("alice")
	if err != nil {
		t.Fatal(err)
	}
	b.s.joined(webapp.Joined{Endpoint: info})
	alice := caller{Identity: b.s.webWho(info.ID, "alice")}
	lid, _ := c.s.links.Of(b.s.self)
	if err := c.s.st.ChangeAccess("link:"+lid, b.s.self+"/*", "", nil); err != nil {
		t.Fatal(err)
	}
	c.s.publishLinkAccess(lid)
	for end := time.Now().Add(5 * time.Second); b.s.readsShared(alice, c.s.self) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("alice still has a role on the Link")
		}
	}
	box, box2 := "box@"+b.s.nodeName(c.s.self), "box2@"+b.s.nodeName(c.s.self)
	names := func() []string {
		var out []string
		for _, x := range b.s.linkedComputers(alice) {
			out = append(out, x.Name)
		}
		return out
	}
	lists := func(want ...string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !slices.Equal(names(), want); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("alice's computers: %v, want %v", names(), want)
			}
		}
	}
	row := func(pc string) string {
		return "/v1/internal/machines/" + pc + "/access/" + url.PathEscape(alice.ID())
	}

	c.want(200, "web", "PUT", row(pc), map[string]any{"bash": true}, nil)
	lists(box)
	if places := b.s.termPlaces(t.Context(), alice); !strings.Contains(places, box) {
		t.Fatalf("not among what alice may use: %s", places)
	}
	if _, _, ok := b.s.botTarget(alice, box); ok {
		t.Fatal("a Bot of alice may be given it")
	}

	stopB()
	pc2 := computer("box2")
	c.want(200, "web", "PUT", row(pc2), map[string]any{"bash": true}, nil)
	b, _ = rB.up()
	if got := names(); !slices.Contains(got, box) {
		t.Fatalf("after a restart: %v", got)
	}
	lists(box2, box)

	c.want(200, "web", "DELETE", row(pc), nil, nil)
	lists(box2)
	c.want(200, "web", "DELETE", row(pc2), nil, nil)
	lists()
}

// Another Iridium's login bound to one here is listed with that one, whose rights it has on what is
// here; a login here with none.
func TestBoundLoginListed(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	aMe, bMe := a.s.personID(a.s.meID()), b.s.personID(b.s.meID())
	if err := b.s.st.PutBind(store.Bind{Here: bMe, Peer: a.s.self, There: aMe, State: store.BindBound}); err != nil {
		t.Fatal(err)
	}
	other := a.addGuest("Gina")
	var there []api.Login
	b.want(200, "web", "GET", "/v1/internal/nodes/"+a.s.self+"/logins", nil, &there)
	got := map[string]string{}
	for _, l := range there {
		got[l.App+"/"+l.ID] = l.Bound
	}
	if bound, ok := got[a.s.personID(other)]; len(got) != 2 || got[aMe] != bMe || !ok || bound != "" {
		t.Errorf("A's people at B: %+v", there)
	}
	var apps api.Apps
	b.want(200, "web", "GET", "/v1/internal/apps", nil, &apps)
	for _, l := range apps.Logins {
		if l.App == b.s.self && l.Bound != "" {
			t.Errorf("a login here says %q", l.Bound)
		}
	}
}

// A bound set closes transitively across doubly-attested peer edges, rejects single-node forgery,
// shares one group-wide NameNode and FaceNode (editing one's profile adopts that node), and detaches
// cleanly on unbind.
func TestBindTransitiveTopologyAndGroupLooks(t *testing.T) {
	t.Parallel()
	a, b, c := start(t), start(t), start(t)
	a.want(200, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: "Winsov8"}, nil)
	b.want(200, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: "Kumo2"}, nil)
	c.want(200, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: "StarFX"}, nil)
	pairBothNamed(t, a, b, "Kumo2", "Winsov8")
	pairBothNamed(t, b, c, "StarFX", "Kumo2")
	pairBothNamed(t, a, c, "StarFX", "Winsov8")
	aLogin, bLogin, cLogin := a.s.meID(), b.s.meID(), c.s.meID()
	setOwnName := func(l *live, login, name string) {
		t.Helper()
		hdr := http.Header{"Content-Type": {"application/json"}, satori.HeaderUser: {login}}
		if code := l.doWith(l.s.webToken, "PUT", "/v1/internal/me/profile", map[string]string{"name": name}, nil, hdr); code != 200 {
			t.Fatalf("PUT /v1/internal/me/profile at %s: %d", l.s.self, code)
		}
	}
	setOwnName(a, aLogin, "kumo-neo")
	setOwnName(b, bLogin, "kumo")
	setOwnName(c, cLogin, "kumo-fx")

	aMe, bMe, cMe := a.s.personID(aLogin), b.s.personID(bLogin), c.s.personID(cLogin)

	// Bind B <-> C directly, then A <-> B directly.
	bindDirect := func(from, to *live, there string) {
		t.Helper()
		from.want(200, "web", "POST", "/v1/internal/binds", api.NewBind{There: there}, nil)
		var needs api.Needs
		to.want(200, "web", "GET", "/v1/internal/needs", nil, &needs)
		i := slices.IndexFunc(needs.Pending, func(n api.Need) bool { return n.Kind == api.NeedLinkBind })
		if i < 0 {
			t.Fatalf("no bind need at %s", to.s.self)
		}
		to.want(200, "web", "POST", "/v1/internal/needs/"+needs.Pending[i].ID, api.NeedAnswer{Allow: true}, nil)
	}
	bindDirect(b, c, cMe)
	bindDirect(a, b, bMe)

	// Wait for doubly-attested edges to close A <-> C on both A and C.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if a.s.samePerson(aMe, cMe) && c.s.samePerson(cMe, aMe) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("transitive closure did not converge: A=%v C=%v", a.s.samePerson(aMe, cMe), c.s.samePerson(cMe, aMe))
		}
	}

	effAC, ok := a.s.effectiveBindRow(aMe, c.s.self)
	if !ok || effAC.There != cMe || effAC.Via != a.s.nodeName(b.s.self) {
		t.Fatalf("A's indirect bind to C: ok=%v row=%+v, want via %q", ok, effAC, a.s.nodeName(b.s.self))
	}

	// Single-node forgery must NOT merge an unattested login on C into A's person.
	cOther := c.s.personID(c.addGuest("mallory"))
	bOther := b.s.personID(b.addGuest(" accomplice"))
	_ = bOther
	if err := a.s.receivePeerEdges(b.s.self, append(b.s.localBindEdges(), api.BindEdge{
		Here:  bMe,
		There: cOther,
		Name:  "kumo",
	})); err != nil {
		t.Fatal(err)
	}
	if a.s.samePerson(aMe, cOther) {
		t.Fatalf("single-node unattested edge forged %s into %s", cOther, aMe)
	}
	// Restore B's true edges.
	if err := a.s.receivePeerEdges(b.s.self, b.s.localBindEdges()); err != nil {
		t.Fatal(err)
	}

	// Group-wide looks: choosing C's name from A (3rd node, no There required) converges A, B and C.
	a.want(200, "web", "PUT", "/v1/internal/binds/looks", api.BindLooks{NameNode: c.s.self, FaceNode: b.s.self}, nil)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		pa, _ := a.s.personProfile(aMe)
		pb, _ := b.s.personProfile(bMe)
		pc, _ := c.s.personProfile(cMe)
		if pa.Name == "kumo-fx" && pb.Name == "kumo-fx" && pc.Name == "kumo-fx" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("3-node looks did not converge: A=%q B=%q C=%q", pa.Name, pb.Name, pc.Name)
		}
	}

	// Editing one's own name at A automatically adopts A as NameNode across the set.
	setOwnName(a, aLogin, "kumo-win")
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		pa, _ := a.s.personProfile(aMe)
		pb, _ := b.s.personProfile(bMe)
		pc, _ := c.s.personProfile(cMe)
		if pa.Name == "kumo-win" && pb.Name == "kumo-win" && pc.Name == "kumo-win" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("profile edit did not adopt A's name across set: A=%q B=%q C=%q", pa.Name, pb.Name, pc.Name)
		}
	}

	// Unbinding A <-> B detaches A from both B and C at once, while B <-> C stays bound.
	a.want(204, "web", "DELETE", "/v1/internal/binds?there="+bMe, nil, nil)
	if a.s.samePerson(aMe, bMe) || a.s.samePerson(aMe, cMe) {
		t.Fatalf("A still bound after unbinding B: B=%v C=%v", a.s.samePerson(aMe, bMe), a.s.samePerson(aMe, cMe))
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if !b.s.samePerson(bMe, aMe) && !c.s.samePerson(cMe, aMe) && b.s.samePerson(bMe, cMe) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("after A detached: B-A=%v C-A=%v B-C=%v", b.s.samePerson(bMe, aMe), c.s.samePerson(cMe, aMe), b.s.samePerson(bMe, cMe))
		}
	}
}
