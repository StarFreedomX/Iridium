package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

func TestPrivateLinkPair(t *testing.T) {
	for _, tc := range []struct {
		name                                         string
		back, only, admin, inbox, later, give, given bool // give: Member here to who confirms; given: there to who asked
	}{
		{name: "Share"},
		{name: "ShareMember", give: true},
		{name: "Both", back: true, admin: true},
		{name: "BothMembers", back: true, admin: true, give: true, given: true},
		{name: "Inbox", back: true, admin: true, inbox: true},
		{name: "InboxMember", back: true, admin: true, inbox: true, given: true},
		{name: "Use", back: true, only: true, admin: true},
		{name: "UseMember", back: true, only: true, admin: true, given: true},
		{name: "Requested", back: true, only: true},
		{name: "RequestedMember", back: true, only: true, given: true},
		{name: "Later", back: true, admin: true, later: true, given: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := start(t), start(t)
			a.s.linkOrigin = a.base
			source := a.addPanel("sender")
			other := a.addPanel("other")
			// Offering claude: ShareLink, given by the Master.
			if err := a.s.st.ChangeAccess(store.Host, a.s.personID(source), "", &store.Access{Admin: true, Bash: true, All: true, Harness: []string{"*"}, ShareLink: true}); err != nil {
				t.Fatal(err)
			}
			receiver := b.addGuest("reader")
			if tc.admin {
				receiver = b.addPanel("approver")
				if err := b.s.st.ChangeAccess(store.Host, b.s.personID(receiver), "", &store.Access{Admin: true, Bash: true, All: true, Harness: []string{"*"}, ShareLink: true}); err != nil {
					t.Fatal(err)
				}
			}
			req := api.NewServerLink{V: 2, Name: "Destination", URL: b.base, As: "Source", Member: tc.give}
			if tc.back {
				req.Back = &api.LinkScope{Only: tc.only}
			}
			var made api.ServerLink
			if code := a.asLogin(a.s.webToken, source, "POST", "/v1/internal/serverlinks", req, &made); code != 200 {
				t.Fatalf("start: %d", code)
			}
			read := func(login string) api.ServerLink {
				var list []api.ServerLink
				if code := a.asLogin(a.s.webToken, login, "GET", "/v1/internal/serverlinks", nil, &list); code != 200 || len(list) != 1 {
					t.Fatalf("links: %d", code)
				}
				return list[0]
			}
			until := time.Now().Add(15 * time.Second)
			for made.Confirm == "" {
				if time.Now().After(until) || made.Pairing == "refused" {
					t.Fatalf("no confirmation: %s %s", made.Pairing, made.Error)
				}
				made = read(source)
				time.Sleep(20 * time.Millisecond)
			}
			if x := read(other); x.Code != "" || x.Confirm != "" {
				t.Fatal("other admin saw private code")
			}
			if !strings.HasPrefix(made.Confirm, b.base+"/_ir/link?code=") || made.Code == "" {
				t.Fatal("expected a private confirmation")
			}
			var inbox api.Needs
			if code := b.asLogin(b.s.webToken, receiver, "GET", "/v1/internal/needs", nil, &inbox); code != 200 || (len(inbox.Pending) == 1) != tc.admin {
				t.Fatalf("incoming Link visibility: %d, %d pending", code, len(inbox.Pending))
			}
			if tc.admin && (inbox.Pending[0].Kind != api.NeedLinkConfirm || inbox.Pending[0].Code != "" || inbox.Pending[0].Asker != a.s.personID(source) || inbox.Pending[0].Pair == nil || inbox.Pending[0].Pair.Login == nil || inbox.Pending[0].Pair.Login.Name != "sender") {
				t.Fatalf("expected incoming Link without private code and with sender name: %+v", inbox.Pending[0])
			}
			var preview api.LinkConfirmation
			path := "/v1/internal/link/confirm"
			if code := b.asLogin(b.s.webToken, receiver, "GET", path+"?code="+made.Code, nil, &preview); code != 200 || preview.By.ID != a.s.personID(source) || preview.Admin != tc.admin || (preview.Back != nil) != tc.back || tc.back && preview.Back.Only != tc.only {
				t.Fatalf("preview: %d", code)
			}
			pending := tc.back && (!tc.admin || tc.later)
			answer := api.ConfirmLink{Code: made.Code, Later: tc.later, Member: tc.given && !pending}
			if !tc.back || !tc.admin {
				// Nothing asked of this Iridium, or a login that may not give it: no Member.
				as := receiver
				if !tc.back {
					as = b.addPanel("admin")
				}
				if code := b.asLogin(b.s.webToken, as, "POST", path, api.ConfirmLink{Code: made.Code, Member: true}, nil); code != 403 {
					t.Fatalf("Member not its to give: %d", code)
				}
			}
			if tc.inbox {
				approval := api.NeedAnswer{Allow: true, Member: tc.given}
				var result api.NeedReply
				if code := b.asLogin(b.s.webToken, receiver, "POST", "/v1/internal/needs/"+inbox.Pending[0].ID, approval, &result); code != 200 || result.State != "allowed" {
					t.Fatalf("inbox approval: %d %s", code, result.State)
				}
			} else if code := b.asLogin(b.s.webToken, receiver, "POST", path, answer, nil); code != 200 {
				t.Fatalf("confirm: %d", code)
			}
			if len(b.s.asks.pending().Pending) != 0 {
				t.Fatal("answered Link still pending")
			}
			if code := b.asLogin(b.s.webToken, receiver, "POST", path, answer, nil); code != 422 {
				t.Fatalf("replay: %d", code)
			}
			for {
				l, ok := b.s.links.ByApp(a.s.self)
				// The Link is there before what is written after it: its request, or its Member.
				if ok && pending {
					ok = len(b.s.asks.pending().Pending) > 0
				} else if ok && tc.back && tc.given {
					ret, err := b.s.st.AccessList("link:" + l.ID)
					_, had := ret.Users[a.s.personID(source)]
					ok = err == nil && had
				}
				if ok {
					fwd, err := a.s.st.AccessList("link:" + made.ID)
					got, had := fwd.Users[b.s.personID(receiver)]
					if err != nil || had != tc.give || len(fwd.Users) > 1 || tc.give && (got.All || len(got.Guilds) > 0 || len(got.Harness) > 0 || !got.Admin || !got.Bash) {
						t.Fatalf("confirmer's access, Member given %v: %+v err=%v", tc.give, fwd, err)
					}
					a.want(400, "socket", "PUT", "/v1/internal/machines/link:"+made.ID+"/master", api.SetMaster{Who: b.s.personID(receiver)}, nil)
					if !tc.back || pending {
						if l.On || !l.ReceiveOnly {
							t.Fatal("unapproved return")
						}
						ret, err := b.s.st.AccessList("link:" + l.ID)
						if _, granted := ret.Users[a.s.personID(source)]; err != nil || granted {
							t.Fatalf("unexpected return grant: %v", err)
						}
						var links []api.ServerLink
						b.want(200, "socket", "GET", "/v1/internal/serverlinks", nil, &links)
						if len(links) != 0 {
							t.Fatal("incoming transport listed as outgoing")
						}
						b.want(422, "socket", "PATCH", "/v1/internal/serverlinks/"+l.ID, api.ServerLinkPatch{On: ptr(true)}, nil)
						b.want(422, "socket", "POST", "/v1/internal/serverlinks/"+l.ID+"/pair", nil, nil)
						b.want(400, "socket", "PUT", "/v1/internal/machines/link:"+l.ID+"/master", api.SetMaster{Who: a.s.personID(source)}, nil)
					}
					ns := b.s.asks.pending().Pending
					if !pending && len(ns) != 0 {
						t.Fatal("unexpected pending return request")
					}
					if pending {
						if len(ns) != 1 || ns[0].ReturnLink != l.ID || ns[0].ReturnScope == nil {
							t.Fatal("missing return request")
						}
						b.want(200, "socket", "POST", "/v1/internal/needs/"+ns[0].ID, api.NeedAnswer{Allow: true, Member: tc.given}, nil)
						l, _ = b.s.links.Get(l.ID)
					}
					if tc.back {
						if !l.On {
							t.Fatal("return Link not active")
						}
						ret, err := b.s.st.AccessList("link:" + l.ID)
						rg, had := ret.Users[a.s.personID(source)]
						if err != nil || had != tc.given || tc.given && (rg.All || len(rg.Guilds) > 0 || len(rg.Harness) > 0 || !rg.Admin || !rg.Bash) {
							t.Fatalf("initiator's access, Member given %v: %+v err=%v", tc.given, ret, err)
						}
					}
					break
				}
				if time.Now().After(until) {
					x := read(source)
					t.Fatalf("no peer: %s %s", x.Pairing, x.Error)
				}
				time.Sleep(25 * time.Millisecond)
			}
			if !tc.back && tc.give {
				testReturnVisit(t, a, b, made.ID, source, receiver)
			}
		})
	}
}

func TestPrivateLinkPairAutoNames(t *testing.T) {
	a, b := start(t), start(t)
	a.s.linkOrigin = a.base
	if err := a.s.st.Keep(serverNameKey, "Alpha"); err != nil {
		t.Fatal(err)
	}
	if err := b.s.st.Keep(serverNameKey, "Beta"); err != nil {
		t.Fatal(err)
	}
	source := a.addPanel("sender")
	if err := a.s.st.SetHostMaster(a.s.personID(source)); err != nil {
		t.Fatal(err)
	}
	receiver := b.addGuest("reader")
	// Both name and as omitted: handshake synchronizes peer node names automatically.
	req := api.NewServerLink{V: 2, URL: b.base, Member: true}
	var made api.ServerLink
	if code := a.asLogin(a.s.webToken, source, "POST", "/v1/internal/serverlinks", req, &made); code != 200 {
		t.Fatalf("start: %d", code)
	}
	read := func() api.ServerLink {
		var list []api.ServerLink
		if code := a.asLogin(a.s.webToken, source, "GET", "/v1/internal/serverlinks", nil, &list); code != 200 || len(list) != 1 {
			t.Fatalf("links: %d", code)
		}
		return list[0]
	}
	until := time.Now().Add(15 * time.Second)
	for made.Confirm == "" {
		if time.Now().After(until) || made.Pairing == "refused" {
			t.Fatalf("no confirmation: %s %s", made.Pairing, made.Error)
		}
		made = read()
		time.Sleep(20 * time.Millisecond)
	}
	if code := b.asLogin(b.s.webToken, receiver, "POST", "/v1/internal/link/confirm", api.ConfirmLink{Code: made.Code}, nil); code != 200 {
		t.Fatalf("confirm: %d", code)
	}
	for {
		cur := read()
		if cur.App == b.s.self && cur.Pairing == "" {
			if cur.Name != "Beta" {
				t.Fatalf("auto peer name on A = %q, want Beta", cur.Name)
			}
			if info, ok := b.s.gate().Endpoint(a.s.self); !ok || info.Name != "Alpha" {
				t.Fatalf("auto peer name on B = %q (ok=%v), want Alpha", info.Name, ok)
			}
			fwd, err := a.s.st.AccessList("link:" + made.ID)
			if err != nil || len(fwd.Users) != 1 || !fwd.Users[b.s.personID(receiver)].Bash {
				t.Fatalf("confirming user grant = %+v err=%v", fwd, err)
			}
			break
		}
		if time.Now().After(until) {
			t.Fatalf("timeout waiting for pairing: %+v", cur)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestLinkConfirmDuplicatePendingAndNameTaken(t *testing.T) {
	b := start(t)
	b.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	req := func(node, name string) (int, api.Pairing, api.Error) {
		body := map[string]any{
			"v":    2,
			"name": name,
			"type": "iridium",
			"node": node,
			"by":   map[string]any{"id": node + "/alice", "name": "Alice"},
		}
		var out api.Pairing
		var errBody api.Error
		code := b.public("POST", "/v1/internal/pair", "", body, &out)
		if code != 200 {
			_ = b.public("POST", "/v1/internal/pair", "", body, &errBody)
		}
		return code, out, errBody
	}
	// First node requests name "codex" -> accepted.
	code, _, _ := req("aaaaaaaaaaaaaaaa", "codex")
	if code != 200 {
		t.Fatalf("first pairAsk: %d", code)
	}
	// Different node asking for the same pending name "codex" -> refused immediately (409 name_taken).
	if code, _, e := req("bbbbbbbbbbbbbbbb", "codex"); code != 409 || e.Code != "name_taken" {
		t.Fatalf("duplicate pending name: %d %+v, want 409 name_taken", code, e)
	}
	// Same node retrying -> supersedes its earlier waiting card rather than piling up duplicates.
	if code, _, _ := req("aaaaaaaaaaaaaaaa", "codex"); code != 200 {
		t.Fatalf("same-node retry: %d", code)
	}
	admin := b.addPanel("admin")
	var inbox api.Needs
	if code := b.asLogin(b.s.webToken, admin, "GET", "/v1/internal/needs", nil, &inbox); code != 200 {
		t.Fatalf("inbox: %d", code)
	}
	if len(inbox.Pending) != 1 {
		t.Fatalf("pending count after retry = %d, want 1", len(inbox.Pending))
	}
	// If another Link takes the name before confirmation, confirming returns 409 name_taken (not 422 bad_name).
	if _, _, err := b.s.gate().CreateApp("codex", "iridium"); err != nil {
		t.Fatal(err)
	}
	var conflict api.Error
	if code := b.asLogin(b.s.webToken, admin, "POST", "/v1/internal/needs/"+inbox.Pending[0].ID, api.NeedAnswer{Allow: true}, &conflict); code != 409 || conflict.Code != "name_taken" {
		t.Fatalf("confirm with taken name: %d %+v, want 409 name_taken", code, conflict)
	}
}

func namedPair(t *testing.T) (a, b *live) {
	t.Helper()
	a, b = start(t), start(t)
	for name, l := range map[string]*live{"Alpha": a, "Beta": b} {
		l.s.linkOrigin = l.base
		if err := l.s.st.Keep(serverNameKey, name); err != nil {
			t.Fatal(err)
		}
	}
	return a, b
}

// askLink asks b for a Link as the terminal of a's machine, till b gave its code.
func askLink(t *testing.T, a, b *live, req api.NewServerLink) api.ServerLink {
	t.Helper()
	req.V, req.URL = 2, b.base
	var made api.ServerLink
	a.want(200, "bare", "POST", "/v1/internal/serverlinks", req, &made)
	return waitLink(t, a, made.ID, func(l api.ServerLink) bool { return l.Code != "" })
}

func waitLink(t *testing.T, a *live, id string, ok func(api.ServerLink) bool) api.ServerLink {
	t.Helper()
	for until := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var list []api.ServerLink
		a.want(200, "bare", "GET", "/v1/internal/serverlinks", nil, &list)
		for _, l := range list {
			if l.ID == id && ok(l) {
				return l
			}
		}
		if time.Now().After(until) {
			t.Fatalf("link %s: %+v", id, list)
		}
	}
}

// A machine with no login (a container) shares itself from its terminal; the terminal at the
// other answers as that one's Master. Linked again, the access given is kept.
func TestTerminalLink(t *testing.T) {
	a, b := namedPair(t)
	kumo := b.addPanel("kumo")
	if err := b.s.st.SetHostMaster(b.s.personID(kumo)); err != nil {
		t.Fatal(err)
	}
	use := api.NewServerLink{V: 2, URL: b.base, Back: &api.LinkScope{Only: true}}
	a.want(422, "bare", "POST", "/v1/internal/serverlinks", use, nil)

	made := askLink(t, a, b, api.NewServerLink{As: "box", Member: true})
	b.want(200, "bare", "POST", "/v1/internal/link/confirm", api.ConfirmLink{Code: made.Code}, nil)
	paired := func(l api.ServerLink) bool { return l.Pairing == "" && l.App == b.s.self }
	waitLink(t, a, made.ID, paired)
	roster := func(want bool) {
		t.Helper()
		m, err := a.s.st.AccessList("link:" + made.ID)
		if err != nil || m.Users[b.s.personID(kumo)].Admin != want {
			t.Fatalf("kumo Member %v: %+v %v", want, m, err)
		}
	}
	roster(true)

	again := askLink(t, a, b, api.NewServerLink{As: "box"})
	if again.ID != made.ID {
		t.Fatalf("linked again as %s, was %s", again.ID, made.ID)
	}
	b.want(200, "bare", "POST", "/v1/internal/link/confirm", api.ConfirmLink{Code: again.Code}, nil)
	waitLink(t, a, made.ID, paired)
	roster(true)

	denied := askLink(t, a, b, api.NewServerLink{As: "box"})
	b.want(200, "bare", "POST", "/v1/internal/link/confirm", api.ConfirmLink{Code: denied.Code, Deny: true}, nil)
	waitLink(t, a, made.ID, func(l api.ServerLink) bool { return l.Pairing == "expired" || l.Pairing == "denied" })
}

// The Link back is linked again, from another address of that Iridium's too: its roster kept.
func TestReturnLinkKeepsAccess(t *testing.T) {
	a, b := namedPair(t)
	source := a.addPanel("sender")
	if err := a.s.st.SetHostMaster(a.s.personID(source)); err != nil {
		t.Fatal(err)
	}
	back := func(member bool) string {
		made := askLink(t, a, b, api.NewServerLink{As: "Source", Back: &api.LinkScope{}})
		b.want(200, "bare", "POST", "/v1/internal/link/confirm", api.ConfirmLink{Code: made.Code, Member: member}, nil)
		waitLink(t, a, made.ID, func(l api.ServerLink) bool { return l.Pairing == "" })
		for until := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			l, ok := b.s.links.ByApp(a.s.self)
			if ok && !l.ReceiveOnly && l.On && l.URL == a.s.linkOrigin {
				return l.ID
			}
			if time.Now().After(until) {
				t.Fatalf("no Link back: %+v", l)
			}
		}
	}
	first, who := back(true), a.s.personID(source)
	for until := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if m, err := b.s.st.AccessList("link:" + first); err == nil && m.Users[who].Admin {
			break
		}
		if time.Now().After(until) {
			t.Fatal("no Member there")
		}
	}
	// What its card gave since is kept by Member given again.
	group, err := b.s.st.AddWorkspace("own", b.work+"/own")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.s.st.ChangeAccess("link:"+first, who, "", &store.Access{Admin: true, Bash: true, Guilds: []int64{group}, Harness: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	if again := back(true); again != first {
		t.Fatalf("link %s then %s", first, again)
	}
	a.s.linkOrigin = strings.Replace(a.base, "127.0.0.1", "localhost", 1)
	if a.s.linkOrigin == a.base {
		t.Fatal("no other address")
	}
	second := back(false)
	m, err := b.s.st.AccessList("link:" + second)
	if second != first || err != nil || !m.Users[who].Admin || m.Users[who].All || !slices.Equal(m.Users[who].Guilds, []int64{group}) || !slices.Equal(m.Users[who].Harness, []string{"claude"}) {
		t.Fatalf("link %s then %s, roster %+v %v", first, second, m, err)
	}
	if n := len(b.s.links.List()); n != 1 {
		t.Fatalf("%d links to one Iridium", n)
	}
}
