package server

import (
	"context"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Two logins with different GitHub accounts are bound with one of them chosen, the pair's on both
// nodes after (kumo, 2026-12-22, #277); with the same account, or one alone, nothing is asked.
func TestBindGitHubChoice(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	aMe, bMe := a.s.personID(a.s.meID()), b.s.personID(b.s.meID())
	keep := func(l *live, who, login string, id int64) {
		t.Helper()
		if err := l.s.st.PutGitHub(store.GitHub{Member: who, Login: login, ID: id}, "tok-"+login); err != nil {
			t.Fatal(err)
		}
	}
	keep(a, aMe, "octo-a", 1)
	keep(b, bMe, "octo-b", 2)
	acts := func(l *live, h gate.Identity) string {
		t.Helper()
		g, _, errs := l.s.resolveHolderGitHub(context.Background(), h, true)
		if len(errs) > 0 {
			t.Fatalf("%s: %v", l.s.self, errs)
		}
		return g.token
	}
	need := "bind:" + a.s.self + ":" + a.s.meID()

	if code := b.do("web", "GET", "/v1/internal/binds/github?there="+aMe, nil, nil); code != 404 {
		t.Fatalf("not asked: %d", code)
	}
	a.want(200, "web", "POST", "/v1/internal/binds", api.NewBind{There: bMe}, nil)
	// Asked: which account it is is told, its token is not.
	var g api.BindGitHub
	b.want(200, "web", "GET", "/v1/internal/binds/github?there="+aMe, nil, &g)
	if g.Here == nil || g.There == nil || g.Here.Login != "octo-b" || g.There.Login != "octo-a" {
		t.Fatalf("the two accounts: %+v", g)
	}
	if _, ok, _, err := a.s.lookupGitHubForPeer(b.s.self, a.s.meID(), true); ok || err == nil {
		t.Fatal("a token told before they are bound")
	}
	var e api.Error
	if code := b.do("web", "POST", "/v1/internal/needs/"+need, api.NeedAnswer{Allow: true}, &e); code != 409 || e.Code != "github_choice" {
		t.Fatalf("bound with none chosen: %d %+v", code, e)
	}
	if code := b.do("web", "POST", "/v1/internal/needs/"+need, api.NeedAnswer{Allow: true, GitHubNode: "elsewhere"}, &e); code != 400 && code != 422 {
		t.Fatalf("a node not of the pair: %d %+v", code, e)
	}
	b.want(200, "web", "POST", "/v1/internal/needs/"+need, api.NeedAnswer{Allow: true, GitHubNode: a.s.self}, nil)
	for _, l := range []*live{a, b} {
		if p, ok := l.s.boundOf(aMe); !ok || p.GitHubNode != a.s.self {
			t.Fatalf("%s: the pair: %+v", l.s.self, p)
		}
	}
	ha, hb := a.s.webWho(a.s.meID(), meName), b.s.webWho(b.s.meID(), meName)
	if x, y := acts(a, ha), acts(b, hb); x != "tok-octo-a" || y != "tok-octo-a" {
		t.Fatalf("A's chosen: %q at A, %q at B", x, y)
	}
	// The other chosen, at A: both nodes', the name and face as they were.
	was, _ := b.s.boundOf(bMe)
	a.want(200, "web", "PUT", "/v1/internal/binds/looks", api.BindLooks{There: bMe, GitHubNode: b.s.self}, nil)
	if p, _ := b.s.boundOf(bMe); p.GitHubNode != b.s.self || p.NameNode != was.NameNode || p.FaceNode != was.FaceNode {
		t.Fatalf("B's: %+v", p)
	}
	if x, y := acts(a, ha), acts(b, hb); x != "tok-octo-b" || y != "tok-octo-b" {
		t.Fatalf("B's chosen: %q at A, %q at B", x, y)
	}
	// Another look set keeps it.
	a.want(200, "web", "PUT", "/v1/internal/binds/looks", api.BindLooks{There: bMe, NameNode: b.s.self}, nil)
	if p, _ := b.s.boundOf(bMe); p.GitHubNode != b.s.self {
		t.Fatalf("lost by a name set: %+v", p)
	}

	// The page of B's settings at A: the GitHub of the login bound there is one's own to change.
	back, _ := b.s.links.ByApp(a.s.self)
	if err := b.s.st.ChangeAccess("link:"+back.ID, aMe, "", &store.Access{Admin: true, Bash: true, All: true, Harness: []string{"*"}}); err != nil {
		t.Fatal(err)
	}
	at := "/v1/internal/nodes/" + b.s.self + "/settings/github"
	var list api.GitHubList
	if a.want(200, "web", "GET", at, nil, &list); list.Mine != bMe {
		t.Fatalf("one's own at B: %+v", list)
	}
	a.want(200, "web", "DELETE", at, nil, nil)
	if _, _, ok, _ := b.s.st.GitHubToken(bMe); ok {
		t.Fatal("still bound at B")
	}
	// The one chosen gone, the other's is used.
	if x := acts(b, hb); x != "tok-octo-a" {
		t.Fatalf("the chosen one unbound: %q", x)
	}
}

func TestBindSameGitHub(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	for _, l := range []*live{a, b} {
		if err := l.s.st.PutGitHub(store.GitHub{Member: l.s.personID(l.s.meID()), Login: "octo", ID: 1}, "tok"); err != nil {
			t.Fatal(err)
		}
	}
	a.want(200, "web", "POST", "/v1/internal/binds", api.NewBind{There: b.s.personID(b.s.meID())}, nil)
	b.want(200, "web", "POST", "/v1/internal/needs/bind:"+a.s.self+":"+a.s.meID(), api.NeedAnswer{Allow: true}, nil)
}
