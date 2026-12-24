package server

import (
	"net/url"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A Member by the Link row reads and changes the other Iridium's settings through this one; one with
// no such row is refused there.
func TestNodeSettings(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	back, ok := b.s.links.ByApp(a.s.self)
	if !ok {
		t.Fatal("missing B -> A link")
	}
	who := a.s.self + "/" + a.s.meID()
	link, ok := a.s.links.ByApp(b.s.self)
	if !ok {
		t.Fatal("missing A -> B link")
	}
	grant := func(g store.Access) {
		t.Helper()
		if err := b.s.st.ChangeAccess("link:"+back.ID, who, "", &g); err != nil {
			t.Fatal(err)
		}
	}
	at := "/v1/internal/nodes/" + b.s.self + "/settings/"
	reads := []string{"settings", "storage", "quota", "public", "machines/host/access", "guilds"}

	grant(store.Access{Harness: []string{"claude"}})
	for _, p := range reads {
		if code := a.do("web", "GET", at+p, nil, nil); code != 403 {
			t.Errorf("%s with no Member row: %d, want 403", p, code)
		}
	}
	var me api.Me
	a.want(200, "web", "GET", at+"me", nil, &me)
	if me.Admin || me.Bash {
		t.Fatalf("me with no Member row: %+v", me)
	}

	grant(store.Access{Admin: true, Bash: true})
	for _, p := range append(reads, "secrets", "actors", "agents", "roles", "github", "update") {
		if code := a.do("web", "GET", at+p, nil, nil); code != 200 {
			t.Errorf("%s as a Member: %d, want 200", p, code)
		}
	}
	a.want(200, "web", "GET", at+"me", nil, &me)
	if !me.Admin || !me.Bash || me.Master || me.App != a.s.self || me.Login != a.s.meID() {
		t.Fatalf("me as a Member: %+v", me)
	}
	silent := b.addGuest("SilentAlice")
	var apps api.Apps
	a.want(200, "web", "GET", at+"apps", nil, &apps)
	if !apps.Full || apps.OwnName != b.s.ownName() || !strings.Contains(string(mustJSON(apps.Logins)), silent) || len(apps.Links) == 0 {
		t.Fatalf("apps as a Member: %+v", apps)
	}
	var shared api.Apps
	if code := b.asLogin(link.Token, a.s.meID(), "GET", "/v1/internal/apps?channel=nosuch", nil, &shared); code != 200 || shared.Full {
		t.Fatal("a channel's + got the whole list")
	}

	// What a Member changes in B's own page is changed from here, by this login.
	a.want(200, "web", "PUT", at+"settings", map[string]string{"idleReap": "5m"}, nil)
	if got := b.s.settingsFor(caller{Identity: b.s.webWho(b.s.meID(), "")}).IdleReap; got != "5m" {
		t.Errorf("idleReap there: %q", got)
	}
	other := b.s.self + "/" + silent
	a.want(200, "web", "PUT", at+"machines/host/access/"+url.PathEscape(other), map[string]any{"admin": true, "bash": true}, nil)
	if g := b.s.can(b.s.webWho(silent, ""), store.Host); !g.Admin || !g.Bash {
		t.Errorf("made a Member from here: %+v", g)
	}
	a.want(200, "web", "DELETE", at+"machines/host/access/"+url.PathEscape(other), nil, nil)
	var made api.App
	var tok api.AppToken
	a.want(200, "web", "POST", at+"apps", api.NewApp{Name: "FarBot"}, &made)
	a.want(200, "web", "POST", at+"apps/"+made.ID+"/token", nil, &tok)
	if info, ok := b.s.gate().Endpoint(made.ID); !ok || info.Owner != b.s.hostMasterLogin() || tok.Token == "" || !info.Token {
		t.Errorf("a Bot made and connected from here: %+v %v", info, ok)
	}
	a.want(200, "web", "DELETE", at+"apps/"+made.ID+"/token", nil, nil)
	if info, _ := b.s.gate().Endpoint(made.ID); info.Token {
		t.Errorf("its program taken away from here: %+v", info)
	}
	if code := a.do("web", "PUT", at+"machines/host/master", map[string]string{"who": other}, nil); code != 403 {
		t.Errorf("the Master from here: %d, want 403", code)
	}
	// Its own ID is what they are by; the same login's other calls there are a Link person's still.
	if code := b.asLogin(link.Token, a.s.meID(), "PUT", "/v1/internal/settings", map[string]string{"idleReap": "6m"}, nil); code != 403 {
		t.Errorf("not by the settings: %d, want 403", code)
	}

	// Only the settings' routes.
	for _, p := range []string{"sessions", "folders", "github/../sessions", "apps/x/logins/y/avatar"} {
		if code := a.do("web", "GET", at+p, nil, nil); code != 404 && code != 307 {
			t.Errorf("%s: %d, want 404", p, code)
		}
	}

	// The row taken away, nothing more is.
	grant(store.Access{Harness: []string{"claude"}})
	if code := a.do("web", "PUT", at+"settings", map[string]string{"idleReap": "7m"}, nil); code != 403 {
		t.Errorf("no Member any more: %d, want 403", code)
	}
}

// By its page of these settings a Link's Member is let past every guard a Member of this Iridium
// (S of accessTable) is, and past none it is not.
func TestLinkMemberSettingsTable(t *testing.T) {
	t.Parallel()
	w := newAccessWorldAs(t, true)
	w.roles()
	// S's groups too: every one.
	g := store.Access{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}
	if err := w.l.s.st.ChangeAccess("link:peerlink", w.l.s.loginID(w.peer.App.ID, "mio"), "", &g); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, route := range routesOf() {
		method, p, _ := strings.Cut(route, " ")
		row := accessTable[route]
		if !settingsPath(strings.TrimPrefix(p, "internal/")) || row.own || row.skip || strings.HasPrefix(p, "internal/me/logins/") { // me/logins: an app's TOKEN's own
			continue
		}
		want := "no"
		if strings.Contains(row.who, "S") {
			want = "ok"
		}
		for _, k := range []byte("SE") {
			if k == 'E' && method != "GET" && strings.Contains(p, "/passkeys/{") { // on its own page alone (kumo, 2026-12-22)
				want = "no"
			}
			if k == 'E' && method != "GET" && (p == "internal/github" || p == "internal/github/device") { // no login here is bound to it (TestBindGitHubChoice)
				want = "no"
			}
			if k == 'E' && method != "GET" && p == "internal/agents/{agent}/avatar" { // peerlink offers no agents (TestRoleLinkChainAndAccess covers offered vs unshared)
				want = "no"
			}
			tg := w.targets(k, p, row)[0]
			body, ctype := w.body(k, row, tg)
			if method == "GET" {
				body = nil
			}
			code, raw := w.do(k, method, "/v1/"+w.fill(k, method, p, tg, row), body, ctype)
			if got := outcome(code, raw, row.nf); got != want {
				t.Errorf("%s by %c: %d %s, want %s: %.200s", route, k, code, got, want, raw)
			}
		}
		n++
	}
	if n < 40 {
		t.Fatalf("only %d routes", n)
	}
}
