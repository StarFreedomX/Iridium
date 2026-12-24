package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// applied is a desktop app's side of an application.
type applied struct {
	l            *live
	id, secret   string
	code, denied string // the code shown; why it was refused at once
}

func (l *live) apply(secret string, a webapp.Ask) (*applied, int) {
	l.t.Helper()
	sum := sha256.Sum256([]byte(secret))
	var out struct {
		ID, Code, NameError string
		Asked               bool
	}
	code := l.public("POST", "/_ir/api/app/start", "", map[string]any{"name": "box-of-" + a.Name, "verifier": base64.RawURLEncoding.EncodeToString(sum[:]), "ask": a}, &out)
	if code == 200 && (!out.Asked || len(out.Code) != 4) {
		l.t.Fatalf("asked: %+v", out)
	}
	return &applied{l: l, id: out.ID, secret: secret, code: out.Code, denied: out.NameError}, code
}

type appliedState struct {
	Status, Ticket, Name, Who string
	Member                    bool
	By                        webapp.AskPerson
	Link                      *webapp.AskLink
}

func (a *applied) poll(secret string) (st appliedState, code int) {
	a.l.t.Helper()
	code = a.l.public("POST", "/_ir/api/app/poll", "", map[string]string{"id": a.id, "secret": secret, "name": "box"}, &st)
	return st, code
}

func (l *live) logIn(ticket string) *browser {
	l.t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	b := &browser{l: l, key: k}
	if code := b.do("POST", "/_ir/api/app/finish", map[string]any{"ticket": ticket, "key": base64.RawURLEncoding.EncodeToString(der)}, nil); code != 200 {
		l.t.Fatalf("finish: %d", code)
	}
	return b
}

// 申请连接: one with no login applies from the desktop app; an admin here answers, a guest or an
// agent does not. What was applied for is given to the holder of the secret alone: a login of the
// class the answer says, the Iridium of the applicant an app here owned by who allowed it.
func TestConnectAsk(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	var inv api.Invite
	l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "kumo", Admin: true}, &inv)
	kumo := enter(l, inv.URL)
	l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "pad"}, &inv)
	pad := enter(l, inv.URL)

	// 允许申请 off, as at first: the application is kept, among no one's requests and seen by an
	// admin alone, and is not allowed, only deleted.
	a, _ := l.apply("ran's", webapp.Ask{Name: "ran", Way: "use"})
	var quiets api.Needs
	if kumo.do("GET", "/v1/internal/needs", nil, &quiets); len(quiets.Pending) != 0 || len(quiets.Applied) != 1 {
		t.Fatalf("applied with it off: %+v", quiets)
	}
	quiet := "/v1/internal/needs/" + quiets.Applied[0].ID
	quiets = api.Needs{}
	if pad.do("GET", "/v1/internal/needs", nil, &quiets); len(quiets.Applied) != 0 {
		t.Fatalf("told to a guest: %+v", quiets)
	}
	if code := kumo.do("POST", quiet, api.NeedAnswer{Allow: true}, nil); code != 409 {
		t.Fatalf("allowed with it off: %d", code)
	}
	on := true
	if code := pad.do("PUT", "/v1/internal/settings", api.SettingsPatch{Apply: &on}, nil); code != 403 {
		t.Fatalf("turned on by a guest: %d", code)
	}
	if code := kumo.do("POST", quiet, api.NeedAnswer{}, nil); code != 200 {
		t.Fatalf("deleted: %d", code)
	}
	if st, _ := a.poll("ran's"); st.Status != "denied" {
		t.Fatalf("deleted: %+v", st)
	}
	l.want(200, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{Apply: &on}, nil)

	if a, code := l.apply("s", webapp.Ask{Name: "KUMO", Way: "use"}); code != 409 || a.denied != "taken" {
		t.Fatalf("a taken name: %d %q", code, a.denied)
	}
	if _, code := l.apply("s", webapp.Ask{Name: "ran", Way: "share"}); code != 400 {
		t.Fatalf("sharing no node: %d", code)
	}

	// A login alone, given nothing.
	a, _ = l.apply("ran's", webapp.Ask{Name: "ran", Way: "use", OS: "darwin"})
	n := l.pending()
	if n.Kind != api.NeedConnect || n.Name != "ran" || n.Code != a.code || n.Connect == nil || *n.Connect != (api.ConnectAsk{Way: "use", Computer: "box-of-ran", OS: "darwin"}) {
		t.Fatalf("the card: %+v %+v", n, n.Connect)
	}
	if st, code := a.poll("ran's"); code != 200 || st.Status != "pending" {
		t.Fatalf("poll: %d %+v", code, st)
	}
	if _, code := a.poll("another's"); code != 404 {
		t.Fatalf("poll with no secret: %d", code)
	}
	path := "/v1/internal/needs/" + n.ID
	l.want(403, "agent", "POST", path, api.NeedAnswer{Allow: true}, nil)
	if code := pad.do("POST", path, api.NeedAnswer{Allow: true}, nil); code != 403 {
		t.Fatalf("answered by a guest: %d", code)
	}
	if code := kumo.do("POST", path, api.NeedAnswer{Allow: true}, nil); code != 200 {
		t.Fatalf("allow: %d", code)
	}
	if code := kumo.do("POST", path, api.NeedAnswer{Allow: true, Member: true}, nil); code != 422 {
		t.Fatalf("answered twice: %d", code)
	}
	st, _ := a.poll("ran's")
	if st.Status != "allowed" || st.Ticket == "" || st.Link != nil || st.Name != "ran" || st.By.Name != "kumo" {
		t.Fatalf("allowed: %+v", st)
	}
	var me api.Me
	if l.logIn(st.Ticket).do("GET", "/v1/internal/me", nil, &me); me.Name != "ran" || me.Admin || me.Bash {
		t.Fatalf("ran: %+v", me)
	}
	if _, code := a.poll("ran's"); code != 404 {
		t.Fatalf("poll once received: %d", code)
	}

	// By a login page: its browser on the card in a computer's place; the login a browser's.
	page := func(way string) (*applied, int) {
		sum := sha256.Sum256([]byte("lan's"))
		a := &applied{l: l, secret: "lan's"}
		var out struct{ ID, Code string }
		code := l.public("POST", "/_ir/api/app/start", "", map[string]any{"device": true, "verifier": base64.RawURLEncoding.EncodeToString(sum[:]), "ask": webapp.Ask{Name: "lan", Way: way, OS: "darwin", Node: gate.NewID(10)}}, &out)
		a.id, a.code = out.ID, out.Code
		return a, code
	}
	if _, code := page("both"); code != 400 {
		t.Fatalf("a page shares a computer: %d", code)
	}
	a, _ = page("use")
	if n = l.pending(); n.Name != "lan" || n.Code != a.code || n.Connect == nil || *n.Connect != (api.ConnectAsk{Way: "use", Page: true}) {
		t.Fatalf("the page's card: %+v %+v", n, n.Connect)
	}
	if code := kumo.do("POST", "/v1/internal/needs/"+n.ID, api.NeedAnswer{Allow: true}, nil); code != 200 {
		t.Fatalf("allow: %d", code)
	}
	st, _ = a.poll("lan's")
	lan := l.logIn(st.Ticket)
	if lan.do("GET", "/v1/internal/me", nil, &me); me.Name != "lan" || me.Admin || me.Bash {
		t.Fatalf("lan: %+v", me)
	}
	for _, s := range l.s.web().Devices(me.Login, "") {
		if s.App {
			t.Fatalf("lan's browser is told as the app: %+v", s)
		}
	}

	// Both, a Member: its login, and its Iridium an app here.
	node := gate.NewID(10)
	a, _ = l.apply("chen's", webapp.Ask{Name: "chen", Way: "both", Node: node})
	if code := kumo.do("POST", "/v1/internal/needs/"+l.pending().ID, api.NeedAnswer{Allow: true, Member: true}, nil); code != 200 {
		t.Fatalf("allow: %d", code)
	}
	first, _ := a.poll("chen's")
	st, _ = a.poll("chen's") // the app started again before it had it all
	if st.Link == nil || st.Link.Node != l.s.self || st.Link.Token == "" || st.Link.Token == first.Link.Token || st.By.ID == "" || st.Who == "" || !st.Member {
		t.Fatalf("both: %+v", st)
	}
	if info, ok := l.s.gate().Endpoint(node); !ok || !isNode(info) || info.Owner == "" || l.s.personID(info.Owner) != st.By.ID {
		t.Fatalf("its Iridium: %+v", info)
	}
	if l.logIn(st.Ticket).do("GET", "/v1/internal/me", nil, &me); me.Name != "chen" || !me.Admin || !me.Bash || me.All {
		t.Fatalf("chen: %+v", me)
	}

	// One linked here is never renewed by whoever says its ID.
	if _, code := l.apply("x", webapp.Ask{Name: "ran", Way: "share", Node: node}); code != 409 {
		t.Fatalf("a node linked here: %d", code)
	}

	// Shared alone: no login is made. Taken back, it waits no more.
	other := gate.NewID(10)
	a, _ = l.apply("orin's", webapp.Ask{Name: "orin", Way: "share", Node: other})
	l.want(200, "socket", "POST", "/v1/internal/needs/"+l.pending().ID, api.NeedAnswer{Allow: true}, nil)
	if st, _ = a.poll("orin's"); st.Status != "allowed" || st.Ticket != "" || st.Link == nil {
		t.Fatalf("share: %+v", st)
	}
	if _, err := l.s.web().CheckLoginName("orin"); err != nil {
		t.Fatalf("a login was made: %v", err)
	}
	a, _ = l.apply("yakumo's", webapp.Ask{Name: "yakumo", Way: "use"})
	if code := l.public("POST", "/_ir/api/app/close", "", map[string]string{"id": a.id, "secret": "x"}, nil); code != 404 {
		t.Fatalf("closed with no secret: %d", code)
	}
	l.public("POST", "/_ir/api/app/close", "", map[string]string{"id": a.id, "secret": a.secret}, nil)
	var ns api.Needs
	if l.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns); len(ns.Pending) != 0 {
		t.Fatalf("taken back: %+v", ns.Pending)
	}
	a, _ = l.apply("yakumo's", webapp.Ask{Name: "yakumo", Way: "use"})
	l.want(200, "socket", "POST", "/v1/internal/needs/"+l.pending().ID, api.NeedAnswer{}, nil)
	if st, _ = a.poll("yakumo's"); st.Status != "denied" || st.Ticket != "" {
		t.Fatalf("denied: %+v", st)
	}
}
