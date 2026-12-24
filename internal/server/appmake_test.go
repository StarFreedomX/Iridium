package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// A Bot is made as a user is, by its name (kumo, 2026-12-24), before anything is behind it: no
// TOKEN, a login of this node its creator's, named as any other is (a bad name 422, one a person or
// a Bot has 409). Its first TOKEN then speaks Satori as it and opens the event stream; a new one
// voids the old at once and closes the stream it had open; taken away, there is none, and the Bot
// stays. A guest and a Bot may do none of it (an agent asks: TestAgentMakesApp); a computer's TOKEN is
// not renewed here.
func TestMakeBot(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	var inv api.Invite
	l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "kumo", Admin: true, Bash: true}, &inv)
	kumo := enter(l, inv.URL)
	maker, _ := l.s.gate().Find("kumo")

	var app api.App
	if code := kumo.do("POST", "/v1/internal/apps", api.NewApp{Name: "koishi", Color: "blue"}, &app); code != 200 || app.Name != "koishi" || app.Type != api.TypeBot ||
		app.HasToken || app.Online || app.Color != "blue" || app.Owner == nil || app.Owner.ID != maker.ID {
		t.Fatalf("made: %d %+v", code, app)
	}
	bot := l.s.personID(app.ID)
	for name, want := range map[string]string{"koishi": "name_taken", "KUMO": "name_taken", "主机": "bad_name"} {
		var e api.Error
		if code := kumo.do("POST", "/v1/internal/apps", api.NewApp{Name: name}, &e); e.Code != want || code != 409 && code != 422 {
			t.Fatalf("another by %q: %d %+v", name, code, e)
		}
	}
	// This node's own name is free to a Bot, as it is to a person.
	var same api.App
	if code := kumo.do("POST", "/v1/internal/apps", api.NewApp{Name: l.s.ownName()}, &same); code != 200 || same.Name != l.s.ownName() {
		t.Fatalf("a Bot by this node's name: %d %+v", code, same)
	}
	// A person may not take a Bot's name either.
	var taken api.Error
	if l.want(422, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "koishi"}, &taken); taken.NameError != "taken" {
		t.Fatalf("a person by a Bot's name: %+v", taken)
	}
	// It is a login of this node, there before any program is.
	if u, ok := (satoriBackend{l.s}).UserOf(bot); !ok || !u.IsBot || u.Name != "koishi" {
		t.Fatalf("the Bot as a user: %+v %v", u, ok)
	}

	var tok, nt api.AppToken
	path := "/v1/internal/apps/" + app.ID + "/token"
	if code := kumo.do("POST", path, nil, &tok); code != 200 || !strings.HasPrefix(tok.Token, "ir_") {
		t.Fatalf("its first TOKEN: %d", code)
	}
	as := func(token string) int {
		code, _ := l.satoriCall(testApp{App: app, Token: token}, bot, "channel.list", map[string]any{}, nil)
		return code
	}
	if code := as(tok.Token); code != 200 {
		t.Fatalf("channel.list: %d", code)
	}
	l.want(403, tok.Token, "POST", "/v1/internal/apps", api.NewApp{Name: "apps"}, nil)
	l.want(403, tok.Token, "DELETE", path, nil, nil)
	open := func(token string) *satoriWS {
		t.Helper()
		w := l.satoriDial(nil)
		w.send(satori.OpIdentify, satori.Identify{Token: token})
		var ready satori.Ready
		if op, err := w.read(&ready); op != satori.OpReady || err != nil || len(ready.Logins) != 1 || ready.Logins[0].User.ID != bot {
			t.Fatalf("ready: %d %v %+v", op, err, ready)
		}
		return w
	}
	closed := func(w *satoriWS, what string) {
		t.Helper()
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				if _, err := w.read(nil); err != nil {
					return
				}
			}
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the stream still open", what)
		}
	}
	state := func() api.App {
		t.Helper()
		var all api.Apps
		l.want(200, "socket", "GET", "/v1/internal/apps", nil, &all)
		i := slices.IndexFunc(all.Apps, func(a api.App) bool { return a.ID == app.ID })
		if i < 0 {
			t.Fatalf("the Bot is not listed: %+v", all.Apps)
		}
		return all.Apps[i]
	}
	// told: the pages were told to read the Bots again after f (its face lights up in place).
	told := func(what string, f func()) {
		t.Helper()
		before := l.s.terminalsSeq.Load()
		f()
		for end := time.Now().Add(10 * time.Second); l.s.terminalsSeq.Load() == before; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: the pages were not told", what)
			}
		}
	}
	var w *satoriWS
	told("connected", func() { w = open(tok.Token) })
	if a := state(); !a.HasToken || !a.Online {
		t.Fatalf("connected: %+v", a)
	}
	told("gone by itself", func() { _ = w.c.Close(websocket.StatusNormalClosure, "") })
	if a := state(); !a.HasToken || a.Online {
		t.Fatalf("gone by itself: %+v", a)
	}
	w = open(tok.Token)

	// A new TOKEN: the old one void, its stream closed now.
	l.want(200, "socket", "POST", "/v1/internal/apps/koishi/token", nil, &nt)
	if nt.Token == "" || nt.Token == tok.Token {
		t.Fatal("not a new TOKEN")
	}
	closed(w, "renewed")
	if a, b := as(tok.Token), as(nt.Token); a != 401 || b != 200 {
		t.Fatalf("the old TOKEN %d, the new %d", a, b)
	}

	// Taken away: none works, the stream closed; the Bot as it was, and connected again by another.
	w = open(nt.Token)
	if code := kumo.do("DELETE", path, nil, &app); code != 200 || app.HasToken || app.Name != "koishi" {
		t.Fatalf("taken away: %d %+v", code, app)
	}
	closed(w, "taken away")
	if code := as(nt.Token); code != 401 {
		t.Fatalf("the TOKEN taken away: %d", code)
	}
	if a := state(); a.HasToken || a.Online || a.Color != "blue" {
		t.Fatalf("with none: %+v", a)
	}
	if u, ok := (satoriBackend{l.s}).UserOf(bot); !ok || u.Name != "koishi" {
		t.Fatalf("the Bot after: %+v %v", u, ok)
	}
	l.want(200, "socket", "POST", path, nil, &tok)
	if code := as(tok.Token); code != 200 {
		t.Fatalf("connected again: %d", code)
	}

	// A guest: none of it.
	l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "pad"}, &inv)
	pad := enter(l, inv.URL)
	for _, r := range [][2]string{{"POST", "/v1/internal/apps"}, {"POST", path}, {"DELETE", path}} {
		if code := pad.do(r[0], r[1], api.NewApp{Name: "padbot"}, nil); code != 403 {
			t.Fatalf("%s %s by a guest: %d", r[0], r[1], code)
		}
	}

	// A computer's TOKEN is its executor's: not here.
	pc := l.newComputer("pc")
	if err := l.s.st.SetMachine(pc.App.ID, mustJSON(keptComputer{Computer: api.Computer{OS: "linux", Agents: []api.ExecAgent{}}, MachineID: "pc-hash"})); err != nil {
		t.Fatal(err)
	}
	l.want(422, "socket", "POST", "/v1/internal/apps/"+atRef("pc")+"/token", nil, nil)
	l.want(422, "socket", "DELETE", "/v1/internal/apps/"+atRef("pc")+"/token", nil, nil)
}

// An agent asks for an app as for a credential (kumo, 2026-12-02): a need (app_make) a person
// allows; allowed, the app is made and its TOKEN stored as the credential (the name given, else
// <NAME>_TOKEN), which speaks Satori; the agent hears the app, the credential and the address,
// never the TOKEN. Denied, nothing is made. A new TOKEN asked for (app_token) replaces the
// credential's value and voids the old.
func TestAgentMakesApp(t *testing.T) {
	t.Parallel()
	l := start(t)
	// ask is the agent's call to path with body: its need, the raw answers kept.
	var said strings.Builder
	ask := func(path string, body any) api.Need {
		t.Helper()
		var raw string
		if code := l.do("agent", "POST", path, body, &raw); code != 202 {
			t.Fatalf("%s: %d %s", path, code, raw)
		}
		said.WriteString(raw)
		var p api.Pending
		json.Unmarshal([]byte(raw), &p)
		return p.Need
	}
	state := func(id string) api.NeedState {
		t.Helper()
		var raw string
		l.do("agent", "GET", "/v1/internal/needs/"+id, nil, &raw)
		said.WriteString(raw)
		var st api.NeedState
		json.Unmarshal([]byte(raw), &st)
		return st
	}

	// Denied: nothing made.
	nd := ask("/v1/internal/apps", api.NewApp{Name: "denied-bot"})
	if nd.Kind != api.NeedAppMake || nd.Name != "denied-bot" || len(nd.Secrets) != 1 || nd.Secrets[0] != "DENIED_BOT_TOKEN" {
		t.Fatalf("the need: %+v", nd)
	}
	l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: false}, nil)
	if st := state(nd.ID); st.State != "denied" {
		t.Fatalf("denied: %+v", st)
	}
	if _, ok := l.s.gate().Find("denied-bot"); ok {
		t.Fatal("made though denied")
	}

	// Allowed: made, its TOKEN the credential KOISHI.
	nd = ask("/v1/internal/apps", api.NewApp{Name: "koishi", Secret: "KOISHI"})
	var e api.Error
	if code := l.do("agent", "POST", "/v1/internal/apps", api.NewApp{Name: "主机"}, &e); code != 422 || e.Code != "bad_name" {
		t.Fatalf("a bad name asked: %d %+v", code, e)
	}
	l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: true}, nil)
	st := state(nd.ID)
	info, ok := l.s.gate().Find("koishi")
	if st.State != "allowed" || !ok || st.App != info.ID || st.Secret != "KOISHI" || st.Endpoint == "" {
		t.Fatalf("allowed: %+v", st)
	}
	bot := l.s.personID(info.ID)
	tok, err := l.s.st.SecretValue("KOISHI")
	if err != nil || !strings.HasPrefix(tok, "ir_") {
		t.Fatalf("the credential: %q %v", tok, err)
	}
	app := testApp{App: api.App{ID: info.ID}, Token: tok}
	if code, e := l.satoriCall(app, bot, "channel.list", map[string]any{}, nil); code != 200 {
		t.Fatalf("the credential's TOKEN on Satori: %d %+v", code, e)
	}

	// A new TOKEN asked for: the credential's value replaced, the old TOKEN void.
	nd = ask("/v1/internal/apps/koishi/token", api.RenewAppToken{Secret: "KOISHI"})
	if nd.Kind != api.NeedAppToken || nd.App == nil || nd.App.ID != info.ID || !nd.Replace {
		t.Fatalf("the token need: %+v", nd)
	}
	l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: true}, nil)
	if st := state(nd.ID); st.State != "allowed" || st.Secret != "KOISHI" {
		t.Fatalf("renewed: %+v", st)
	}
	again, _ := l.s.st.SecretValue("KOISHI")
	if again == tok || !strings.HasPrefix(again, "ir_") {
		t.Fatalf("the credential after: %q", again)
	}
	if code, _ := l.satoriCall(app, bot, "channel.list", map[string]any{}, nil); code != 401 {
		t.Fatalf("the old TOKEN: %d", code)
	}
	// Nothing the agent heard has a TOKEN in it.
	if strings.Contains(said.String(), "ir_") {
		t.Fatalf("a TOKEN told to the agent: %s", said.String())
	}
}
