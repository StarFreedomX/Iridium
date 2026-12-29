package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

func vtMakeRoom(t *testing.T, l *live, name string) (int64, string, string) {
	t.Helper()
	g, err := l.s.st.AddWorkspace(name, filepath.Join(l.work, name))
	if err != nil {
		t.Fatal(err)
	}
	var ch satori.Channel
	l.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": name}, "_data": map[string]any{"cwd": atHost(l.work)}}, &ch)
	if err := l.s.st.Assign(ch.ID, g, true); err != nil {
		t.Fatal(err)
	}
	l.want(200, "socket", "POST", "/v1/internal/channels/"+ch.ID+"/members", api.NewMember{Agent: api.AgentClaude}, nil)
	return g, ch.ID, l.agentOf(ch.ID)
}

func vtSatCall(t *testing.T, l *live, as, method string, body any, out any) (int, string) {
	t.Helper()
	code, raw := l.irSatori(as, "", method, body, out)
	return code, raw
}

func vtWaitLinkOnline(t *testing.T, from, to *live) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if from.s.nodeOnline(to.s.self) {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("link %s -> %s not online", from.s.ownName(), to.s.ownName())
		}
	}
}

func vtWaitAccessSync(t *testing.T, on *live, from *live, check func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if check() {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("access sync from %s to %s timed out", from.s.ownName(), on.s.ownName())
		}
	}
}

func TestVisitorTurnThreeNodeMatrix(t *testing.T) {
	a, b, c, d := start(t), start(t), start(t), start(t)
	pairNamed(t, a, b, "Bravo", "Alpha")
	pairNamed(t, c, b, "Bravo2", "Charlie")
	pairNamed(t, d, c, "Charlie2", "Delta")
	vtWaitLinkOnline(t, b, a)
	vtWaitLinkOnline(t, b, c)
	vtWaitLinkOnline(t, c, d)

	full := api.MachineGrant{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}
	x := b.addPanel("kumo")
	u := a.addPanel("ulla")
	me := a.s.meID()

	lab, _ := a.s.links.Of(b.s.self)
	lba, _ := b.s.links.Of(a.s.self)
	lbc, _ := b.s.links.Of(c.s.self)
	lcb, _ := c.s.links.Of(b.s.self)
	ldc, _ := d.s.links.Of(c.s.self)

	ga, cha, _ := vtMakeRoom(t, a, "groupA")
	gc, chc, agc := vtMakeRoom(t, c, "groupC")
	_, _, _ = vtMakeRoom(t, d, "groupD")
	_, chBound, sidBound := vtMakeRoom(t, b, "bBound")
	gUn, chUn, sidUn := vtMakeRoom(t, b, "bUn")

	a.want(200, "socket", "PUT", grantPath("link:"+lab, b.s.personID(x)), full, nil)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x)), full, nil)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, a.s.personID(u)), api.MachineGrant{Admin: true, Bash: true, Guilds: []int64{gc}, Harness: []string{api.AllHarness}}, nil)
	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(me)), api.MachineGrant{Guilds: []int64{gUn}, Harness: []string{api.AllHarness}}, nil)
	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(u)), api.MachineGrant{Guilds: []int64{gUn}, Harness: []string{api.AllHarness}}, nil)
	d.want(200, "socket", "PUT", grantPath("link:"+ldc, a.s.personID(me)), full, nil)
	if err := b.s.setHostAccess(x, store.Access{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}); err != nil {
		t.Fatal(err)
	}
	b.s.st.Assign(chBound, gUn, true)
	bindLogins(t, b, x, a, me)
	vtWaitAccessSync(t, b, c, func() bool {
		v, ok := b.s.receivedAccess.Load(c.s.self)
		return ok && len(v.(api.LinkAccess).Offered) > 0 && v.(api.LinkAccess).All
	})

	sb, su := b.watchTurn(sidBound), b.watchTurn(sidUn)
	a.wantSat(200, "web", "message.create", map[string]string{"channel_id": b.s.self + "/" + chBound, "content": "@" + b.s.ch.ShownIn(chBound, sidBound) + " go HOLD"}, nil)
	wantRunningHolders(t, sb, a.s.personID(me))
	if code := a.satAs(u, "message.create", map[string]string{"channel_id": b.s.self + "/" + chUn, "content": "@" + b.s.ch.ShownIn(chUn, sidUn) + " go HOLD"}, nil); code != 200 {
		t.Fatalf("unbound speak: %d", code)
	}
	wantRunningHolders(t, su, a.s.personID(u))

	asB := "agent-in:" + sidBound
	asU := "agent-in:" + sidUn
	wantGC := c.s.self + "/" + jsonNumber(gc)
	wantChC := c.s.self + "/" + chc
	wantAgC := c.s.self + "/" + agc

	// Bound visitor turn: reads/writes C, choices/templates/appearances/quota/apps/HERE add far all succeed with real content.
	var gl satori.List[satori.Guild]
	if code, raw := vtSatCall(t, b, asB, "guild.list", map[string]any{}, &gl); code != 200 || !slices.ContainsFunc(gl.Data, func(g satori.Guild) bool { return g.ID == wantGC }) {
		t.Fatalf("bound guild.list missing %s: %d %s", wantGC, code, raw)
	}
	var cl satori.List[satori.Channel]
	if code, raw := vtSatCall(t, b, asB, "channel.list", map[string]any{}, &cl); code != 200 || !slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantChC }) {
		t.Fatalf("bound channel.list missing %s: %d %s", wantChC, code, raw)
	}
	var created satori.Channel
	if code, raw := vtSatCall(t, b, asB, "channel.create", map[string]any{"guild_id": wantGC, "data": map[string]any{"name": "made-bound"}}, &created); code != 200 || !strings.HasPrefix(created.ID, c.s.self+"/") {
		t.Fatalf("bound channel.create on C: %d %s", code, raw)
	}
	if code, raw := vtSatCall(t, b, asB, "channel.update", map[string]any{"channel_id": created.ID, "data": map[string]any{"name": "renamed-bound"}}, nil); code != 200 {
		t.Fatalf("bound channel.update on C: %d %s", code, raw)
	}
	var gotCh satori.Channel
	if code, raw := vtSatCall(t, b, asB, "channel.get", map[string]any{"channel_id": created.ID}, &gotCh); code != 200 || gotCh.Name != "renamed-bound" {
		t.Fatalf("bound channel.get renamed: %d %+v %s", code, gotCh, raw)
	}
	for _, path := range []string{
		"/v1/internal/channels/" + url.PathEscape(wantChC) + "/members",
		"/v1/internal/channels/" + url.PathEscape(wantChC) + "/profile",
		"/v1/internal/channels/" + url.PathEscape(wantChC) + "/scripts",
		"/v1/internal/templates?node=" + url.QueryEscape(c.s.self),
		"/v1/internal/appearances?node=" + url.QueryEscape(c.s.self),
		"/v1/internal/agents/claude/choices?node=" + url.QueryEscape(c.s.self),
		"/v1/internal/sessions/" + url.PathEscape(wantAgC) + "/quota",
	} {
		var raw string
		if code := b.do(asB, "GET", path, nil, &raw); code != 200 {
			t.Fatalf("bound GET %s: %d %s", path, code, raw)
		}
	}
	var apps api.Apps
	b.want(200, asB, "GET", "/v1/internal/apps", nil, &apps)
	if idx := slices.IndexFunc(apps.Apps, func(ap api.App) bool { return ap.ID == c.s.self }); idx < 0 || apps.Apps[idx].LinkGrant == nil || len(apps.Apps[idx].Shares) == 0 {
		t.Fatalf("bound GET apps missing C LinkGrant/Shares: %+v", apps.Apps)
	}
	var farMS api.ChannelMembers
	b.want(200, asB, "POST", "/v1/internal/channels/"+chBound+"/members", api.NewMember{Node: c.s.self, Agent: api.AgentClaude, Nick: "fromB"}, &farMS)
	if !slices.ContainsFunc(farMS.Members, func(m api.ChannelMember) bool { return m.Node == c.s.self && m.Shown == "fromB" }) {
		t.Fatalf("bound HERE add far missing C member: %+v", farMS.Members)
	}

	// 4th node D (A -> B -> C -> D) is refused with fourth_hop_refused.
	oid, _ := b.s.originOf(sidBound)
	as4 := b.s.linkLogin(caller{Identity: oid, session: sidBound, agent: true, via: a.s.self}, c.s.self)
	req4, _ := http.NewRequest(http.MethodGet, "/v1/internal/files?path="+url.QueryEscape(place.Join(place.At("", c.s.nodeName(d.s.self)), d.work)), nil)
	resp4, err := b.s.linkc.Send(t.Context(), lbc, &as4, req4)
	if err != nil {
		t.Fatalf("4th node D send: %v", err)
	}
	dRawBytes, _ := io.ReadAll(resp4.Body)
	resp4.Body.Close()
	if resp4.StatusCode != 403 || !strings.Contains(string(dRawBytes), "fourth_hop_refused") {
		t.Fatalf("4th node D want 403 fourth_hop_refused, got %d %s", resp4.StatusCode, string(dRawBytes))
	}
	// B's own decline, settings, and storage remain refused without "do it in person" or "can give".
	for _, req := range []struct {
		method, path string
		ownSetting   bool
	}{
		{"POST", "/v1/internal/nodes/" + url.PathEscape(c.s.self) + "/guilds/" + json.Number("1").String() + "/decline", false},
		{"GET", "/v1/internal/settings", true},
		{"PUT", "/v1/internal/settings", true},
	} {
		var raw string
		code := b.do(asB, req.method, req.path, nil, &raw)
		if code != 403 || strings.Contains(raw, "do it in person") || strings.Contains(raw, "can give") {
			t.Fatalf("bound B-only %s %s: want 403 without 'do it in person' or 'can give', got %d %s", req.method, req.path, code, raw)
		}
		if req.ownSetting && (!strings.Contains(raw, "own setting") || !strings.Contains(raw, b.s.ownName()) || !strings.Contains(raw, b.s.nodeName(a.s.self))) {
			t.Fatalf("bound B-only %s %s: want own-setting switch guidance naming %s and %s, got %s", req.method, req.path, b.s.ownName(), b.s.nodeName(a.s.self), raw)
		}
	}
	var pplRaw string
	if code := b.do(asB, "PUT", "/v1/internal/channels/"+chBound+"/people/"+url.PathEscape(a.s.personID(u)), nil, &pplRaw); code != 403 || !strings.Contains(pplRaw, "do it in person") || strings.Contains(pplRaw, "own setting") {
		t.Fatalf("bound Admin B channel people: want 403 'do it in person' without 'own setting', got %d %s", code, pplRaw)
	}

	// Unbound visitor turn (no Bash on B): succeeds on C with explicit card, fails once removed.
	var uGL satori.List[satori.Guild]
	if code, raw := vtSatCall(t, b, asU, "guild.list", map[string]any{}, &uGL); code != 200 || !slices.ContainsFunc(uGL.Data, func(g satori.Guild) bool { return g.ID == wantGC }) {
		t.Fatalf("unbound guild.list missing %s: %d %s", wantGC, code, raw)
	}
	var uCL satori.List[satori.Channel]
	if code, raw := vtSatCall(t, b, asU, "channel.list", map[string]any{}, &uCL); code != 200 || !slices.ContainsFunc(uCL.Data, func(ch satori.Channel) bool { return ch.ID == wantChC }) {
		t.Fatalf("unbound channel.list missing %s: %d %s", wantChC, code, raw)
	}
	var uMS api.ChannelMembers
	b.want(200, asU, "POST", "/v1/internal/channels/"+chUn+"/members", api.NewMember{Node: c.s.self, Agent: api.AgentClaude, Nick: "fromU"}, &uMS)
	if !slices.ContainsFunc(uMS.Members, func(m api.ChannelMember) bool { return m.Node == c.s.self && m.Shown == "fromU" }) {
		t.Fatalf("unbound HERE add far missing C member: %+v", uMS.Members)
	}

	// Remove explicit card for u@A on C -> C refuses and disappears from lists.
	c.want(200, "socket", "DELETE", grantPath("link:"+lcb, a.s.personID(u)), nil, nil)
	vtWaitAccessSync(t, b, c, func() bool {
		var tmp satori.List[satori.Channel]
		code, _ := vtSatCall(t, b, asU, "channel.list", map[string]any{}, &tmp)
		return code == 200 && !slices.ContainsFunc(tmp.Data, func(ch satori.Channel) bool { return ch.ID == wantChC })
	})
	if code, raw := vtSatCall(t, b, asU, "channel.get", map[string]any{"channel_id": wantChC}, nil); (code != 403 && !(code == 422 && strings.Contains(raw, "no_such_session"))) || strings.Contains(raw, "do it in person") {
		t.Fatalf("unbound after C revoke channel.get: want 403 or 422 no_such_session without 'do it in person', got %d %s", code, raw)
	}

	// Unbound returning to home node A: Satori, HTTP, Sessions RPC, and term all return 403 with bind guidance (never 422 no_such_guild).
	homeG := a.s.self + "/" + jsonNumber(ga)
	homeCh := a.s.self + "/" + cha
	for _, tc := range []struct {
		method string
		body   any
	}{
		{"channel.create", map[string]any{"guild_id": homeG, "data": map[string]any{"name": "back"}}},
		{"channel.get", map[string]any{"channel_id": homeCh}},
		{"channel.list", map[string]any{"guild_id": homeG}},
	} {
		code, raw := vtSatCall(t, b, asU, tc.method, tc.body, nil)
		if code != 403 || !strings.Contains(raw, "bind accounts first") || strings.Contains(raw, "do it in person") {
			t.Fatalf("unbound home %s: want 403 with 'bind accounts first', got %d %s", tc.method, code, raw)
		}
	}
	var memRaw string
	if code := b.do(asU, "GET", "/v1/internal/channels/"+url.PathEscape(homeCh)+"/members", nil, &memRaw); code != 422 || !strings.Contains(memRaw, "no_such_session") {
		t.Fatalf("unbound home GET members: want 422 no_such_session, got %d %s", code, memRaw)
	}
	for _, req := range []struct{ method, path, body string }{
		{"PATCH", "/v1/internal/channels/" + url.PathEscape(homeCh), `{"intro":"no"}`},
		{"GET", "/v1/internal/sessions?node=" + url.QueryEscape(a.s.self), ""},
		{"POST", "/v1/internal/terms/run", `{"computer":"` + place.At("", b.s.nodeName(a.s.self)) + `","line":"echo hi"}`},
	} {
		var raw string
		var code int
		if req.body == "" {
			code = b.do(asU, req.method, req.path, nil, &raw)
		} else {
			code = b.do(asU, req.method, req.path, json.RawMessage(req.body), &raw)
		}
		if code != 403 || !strings.Contains(raw, "bind accounts first") || strings.Contains(raw, "do it in person") {
			t.Fatalf("unbound home %s %s: want 403 with 'bind accounts first', got %d %s", req.method, req.path, code, raw)
		}
	}
	// Unbound WITH Bash on B returning to A:
	// - when A grants B/host no group access: Satori channel ops return 403 with bind guidance (bare lists stay 200);
	// - when A grants B/host group ga: Satori channel ops return 200.
	var storRaw string
	if code := b.do(asU, "GET", "/v1/internal/storage", nil, &storRaw); code != 403 || !strings.Contains(storRaw, "can give") || !strings.Contains(storRaw, "Admin") || strings.Contains(storRaw, "own setting") || strings.Contains(storRaw, "do it in person") {
		t.Fatalf("unbound B storage: want 403 asking B Admin to grant Admin without 'own setting' or 'do it in person', got %d %s", code, storRaw)
	}
	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(u)), api.MachineGrant{Admin: true, Bash: true, Guilds: []int64{gUn}, Harness: []string{api.AllHarness}}, nil)
	a.want(200, "socket", "PUT", grantPath("link:"+lab, b.s.personID(gate.HostID)), api.MachineGrant{}, nil)
	if code, raw := vtSatCall(t, b, asU, "channel.list", map[string]any{}, nil); code != 200 {
		t.Fatalf("unbound bash bare channel.list: want 200, got %d %s", code, raw)
	}
	for _, tc := range []struct {
		method string
		body   any
	}{
		{"channel.list", map[string]any{"guild_id": homeG}},
		{"channel.create", map[string]any{"guild_id": homeG, "data": map[string]any{"name": "back-bash-denied"}}},
	} {
		code, raw := vtSatCall(t, b, asU, tc.method, tc.body, nil)
		if code != 403 || !strings.Contains(raw, "bind accounts first") || strings.Contains(raw, "do it in person") {
			t.Fatalf("unbound bash home no host grant %s: want 403 with 'bind accounts first', got %d %s", tc.method, code, raw)
		}
	}
	a.want(200, "socket", "PUT", grantPath("link:"+lab, b.s.personID(gate.HostID)), api.MachineGrant{Guilds: []int64{ga}, Harness: []string{api.AllHarness}}, nil)
	vtWaitAccessSync(t, b, a, func() bool {
		v, ok := b.s.receivedAccess.Load(a.s.self)
		if !ok {
			return false
		}
		for _, m := range v.(api.LinkAccess).Users {
			if m.Who == b.s.personID(gate.HostID) && slices.Contains(m.Guilds, ga) {
				return true
			}
		}
		return false
	})
	var backGL satori.List[satori.Guild]
	if code, raw := vtSatCall(t, b, asU, "guild.list", map[string]any{}, &backGL); code != 200 || !slices.ContainsFunc(backGL.Data, func(g satori.Guild) bool { return g.ID == homeG }) {
		t.Fatalf("unbound bash bare guild.list missing %s: %d %s", homeG, code, raw)
	}
	var backCL satori.List[satori.Channel]
	if code, raw := vtSatCall(t, b, asU, "channel.list", map[string]any{}, &backCL); code != 200 || !slices.ContainsFunc(backCL.Data, func(ch satori.Channel) bool { return ch.ID == homeCh }) {
		t.Fatalf("unbound bash bare channel.list missing %s: %d %s", homeCh, code, raw)
	}
	for _, tc := range []struct {
		method string
		body   any
	}{
		{"channel.list", map[string]any{"guild_id": homeG}},
		{"channel.create", map[string]any{"guild_id": homeG, "data": map[string]any{"name": "back-bash-ok"}}},
	} {
		if code, raw := vtSatCall(t, b, asU, tc.method, tc.body, nil); code != 200 {
			t.Fatalf("unbound bash home with host grant %s: want 200, got %d %s", tc.method, code, raw)
		}
	}
}

func jsonNumber(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestVisitorTurnMinimalTargetGrant(t *testing.T) {
	a, b, c := start(t), start(t), start(t)
	pairNamed(t, a, b, "Bravo", "Alpha")
	pairNamed(t, c, b, "Bravo2", "Charlie")
	vtWaitLinkOnline(t, b, a)
	vtWaitLinkOnline(t, b, c)

	x := b.addPanel("kumo")
	me := a.s.meID()
	g1, ch1, _ := vtMakeRoom(t, c, "g1")
	g2, ch2, _ := vtMakeRoom(t, c, "g2")
	gb, chB, sidB := vtMakeRoom(t, b, "bRoom")
	lba, _ := b.s.links.Of(a.s.self)
	lcb, _ := c.s.links.Of(b.s.self)
	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(me)), api.MachineGrant{Guilds: []int64{gb}, Harness: []string{api.AllHarness}}, nil)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x)), api.MachineGrant{Guilds: []int64{g1}, Harness: []string{"claude"}}, nil)
	bindLogins(t, b, x, a, me)
	vtWaitAccessSync(t, b, c, func() bool {
		v, ok := b.s.receivedAccess.Load(c.s.self)
		return ok && v.(api.LinkAccess).On && len(v.(api.LinkAccess).Users) > 0
	})

	sb := b.watchTurn(sidB)
	a.wantSat(200, "web", "message.create", map[string]string{"channel_id": b.s.self + "/" + chB, "content": "@" + b.s.ch.ShownIn(chB, sidB) + " go HOLD"}, nil)
	wantRunningHolders(t, sb, a.s.personID(me))
	as := "agent-in:" + sidB

	wantG1, wantG2 := c.s.self+"/"+jsonNumber(g1), c.s.self+"/"+jsonNumber(g2)
	wantCh1, wantCh2 := c.s.self+"/"+ch1, c.s.self+"/"+ch2
	var gl satori.List[satori.Guild]
	if code, raw := vtSatCall(t, b, as, "guild.list", map[string]any{}, &gl); code != 200 ||
		!slices.ContainsFunc(gl.Data, func(g satori.Guild) bool { return g.ID == wantG1 }) ||
		slices.ContainsFunc(gl.Data, func(g satori.Guild) bool { return g.ID == wantG2 }) {
		t.Fatalf("guild.list want only %s: %d %s", wantG1, code, raw)
	}
	var cl satori.List[satori.Channel]
	if code, raw := vtSatCall(t, b, as, "channel.list", map[string]any{}, &cl); code != 200 ||
		!slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantCh1 }) ||
		slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantCh2 }) {
		t.Fatalf("channel.list want only %s: %d %s", wantCh1, code, raw)
	}
	if code, raw := vtSatCall(t, b, as, "channel.get", map[string]any{"channel_id": wantCh1}, nil); code != 200 {
		t.Fatalf("allowed g1 channel.get: %d %s", code, raw)
	}
	if code, raw := vtSatCall(t, b, as, "channel.get", map[string]any{"channel_id": wantCh2}, nil); code != 422 || !strings.Contains(raw, "no_such_session") {
		t.Fatalf("denied g2 channel.get: want 422 no_such_session, got %d %s", code, raw)
	}
	var raw string
	if code := b.do(as, "GET", "/v1/internal/agents/claude/choices?node="+url.QueryEscape(c.s.self), nil, &raw); code != 200 {
		t.Fatalf("claude choices: %d %s", code, raw)
	}
	if code := b.do(as, "GET", "/v1/internal/agents/codex/choices?node="+url.QueryEscape(c.s.self), nil, &raw); code != 403 {
		t.Fatalf("codex choices: want 403, got %d %s", code, raw)
	}
	if code := b.do(as, "POST", "/v1/internal/channels/"+chB+"/members", api.NewMember{Node: c.s.self, Agent: api.AgentCodex, Nick: "noCodex"}, &raw); code != 403 {
		t.Fatalf("codex HERE add far: want 403, got %d %s", code, raw)
	}
	if code := b.do(as, "POST", "/v1/internal/channels/"+chB+"/members", api.NewMember{Node: c.s.self, Agent: api.AgentClaude, Cwd: place.Join(place.At("", b.s.nodeName(c.s.self)), filepath.Join(c.work, "custom")), Nick: "noCwd"}, &raw); code != 403 {
		t.Fatalf("custom cwd without C Bash/Admin: want 403, got %d %s", code, raw)
	}
	var ms api.ChannelMembers
	b.want(200, as, "POST", "/v1/internal/channels/"+chB+"/members", api.NewMember{Node: c.s.self, Agent: api.AgentClaude, Nick: "okClaude"}, &ms)
	if !slices.ContainsFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == c.s.self && m.Shown == "okClaude" }) {
		t.Fatalf("default cwd claude missing: %+v", ms.Members)
	}
}

func TestVisitorTurnMultiHolderRevocation(t *testing.T) {
	a, b, c := start(t), start(t), start(t)
	pairNamed(t, a, b, "Bravo", "Alpha")
	pairNamed(t, c, b, "Bravo2", "Charlie")
	vtWaitLinkOnline(t, b, a)
	vtWaitLinkOnline(t, b, c)

	x1, x2 := b.addPanel("x1"), b.addPanel("x2")
	u1, u2 := a.addPanel("u1"), a.addPanel("u2")
	g1, ch1, _ := vtMakeRoom(t, c, "g1")
	g2, ch2, _ := vtMakeRoom(t, c, "g2")
	gb, chB, sidB := vtMakeRoom(t, b, "bMix")
	lba, _ := b.s.links.Of(a.s.self)
	lcb, _ := c.s.links.Of(b.s.self)
	for _, u := range []string{u1, u2} {
		b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(u)), api.MachineGrant{Guilds: []int64{gb}, Harness: []string{api.AllHarness}}, nil)
	}
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x1)), api.MachineGrant{Guilds: []int64{g1}, Harness: []string{api.AllHarness}}, nil)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x2)), api.MachineGrant{Guilds: []int64{g2}, Harness: []string{api.AllHarness}}, nil)
	bindLogins(t, b, x1, a, u1)
	bindLogins(t, b, x2, a, u2)

	sb := b.watchTurn(sidB)
	a.satAs(u1, "message.create", map[string]string{"channel_id": b.s.self + "/" + chB, "content": "@" + b.s.ch.ShownIn(chB, sidB) + " go BUSY"}, nil)
	wantRunningHolders(t, sb, a.s.personID(u1))
	a.satAs(u2, "message.create", map[string]string{"channel_id": b.s.self + "/" + chB, "content": "@" + b.s.ch.ShownIn(chB, sidB) + " join BUSY"}, nil)
	wantRunningHolders(t, sb, a.s.personID(u1), a.s.personID(u2))

	as := "agent-in:" + sidB
	wantCh1, wantCh2 := c.s.self+"/"+ch1, c.s.self+"/"+ch2
	vtWaitAccessSync(t, b, c, func() bool {
		var cl satori.List[satori.Channel]
		code, _ := vtSatCall(t, b, as, "channel.list", map[string]any{}, &cl)
		return code == 200 &&
			slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantCh1 }) &&
			slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantCh2 })
	})
	if code, raw := vtSatCall(t, b, as, "channel.get", map[string]any{"channel_id": wantCh1}, nil); code != 200 {
		t.Fatalf("both active ch1: %d %s", code, raw)
	}
	if code, raw := vtSatCall(t, b, as, "channel.get", map[string]any{"channel_id": wantCh2}, nil); code != 200 {
		t.Fatalf("both active ch2: %d %s", code, raw)
	}

	// Revoke h2: only h1's G1 remains.
	c.want(200, "socket", "DELETE", grantPath("link:"+lcb, b.s.personID(x2)), nil, nil)
	vtWaitAccessSync(t, b, c, func() bool {
		var cl satori.List[satori.Channel]
		code, _ := vtSatCall(t, b, as, "channel.list", map[string]any{}, &cl)
		return code == 200 &&
			slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantCh1 }) &&
			!slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantCh2 })
	})
	if code, raw := vtSatCall(t, b, as, "channel.get", map[string]any{"channel_id": wantCh2}, nil); code != 422 || !strings.Contains(raw, "no_such_session") {
		t.Fatalf("after revoking h2 ch2: want 422 no_such_session, got %d %s", code, raw)
	}
	if code, raw := vtSatCall(t, b, as, "channel.get", map[string]any{"channel_id": wantCh1}, nil); code != 200 {
		t.Fatalf("after revoking h2 ch1: %d %s", code, raw)
	}

	// Revoke h1 too: all access stops.
	c.want(200, "socket", "DELETE", grantPath("link:"+lcb, b.s.personID(x1)), nil, nil)
	vtWaitAccessSync(t, b, c, func() bool {
		var cl satori.List[satori.Channel]
		code, _ := vtSatCall(t, b, as, "channel.list", map[string]any{}, &cl)
		return code == 200 && !slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantCh1 })
	})
	if code, raw := vtSatCall(t, b, as, "channel.get", map[string]any{"channel_id": wantCh1}, nil); code != 422 || !strings.Contains(raw, "no_such_session") {
		t.Fatalf("after revoking h1 ch1: want 422 no_such_session, got %d %s", code, raw)
	}
}

func TestVisitorTurnInflightRevokeAndEventsUnbind(t *testing.T) {
	t.Run("InFlightListUnbind", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s, p, localC := setupListPeer(t)
			peerInfo, _, err := s.gate().CreateApp("alpha", linkAppType)
			if err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			here := s.personID(localC.Login)
			there := s.loginID(peerInfo.ID, "me")
			if err := s.st.PutBind(store.Bind{Here: here, Peer: peerInfo.ID, There: there, State: store.BindBound}); err != nil {
				t.Fatal(err)
			}
			sid := "vt-inflight"
			s.noteOrigin(caller{Identity: gate.Identity{Node: true, App: peerInfo.ID, Login: "me", Self: s.self}}, sid, "")
			visC, valid := (satoriBackend{s}).irCaller(caller{Identity: s.identity(peerInfo.ID, "me", ""), session: sid, agent: true, socket: true})
			if !valid {
				t.Fatal("visitor not recognized")
			}
			b := satoriBackend{s}
			ran := false
			p.beforeReply = func() {
				ran = true
				_, _ = s.st.DropBind(here, there)
				s.bindsChanged(here, there)
			}
			if rows := b.RemoteChannels(t.Context(), visC, false); len(rows) > 0 {
				t.Fatalf("unbound in-flight returned rows: %+v", rows)
			}
			if !ran {
				t.Fatal("in-flight beforeReply callback did not run")
			}
			p.online = false
			s.remotes.forget(p.app)
			_ = s.st.PutBind(store.Bind{Here: here, Peer: peerInfo.ID, There: there, State: store.BindBound})
			s.bindsChanged(here, there)
			if rows := b.RemoteChannels(t.Context(), visC, false); len(rows) > 0 {
				t.Fatalf("stale late reply reached offline cache: %+v", rows)
			}
		})
	})

	t.Run("LiveEventsUnbindAndReconnect", func(t *testing.T) {
		a, b, c := start(t), start(t), start(t)
		pairNamed(t, a, b, "Bravo", "Alpha")
		pairNamed(t, c, b, "Bravo2", "Charlie")
		vtWaitLinkOnline(t, b, a)
		vtWaitLinkOnline(t, b, c)

		x := b.addPanel("kumo")
		me := a.s.meID()
		gc, chc, _ := vtMakeRoom(t, c, "liveC")
		gb, chB, sidB := vtMakeRoom(t, b, "bLive")
		lba, _ := b.s.links.Of(a.s.self)
		lcb, _ := c.s.links.Of(b.s.self)
		b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(me)), api.MachineGrant{Guilds: []int64{gb}, Harness: []string{api.AllHarness}}, nil)
		c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x)), api.MachineGrant{Guilds: []int64{gc}, Harness: []string{api.AllHarness}}, nil)
		bindLogins(t, b, x, a, me)
		vtWaitAccessSync(t, b, c, func() bool {
			v, ok := b.s.receivedAccess.Load(c.s.self)
			return ok && v.(api.LinkAccess).On && len(v.(api.LinkAccess).Users) > 0
		})

		sb := b.watchTurn(sidB)
		a.wantSat(200, "web", "message.create", map[string]string{"channel_id": b.s.self + "/" + chB, "content": "@" + b.s.ch.ShownIn(chB, sidB) + " go BUSY"}, nil)
		wantRunningHolders(t, sb, a.s.personID(me))
		as := "agent-in:" + sidB

		dialEvents := func() (<-chan satori.Event, func()) {
			t.Helper()
			ctx, cancel := context.WithCancel(t.Context())
			dctx, dcancel := context.WithTimeout(ctx, 5*time.Second)
			defer dcancel()
			hdr := http.Header{HeaderAgent: {"1"}, HeaderSession: {sidB}}
			conn, _, err := websocket.Dial(dctx, "ws://ir/v1/events", &websocket.DialOptions{HTTPClient: b.sock, HTTPHeader: hdr})
			if err != nil {
				cancel()
				t.Fatalf("dial /v1/events: %v", err)
			}
			raw, _ := json.Marshal(map[string]any{"op": satori.OpIdentify, "body": satori.Identify{}})
			if err := conn.Write(dctx, websocket.MessageText, raw); err != nil {
				conn.CloseNow()
				cancel()
				t.Fatal(err)
			}
			ws := &satoriWS{t: t, c: conn}
			if op, err := ws.read(nil); err != nil || op != satori.OpReady {
				conn.CloseNow()
				cancel()
				t.Fatalf("READY: %d %v", op, err)
			}
			ch := make(chan satori.Event, 128)
			go func() {
				defer close(ch)
				for {
					_, data, err := conn.Read(ctx)
					if err != nil {
						return
					}
					var sig satori.Signal
					if json.Unmarshal(data, &sig) != nil || sig.Op != satori.OpEvent {
						continue
					}
					var ev satori.Event
					_ = json.Unmarshal(sig.Body, &ev)
					ch <- ev
				}
			}()
			return ch, func() { cancel(); conn.CloseNow() }
		}
		waitMsg := func(ch <-chan satori.Event, needle string, want bool) {
			t.Helper()
			timer := time.NewTimer(2 * time.Second)
			if !want {
				timer.Reset(500 * time.Millisecond)
			}
			defer timer.Stop()
			for {
				select {
				case ev, ok := <-ch:
					if !ok {
						if want {
							t.Fatalf("events closed before %q", needle)
						}
						return
					}
					if ev.Type == "message-created" && ev.Message != nil && strings.Contains(ev.Message.Content, needle) {
						if want {
							return
						}
						t.Fatalf("unexpected leaked message %q after unbind", needle)
					}
				case <-timer.C:
					if want {
						t.Fatalf("timed out waiting for %q", needle)
					}
					return
				}
			}
		}

		wantChC := c.s.self + "/" + chc
		wantGC := c.s.self + "/" + jsonNumber(gc)
		vtWaitAccessSync(t, b, c, func() bool {
			var cl satori.List[satori.Channel]
			code, _ := vtSatCall(t, b, as, "channel.list", map[string]any{}, &cl)
			return code == 200 && slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantChC })
		})
		evs1, close1 := dialEvents()
		defer close1()
		c.wantSat(200, "web", "message.create", map[string]string{"channel_id": chc, "content": "before-unbind"}, nil)
		waitMsg(evs1, "before-unbind", true)

		// Unbind while the WebSocket stays open.
		here, there := b.s.personID(x), a.s.personID(me)
		b.s.st.DropBind(here, there)
		b.s.bindsChanged(here, there)
		c.wantSat(200, "web", "message.create", map[string]string{"channel_id": chc, "content": "after-unbind-live"}, nil)
		waitMsg(evs1, "after-unbind-live", false)

		var gl satori.List[satori.Guild]
		var cl satori.List[satori.Channel]
		if code, raw := vtSatCall(t, b, as, "guild.list", map[string]any{}, &gl); code != 200 || slices.ContainsFunc(gl.Data, func(g satori.Guild) bool { return g.ID == wantGC }) {
			t.Fatalf("guild.list still contains C after unbind: %d %s", code, raw)
		}
		if code, raw := vtSatCall(t, b, as, "channel.list", map[string]any{}, &cl); code != 200 || slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantChC }) {
			t.Fatalf("channel.list still contains C after unbind: %d %s", code, raw)
		}

		// Close and reconnect /v1/events, then drop/reconnect B <-> C link.
		close1()
		evs2, close2 := dialEvents()
		defer close2()
		c.wantSat(200, "web", "message.create", map[string]string{"channel_id": chc, "content": "after-ws-reconnect"}, nil)
		waitMsg(evs2, "after-ws-reconnect", false)

		// Really disconnect and reconnect B <-> C Link, then re-subscribe /v1/events.
		close2()
		b.s.links.Stop(c.s.self)
		c.s.links.Stop(b.s.self)
		offlineDeadline := time.Now().Add(5 * time.Second)
		for b.s.nodeOnline(c.s.self) && time.Now().Before(offlineDeadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if b.s.nodeOnline(c.s.self) {
			t.Fatal("expected B <-> C link to go offline")
		}
		b.s.links.Resume(c.s.self)
		c.s.links.Resume(b.s.self)
		vtWaitLinkOnline(t, b, c)
		evs3, close3 := dialEvents()
		defer close3()
		c.wantSat(200, "web", "message.create", map[string]string{"channel_id": chc, "content": "after-link-reconnect"}, nil)
		waitMsg(evs3, "after-link-reconnect", false)
		if code, raw := vtSatCall(t, b, as, "guild.list", map[string]any{}, &gl); code != 200 || slices.ContainsFunc(gl.Data, func(g satori.Guild) bool { return g.ID == wantGC }) {
			t.Fatalf("guild.list leaked C after reconnect: %d %s", code, raw)
		}
		if code, raw := vtSatCall(t, b, as, "channel.list", map[string]any{}, &cl); code != 200 || slices.ContainsFunc(cl.Data, func(ch satori.Channel) bool { return ch.ID == wantChC }) {
			t.Fatalf("channel.list leaked C after reconnect: %d %s", code, raw)
		}
	})

	t.Run("DisconnectDuringListReread", func(t *testing.T) {
		a, b := start(t), start(t)
		pairNamed(t, a, b, "Bravo", "Alpha")
		vtWaitLinkOnline(t, b, a)

		ga, cha, _ := vtMakeRoom(t, a, "dropA")
		x := b.addPanel("stay")
		rev := b.addPanel("rev")
		lab, _ := a.s.links.Of(b.s.self)
		grant := api.MachineGrant{Guilds: []int64{ga}, Harness: []string{api.AllHarness}}
		a.want(200, "socket", "PUT", grantPath("link:"+lab, b.s.personID(x)), grant, nil)
		a.want(200, "socket", "PUT", grantPath("link:"+lab, b.s.personID(rev)), grant, nil)
		vtWaitAccessSync(t, b, a, func() bool {
			v, ok := b.s.receivedAccess.Load(a.s.self)
			return ok && len(v.(api.LinkAccess).Users) >= 2
		})
		wantCh := a.s.self + "/" + cha
		be := satoriBackend{b.s}
		xSat := satori.Caller{App: b.s.self, Login: x}
		revSat := satori.Caller{App: b.s.self, Login: rev}
		if rows := be.RemoteChannels(t.Context(), xSat, false); !slices.ContainsFunc(rows, func(ch satori.Channel) bool { return ch.ID == wantCh && ch.Data != nil && !ch.Data.Offline }) {
			t.Fatalf("initial x RemoteChannels missing online %s: %+v", wantCh, rows)
		}
		if rows := be.RemoteChannels(t.Context(), revSat, false); !slices.ContainsFunc(rows, func(ch satori.Channel) bool { return ch.ID == wantCh && ch.Data != nil && !ch.Data.Offline }) {
			t.Fatalf("initial rev RemoteChannels missing online %s: %+v", wantCh, rows)
		}

		orig := b.s.linkc
		hook := &vtCallHook{Client: orig}
		b.s.linkc = hook
		t.Cleanup(func() { b.s.linkc = orig })

		// Force a fresh foreground reread while retaining cached n.Channels, then disconnect mid-reply.
		b.s.remotes.mu.Lock()
		n := b.s.remotes.node(b.s, a.s.self)
		n.views = nil
		b.s.remotes.mu.Unlock()
		ran := false
		hook.beforeReply = func(method string) {
			if method != "channel.list" || ran {
				return
			}
			ran = true
			b.s.remotes.mu.Lock()
			n.views = nil
			b.s.remotes.mu.Unlock()
			b.s.links.Stop(a.s.self)
			a.s.links.Stop(b.s.self)
			dl := time.Now().Add(5 * time.Second)
			for b.s.nodeOnline(a.s.self) && time.Now().Before(dl) {
				time.Sleep(10 * time.Millisecond)
			}
		}
		rows := be.RemoteChannels(t.Context(), xSat, false)
		if !ran {
			t.Fatal("disconnect hook did not run")
		}
		if !slices.ContainsFunc(rows, func(ch satori.Channel) bool { return ch.ID == wantCh && ch.Data != nil && ch.Data.Offline }) {
			t.Fatalf("authorized caller lost offline cache on disconnect during reread: %+v", rows)
		}

		// Revoked caller must still get empty rows while offline.
		b.s.far.Remote(a.s.self).OnAccess(api.LinkAccess{On: true, Users: []api.MachineMember{{Who: b.s.personID(x), Guilds: []int64{ga}, Harness: []string{api.AllHarness}}}})
		if rows := be.RemoteChannels(t.Context(), revSat, false); len(rows) > 0 {
			t.Fatalf("revoked caller leaked offline cache: %+v", rows)
		}
	})
}

type vtCallHook struct {
	serverlink.Client
	beforeReply func(method string)
}

func (h *vtCallHook) Call(ctx context.Context, id string, as serverlink.Login, method string, body []byte) (json.RawMessage, error) {
	out, err := h.Client.Call(ctx, id, as, method, body)
	if h.beforeReply != nil {
		h.beforeReply(method)
	}
	return out, err
}

func TestVisitorTurnSessionsHoldersAndSplitGrant(t *testing.T) {
	a, b, c := start(t), start(t), start(t)
	pairNamed(t, a, b, "Bravo", "Alpha")
	pairNamed(t, c, b, "Bravo2", "Charlie")
	vtWaitLinkOnline(t, b, a)
	vtWaitLinkOnline(t, b, c)

	x1, x2 := b.addPanel("sx1"), b.addPanel("sx2")
	u1, u2 := a.addPanel("su1"), a.addPanel("su2")
	g1, _, _ := vtMakeRoom(t, c, "sg1")
	g2, _, _ := vtMakeRoom(t, c, "sg2")
	gb, chB, sidB := vtMakeRoom(t, b, "sbMix")
	lba, _ := b.s.links.Of(a.s.self)
	lcb, _ := c.s.links.Of(b.s.self)
	for _, u := range []string{u1, u2} {
		b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(u)), api.MachineGrant{Guilds: []int64{gb}, Harness: []string{api.AllHarness}}, nil)
	}
	// Holder 1 has NO claude; Holder 2 has claude (no Admin/Bash).
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x1)), api.MachineGrant{Guilds: []int64{g1}, Harness: []string{string(api.AgentCodex)}}, nil)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x2)), api.MachineGrant{Guilds: []int64{g2}, Harness: []string{string(api.AgentClaude)}}, nil)
	bindLogins(t, b, x1, a, u1)
	bindLogins(t, b, x2, a, u2)

	sb := b.watchTurn(sidB)
	a.satAs(u1, "message.create", map[string]string{"channel_id": b.s.self + "/" + chB, "content": "@" + b.s.ch.ShownIn(chB, sidB) + " go BUSY"}, nil)
	wantRunningHolders(t, sb, a.s.personID(u1))
	a.satAs(u2, "message.create", map[string]string{"channel_id": b.s.self + "/" + chB, "content": "@" + b.s.ch.ShownIn(chB, sidB) + " join BUSY"}, nil)
	wantRunningHolders(t, sb, a.s.personID(u1), a.s.personID(u2))
	as := "agent-in:" + sidB

	// Empty initiator cache must still succeed via live holders on C (Michie #2827 #1).
	b.s.receivedAccess.Delete(c.s.self)
	b.want(200, as, "GET", "/v1/internal/agents/claude/choices?node="+url.QueryEscape(c.s.self), nil, nil)
	b.s.receivedAccess.Delete(c.s.self)
	var ms api.ChannelMembers
	b.want(200, as, "POST", "/v1/internal/channels/"+chB+"/members", api.NewMember{Node: c.s.self, Agent: api.AgentClaude, Nick: "fromH2"}, &ms)
	if !slices.ContainsFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == c.s.self && m.Shown == "fromH2" }) {
		t.Fatalf("empty cache multi-holder add far missing C member: %+v", ms.Members)
	}

	// Split grant must NOT splice across holders: x1 has claude (no Admin/Bash), x2 has Admin+Bash+codex (no claude).
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x1)), api.MachineGrant{Guilds: []int64{g1}, Harness: []string{string(api.AgentClaude)}}, nil)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x2)), api.MachineGrant{Admin: true, Bash: true, Guilds: []int64{g2}, Harness: []string{string(api.AgentCodex)}}, nil)
	b.s.receivedAccess.Delete(c.s.self)
	var raw string
	if code := b.do(as, "POST", "/v1/internal/channels/"+chB+"/members", api.NewMember{Node: c.s.self, Agent: api.AgentClaude, Cwd: c.work, Nick: "splice"}, &raw); code != 403 {
		t.Fatalf("split-grant Open with cwd want 403, got %d %s", code, raw)
	}

	// Empty Holders slice must be refused immediately without falling back to Who.
	lc, _ := c.s.links.Get(lcb)
	empty := []string{}
	if _, err := (linkPeer{s: c.s, l: lc}).CheckCall(sessions.Msg{M: "Choices", Who: b.s.personID(x1), Holders: &empty}); err == nil {
		t.Fatal("CheckCall with empty Holders must refuse even when Who is allowed")
	}
}

func TestVisitorTurnChannelScriptRemoteLists(t *testing.T) {
	b, c := start(t), start(t)
	pairNamed(t, c, b, "Bravo", "Charlie")
	vtWaitLinkOnline(t, b, c)

	x := b.addPanel("scr")
	gc, chc, _ := vtMakeRoom(t, c, "scrC")
	_, chB, _ := vtMakeRoom(t, b, "scrB")
	lcb, _ := c.s.links.Of(b.s.self)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x)), api.MachineGrant{Guilds: []int64{gc}, Harness: []string{api.AllHarness}}, nil)
	vtWaitAccessSync(t, b, c, func() bool {
		v, ok := b.s.receivedAccess.Load(c.s.self)
		return ok && v.(api.LinkAccess).On && len(v.(api.LinkAccess).Users) > 0
	})

	sc := caller{Identity: b.s.webWho(x, ""), socket: true, agent: true, script: chB + "/vt-script"}
	if got := b.s.peerActors(sc); len(got) != 1 || got[0].ID() != b.s.personID(x) {
		t.Fatalf("script peerActors = %+v, want [%s]", got, b.s.personID(x))
	}
	be := satoriBackend{b.s}
	scSat, valid := be.irCaller(sc)
	if !valid {
		t.Fatal("script caller not recognized")
	}
	wantGC := c.s.self + "/" + jsonNumber(gc)
	wantChC := c.s.self + "/" + chc
	if gs := be.RemoteGuilds(t.Context(), scSat); !slices.ContainsFunc(gs, func(g satori.Guild) bool { return g.ID == wantGC }) {
		t.Fatalf("script RemoteGuilds missing %s: %+v", wantGC, gs)
	}
	if cs := be.RemoteChannels(t.Context(), scSat, false); !slices.ContainsFunc(cs, func(ch satori.Channel) bool { return ch.ID == wantChC }) {
		t.Fatalf("script RemoteChannels missing %s: %+v", wantChC, cs)
	}

	appsRec := httptest.NewRecorder()
	appsReq := httptest.NewRequest(http.MethodGet, "/v1/internal/apps", nil)
	appsReq = appsReq.WithContext(context.WithValue(appsReq.Context(), callerKey{}, sc))
	b.s.apps(appsRec, appsReq)
	if appsRec.Code != 200 {
		t.Fatalf("script GET /v1/internal/apps: %d %s", appsRec.Code, appsRec.Body.String())
	}
	var appsResp struct {
		Apps []api.App `json:"apps"`
	}
	if err := json.Unmarshal(appsRec.Body.Bytes(), &appsResp); err != nil {
		t.Fatalf("decode apps: %v (%s)", err, appsRec.Body.String())
	}
	i := slices.IndexFunc(appsResp.Apps, func(a api.App) bool { return a.ID == c.s.self })
	if i < 0 || appsResp.Apps[i].LinkGrant == nil || !slices.Contains(appsResp.Apps[i].LinkGrant.Guilds, gc) || len(appsResp.Apps[i].Shares) == 0 {
		t.Fatalf("script apps missing LinkGrant/Shares for %s: %+v", c.s.self, appsResp.Apps)
	}

	setRec := httptest.NewRecorder()
	setReq := httptest.NewRequest(http.MethodGet, "/v1/internal/nodes/"+url.PathEscape(c.s.self)+"/settings/guilds", nil)
	setReq.SetPathValue("node", c.s.self)
	setReq.SetPathValue("path", "guilds")
	setReq = setReq.WithContext(context.WithValue(setReq.Context(), callerKey{}, sc))
	b.s.nodeSettings(setRec, setReq)
	if setRec.Code != 403 {
		t.Fatalf("script nodeSettings want 403, got %d %s", setRec.Code, setRec.Body.String())
	}
}

func TestVisitorTurnNodeSettings(t *testing.T) {
	a, b, c, d := start(t), start(t), start(t), start(t)
	pairNamed(t, a, b, "Bravo", "Alpha")
	pairNamed(t, c, b, "Bravo2", "Charlie")
	pairNamed(t, d, c, "Charlie2", "Delta")
	vtWaitLinkOnline(t, b, a)
	vtWaitLinkOnline(t, b, c)
	vtWaitLinkOnline(t, c, d)

	full := api.MachineGrant{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}
	x1, x2 := b.addPanel("kumo1"), b.addPanel("kumo2")
	u1, u2 := a.addGuest("u1"), a.addPanel("u2")
	if err := a.s.setHostAccess(u1, store.Access{All: true, Harness: []string{api.AllHarness}}); err != nil {
		t.Fatal(err)
	}
	uUn := a.addPanel("unbound")

	lba, _ := b.s.links.Of(a.s.self)
	lbc, _ := b.s.links.Of(c.s.self)
	lcb, _ := c.s.links.Of(b.s.self)
	ldc, _ := d.s.links.Of(c.s.self)

	g1, _, _ := vtMakeRoom(t, c, "g1")
	gb, chBound, sidBound := vtMakeRoom(t, b, "bSetBound")
	_, chUn, sidUn := vtMakeRoom(t, b, "bSetUn")
	_, chMix, sidMix := vtMakeRoom(t, b, "bSetMix")
	b.s.st.Assign(chUn, gb, true)
	b.s.st.Assign(chMix, gb, true)

	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(u1)), api.MachineGrant{Guilds: []int64{gb}, Harness: []string{api.AllHarness}}, nil)
	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(u2)), api.MachineGrant{Guilds: []int64{gb}, Harness: []string{api.AllHarness}}, nil)
	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(uUn)), api.MachineGrant{Guilds: []int64{gb}, Harness: []string{api.AllHarness}}, nil)
	// x1 has G1 only (no Admin/Bash on C); x2 has full (Admin+Bash on C).
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x1)), api.MachineGrant{Guilds: []int64{g1}, Harness: []string{api.AllHarness}}, nil)
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x2)), full, nil)
	// Even with full Admin+Bash on C, unbound uUn must still be refused by B's nodeSettings.
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, a.s.personID(uUn)), full, nil)
	d.want(200, "socket", "PUT", grantPath("link:"+ldc, b.s.personID(x2)), full, nil)
	d.want(200, "socket", "PUT", grantPath("link:"+ldc, a.s.personID(u2)), full, nil)
	bindLogins(t, b, x1, a, u1)
	bindLogins(t, b, x2, a, u2)

	sb := b.watchTurn(sidBound)
	a.satAs(u2, "message.create", map[string]string{"channel_id": b.s.self + "/" + chBound, "content": "@" + b.s.ch.ShownIn(chBound, sidBound) + " go BUSY"}, nil)
	wantRunningHolders(t, sb, a.s.personID(u2))

	su := b.watchTurn(sidUn)
	a.satAs(uUn, "message.create", map[string]string{"channel_id": b.s.self + "/" + chUn, "content": "@" + b.s.ch.ShownIn(chUn, sidUn) + " go BUSY"}, nil)
	wantRunningHolders(t, su, a.s.personID(uUn))

	asBound := "agent-in:" + sidBound
	asUn := "agent-in:" + sidUn
	atC := "/v1/internal/nodes/" + url.PathEscape(c.s.self) + "/settings/"

	// Bound visitor turn: reads/writes allowed as agent; roster/needs list refused (403); secret queued (202).
	b.want(200, asBound, "GET", atC+"guilds", nil, nil)
	b.want(200, asBound, "GET", atC+"templates", nil, nil)
	b.want(200, asBound, "POST", atC+"templates", api.NewTemplate{Name: "Review", Persona: "helper"}, nil)
	b.want(200, asBound, "GET", atC+"appearances", nil, nil)
	b.want(200, asBound, "POST", atC+"appearances", api.NewAppearance{Name: "Cake", Avatar: "🧁"}, nil)
	b.want(403, asBound, "GET", atC+"needs", nil, nil)
	b.want(403, asBound, "PUT", atC+"machines/host/access/"+url.PathEscape(b.s.personID(x1)), full, nil)
	var asked api.Pending
	b.want(202, asBound, "PUT", atC+"secrets/VT_FAR_KEY", api.SetSecret{}, &asked)
	var nst api.NeedState
	b.want(200, asBound, "GET", atC+"needs/"+asked.Need.ID, nil, &nst)
	if nst.State != "pending" {
		t.Fatalf("secret need state: %+v", nst)
	}
	b.want(403, asBound, "POST", atC+"needs/"+asked.Need.ID, api.NeedAnswer{Allow: true, Value: "nope"}, nil)

	// 4th node D (A -> B -> C -> D): C refuses nested nodeSettings from Link (403),
	// and nodeSettings itself enforces checkHop (403 fourth_hop_refused at 2 hops).
	oid, _ := b.s.originOf(sidBound)
	as4 := b.s.linkLogin(caller{Identity: oid, session: sidBound, agent: true, via: a.s.self}, c.s.self)
	req4, _ := http.NewRequest(http.MethodGet, "/v1/internal/nodes/"+url.PathEscape(d.s.self)+"/settings/guilds", nil)
	resp4, err := b.s.linkc.Send(t.Context(), lbc, &as4, req4)
	if err != nil {
		t.Fatalf("4th hop settings send: %v", err)
	}
	raw4, _ := io.ReadAll(resp4.Body)
	resp4.Body.Close()
	if resp4.StatusCode != 403 {
		t.Fatalf("4th hop settings via C want 403, got %d %s", resp4.StatusCode, string(raw4))
	}
	hopRec := httptest.NewRecorder()
	hopReq := httptest.NewRequest(http.MethodGet, "/v1/internal/nodes/"+url.PathEscape(c.s.self)+"/settings/guilds", nil)
	hopReq.SetPathValue("node", c.s.self)
	hopReq.SetPathValue("path", "guilds")
	hopCaller := caller{Identity: oid, session: sidBound, agent: true, hops: a.s.self + ",eeeeeeeeeeeeeeee"}
	hopReq = hopReq.WithContext(context.WithValue(hopReq.Context(), callerKey{}, hopCaller))
	b.s.nodeSettings(hopRec, hopReq)
	if hopRec.Code != 403 || !strings.Contains(hopRec.Body.String(), "fourth_hop_refused") {
		t.Fatalf("nodeSettings checkHop want 403 fourth_hop_refused, got %d %s", hopRec.Code, hopRec.Body.String())
	}

	// Unbound visitor turn (even with full grant on C), Bot, and script are refused.
	b.want(403, asUn, "GET", atC+"guilds", nil, nil)
	bot, err := b.s.gate().CreateBot("vt-bot", x2)
	if err != nil {
		t.Fatal(err)
	}
	_, botTok, err := b.s.gate().RenewToken(bot.ID)
	if err != nil {
		t.Fatal(err)
	}
	b.want(403, botTok, "GET", atC+"guilds", nil, nil)
	b.want(422, asBound, "GET", "/v1/internal/nodes/"+url.PathEscape(b.s.self)+"/settings/guilds", nil, nil)
	scriptCaller := caller{Identity: b.s.webWho(x2, ""), session: sidBound, agent: true, script: "vt-script"}
	if b.s.hasBoundPeerActor(scriptCaller) {
		t.Fatal("script caller must be excluded by hasBoundPeerActor")
	}

	// Multi-holder: x1 (G1 only) + x2 (Admin+Bash on C) -> 200; revoke x2 -> 403.
	sm := b.watchTurn(sidMix)
	a.satAs(u1, "message.create", map[string]string{"channel_id": b.s.self + "/" + chMix, "content": "@" + b.s.ch.ShownIn(chMix, sidMix) + " go BUSY"}, nil)
	wantRunningHolders(t, sm, a.s.personID(u1))
	a.satAs(u2, "message.create", map[string]string{"channel_id": b.s.self + "/" + chMix, "content": "@" + b.s.ch.ShownIn(chMix, sidMix) + " join BUSY"}, nil)
	wantRunningHolders(t, sm, a.s.personID(u1), a.s.personID(u2))
	asMix := "agent-in:" + sidMix
	b.want(200, asMix, "GET", atC+"guilds", nil, nil)
	c.want(200, "socket", "DELETE", grantPath("link:"+lcb, b.s.personID(x2)), nil, nil)
	b.want(403, asMix, "GET", atC+"guilds", nil, nil)

	// Mixed multi-holder: bound x1 (no settings access) + unbound uUn (Admin+Bash on B & C, and A gave B/host full)
	// must be refused (403) on both C and A settings.
	_, chMixUn, sidMixUn := vtMakeRoom(t, b, "bSetMixUn")
	b.s.st.Assign(chMixUn, gb, true)
	lab, _ := a.s.links.Of(b.s.self)
	a.want(200, "socket", "PUT", grantPath("link:"+lab, b.s.personID(x1)), api.MachineGrant{}, nil)
	a.want(200, "socket", "PUT", grantPath("link:"+lab, b.s.personID(gate.HostID)), full, nil)
	b.want(200, "socket", "PUT", grantPath("link:"+lba, a.s.personID(uUn)), full, nil)
	smu := b.watchTurn(sidMixUn)
	a.satAs(u1, "message.create", map[string]string{"channel_id": b.s.self + "/" + chMixUn, "content": "@" + b.s.ch.ShownIn(chMixUn, sidMixUn) + " go BUSY"}, nil)
	wantRunningHolders(t, smu, a.s.personID(u1))
	a.satAs(uUn, "message.create", map[string]string{"channel_id": b.s.self + "/" + chMixUn, "content": "@" + b.s.ch.ShownIn(chMixUn, sidMixUn) + " join BUSY"}, nil)
	wantRunningHolders(t, smu, a.s.personID(u1), a.s.personID(uUn))
	asMixUn := "agent-in:" + sidMixUn
	atA := "/v1/internal/nodes/" + url.PathEscape(a.s.self) + "/settings/"
	b.want(403, asMixUn, "GET", atC+"guilds", nil, nil)
	b.want(403, asMixUn, "GET", atA+"guilds", nil, nil)

	// Unbind u2 <-> x2 (after re-granting x2 on C) -> 403.
	c.want(200, "socket", "PUT", grantPath("link:"+lcb, b.s.personID(x2)), full, nil)
	b.want(200, asBound, "GET", atC+"guilds", nil, nil)
	here, there := b.s.personID(x2), a.s.personID(u2)
	b.s.st.DropBind(here, there)
	b.s.bindsChanged(here, there)
	b.want(403, asBound, "GET", atC+"guilds", nil, nil)

	// Revoked turn -> 403.
	b.s.st.PutBind(store.Bind{Here: here, Peer: a.s.self, There: there, State: store.BindBound})
	b.s.bindsChanged(here, there)
	b.want(200, asBound, "GET", atC+"guilds", nil, nil)
	keys, _, _ := b.s.prepareTurnRevoke(sidBound, caller{Identity: b.s.webWho(x2, "")})
	if !b.s.recordTurnRevoke(sidBound, keys) {
		t.Fatal("expected prepareTurnRevoke/recordTurnRevoke to revoke sidBound")
	}
	b.s.refreshTurnHolders(sidBound)
	if b.s.hasBoundPeerActor(caller{Identity: b.s.identity(a.s.self, u2, "u2"), session: sidBound, agent: true}) {
		t.Fatal("revoked turn must be excluded by hasBoundPeerActor")
	}
	b.want(403, asBound, "GET", atC+"guilds", nil, nil)
}
