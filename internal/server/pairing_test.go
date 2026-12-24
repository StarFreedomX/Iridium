package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
)

// public sends a request by the public host with no login (or with a TOKEN).
func (l *live) public(method, path, token string, body any, out any) int {
	l.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, l.base+path, r)
	req.Host = "ir.example.com"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		l.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if out != nil {
		json.Unmarshal(raw, out)
	}
	return resp.StatusCode
}

// pairFrom asks to pair from source ip (CF-Connecting-IP: the real IP behind a proxy on this
// machine): the status, the pairing, the refusal.
func (l *live) pairFrom(ip string, req api.PairRequest) (int, api.Pairing, api.Error) {
	l.t.Helper()
	b, _ := json.Marshal(req)
	r, _ := http.NewRequest("POST", l.base+"/v1/internal/pair", bytes.NewReader(b))
	r.Host = "ir.example.com"
	if ip != "" {
		r.Header.Set("CF-Connecting-IP", ip)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		l.t.Fatal(err)
	}
	defer resp.Body.Close()
	var p api.Pairing
	var e api.Error
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == 200 {
		json.Unmarshal(raw, &p)
	} else {
		json.Unmarshal(raw, &e)
	}
	return resp.StatusCode, p, e
}

// pending is the one pending need, or fails.
func (l *live) pending() api.Need {
	l.t.Helper()
	var ns api.Needs
	l.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns)
	if len(ns.Pending) != 1 {
		l.t.Fatalf("needs: %+v", ns)
	}
	return ns.Pending[0]
}

// An executor with no TOKEN asks to pair past the gate: by a name an app has, refused at once
// (409 name_taken, no card); by its own, the person at the host sees the code and allows it; the
// executor alone gets the TOKEN, once, as a new app. Denied, it hears so.
func TestExecPair(t *testing.T) {
	t.Parallel()
	l := startWith(t, func(s *Server, _ config.Config, _ string) { s.Remote = &remote.Hub{}; s.WatchMachines() })
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	if code := l.public("GET", "/v1/internal/agents", "", nil, nil); code != 401 {
		t.Fatalf("no login: %d", code)
	}
	old := l.newBot("home-pc")
	// A computer by that name already: names are unique among computers (an app's, not a
	// computer, is another's: kumo #4310).
	if _, _, err := l.s.gate().CreateApp("taken-pc", api.TypeComputer); err != nil {
		t.Fatal(err)
	}

	hello := api.PairRequest{Name: "taken-pc", OS: "windows", Arch: "x64", Program: "dsh-remote-iridium 0.1.0", Agents: []api.ExecAgent{{Agent: "dsh", Version: "0.2.2"}}, AgentShell: true}
	var taken api.Error
	if code := l.public("POST", "/v1/internal/pair", "", hello, &taken); code != 409 || taken.Code != "name_taken" || taken.NameError != "taken" {
		t.Fatalf("a taken name: %d %+v", code, taken)
	}
	var ns api.Needs
	if l.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns); len(ns.Pending) != 0 {
		t.Fatalf("a card for a taken name: %+v", ns.Pending)
	}
	hello.Name = "home-pc-2"
	var p api.Pairing
	if code := l.public("POST", "/v1/internal/pair", "", hello, &p); code != 200 || len(p.Code) != 4 || len(p.Request) != 32 {
		t.Fatalf("pair: %d %+v", code, p)
	}
	var st api.PairState
	if l.public("GET", "/v1/internal/pair/"+p.Request, "", nil, &st); st.Status != "pending" || st.Token != "" {
		t.Fatalf("pending: %+v", st)
	}
	if code := l.public("GET", "/v1/internal/pair/nope", "", nil, nil); code != 422 {
		t.Fatalf("no such request: %d", code)
	}
	cf := l.pending()
	if cf.Kind != api.NeedAppJoin || cf.Name != "home-pc-2" || cf.Code != p.Code || cf.App != nil || cf.Pair == nil || cf.Pair.Type != "computer" ||
		cf.Pair.OS != "windows" || len(cf.Pair.Agents) != 0 || cf.Pair.Shell == nil || !*cf.Pair.Shell || cf.Pair.AgentShell {
		t.Fatalf("the card: %+v %+v", cf, cf.Pair)
	}
	// An agent may not answer; the person at the host allows it.
	l.want(403, "agent", "POST", "/v1/internal/needs/"+cf.ID, api.NeedAnswer{Allow: true}, nil)
	var ans api.NeedReply
	var raw string
	// The name it is allowed by is the one it asked with: none is taken.
	if code := l.do("socket", "POST", "/v1/internal/needs/"+cf.ID, map[string]any{"allow": true, "name": "other"}, nil); code != 400 {
		t.Fatalf("allow with a name: %d", code)
	}
	if code := l.do("socket", "POST", "/v1/internal/needs/"+cf.ID, map[string]any{"allow": true}, &raw); code != 200 {
		t.Fatalf("allow: %d %s", code, raw)
	}
	json.Unmarshal([]byte(raw), &ans)
	if ans.State != "allowed" || ans.Name != "home-pc-2" || strings.Contains(raw, "ir_") {
		t.Fatalf("the answer: %s", raw)
	}
	l.public("GET", "/v1/internal/pair/"+p.Request, "", nil, &st)
	if st.Status != "allowed" || !strings.HasPrefix(st.Token, "ir_") {
		t.Fatalf("allowed: %+v", st)
	}
	if code := l.public("GET", "/v1/internal/pair/"+p.Request, "", nil, nil); code != 422 {
		t.Fatalf("the TOKEN twice: %d", code)
	}
	// A computer's TOKEN is its executor's: nothing but /v1/internal/exec (Satori's events neither).
	var refused api.Error
	if code := l.public("GET", "/v1/internal/me", st.Token, nil, &refused); code != 403 || refused.Code != "no_permission" {
		t.Fatalf("the executor's app asks who it is: %d %+v", code, refused)
	}
	if code := l.public("GET", "/v1/internal/me", old.Token, nil, nil); code != 200 {
		t.Fatalf("the app by the name it asked with: %d", code)
	}
	var as api.Apps
	l.want(200, "socket", "GET", "/v1/internal/apps", nil, &as)
	if i := slices.IndexFunc(as.Apps, func(a api.App) bool { return a.Name == "home-pc-2" }); i < 0 || as.Apps[i].Type != "computer" {
		t.Fatalf("listed: %+v", as.Apps)
	}
	if _, ok := (satoriBackend{l.s}).AppByToken(httptest.NewRequest("GET", "/v1/events", nil), st.Token); ok {
		t.Fatal("the computer's TOKEN opens Satori's events")
	}

	// It connects: listed, online; gone, still listed, away.
	exe, err := executor.New(executor.Options{URL: "ws" + strings.TrimPrefix(l.base, "http") + "/v1/internal/exec", Token: st.Token, State: t.TempDir(), Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = exe.Run(ctx); close(done) }()
	machine := func(online bool) api.App {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			var as api.Apps
			l.want(200, "socket", "GET", "/v1/internal/apps", nil, &as)
			var with []api.App
			for _, a := range as.Apps {
				if a.Computer != nil && !a.Host {
					with = append(with, a)
				}
			}
			if len(with) == 1 && with[0].Online == online {
				return with[0]
			}
			if time.Now().After(deadline) {
				t.Fatalf("computers, want online %v: %+v", online, with)
			}
		}
	}
	m := machine(true)
	if c := m.Computer; m.Name != "home-pc-2" || c.OS != "linux" && c.OS != "darwin" || len(c.Agents) != 0 || c.Home == "" || c.SeenAt == 0 {
		t.Fatalf("the machine: %+v %+v", m, c)
	}
	// A Bot cannot see the private Computer.
	var pub api.Apps
	if l.public("GET", "/v1/internal/apps", old.Token, nil, &pub); pub.Full || len(pub.Invites) != 0 ||
		slices.ContainsFunc(pub.Apps, func(a api.App) bool { return a.ID == m.ID }) {
		t.Fatalf("the list to an app: %+v", pub)
	}
	// Its folders, for the picker; one made there.
	work := t.TempDir()
	for _, d := range []string{"proj", ".hidden"} {
		if err := os.Mkdir(filepath.Join(work, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A place written /@ir/<computer>@<node>/<path> (by its ID too), answered by its name (docs/node.md "名字").
	there := func(p string) string { return atComputer(l.s.placeName(m.ID), p) }
	var fl api.Folders
	l.want(200, "socket", "GET", "/v1/internal/folders?path="+url.QueryEscape(atComputer(m.ID, work)), nil, &fl)
	if fl.Path != there(work) || !slices.Equal(fl.Folders, []string{"proj"}) || fl.Parent != there(filepath.Dir(work)) {
		t.Fatalf("folders there: %+v", fl)
	}
	var made api.FolderReply
	l.want(200, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: there(work), Name: "new"}, &made)
	if st, err := os.Stat(filepath.Join(work, "new")); err != nil || !st.IsDir() || made.Path != there(filepath.Join(work, "new")) {
		t.Fatalf("made there: %+v %v", made, err)
	}
	// What fails there said as here: one there (已存在), one the system refuses (无权限); a dot
	// name made as any (kumo #4740).
	var e api.Error
	if l.want(409, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: atComputer(m.ID, work), Name: "new"}, &e); e.Code != "exists" {
		t.Errorf("one there: %+v", e)
	}
	l.want(400, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: atComputer(m.ID, work), Name: "a/b"}, nil)
	l.want(200, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: atComputer(m.ID, work), Name: ".secret"}, nil)
	if _, err := os.Stat(filepath.Join(work, ".secret")); err != nil {
		t.Errorf("a dot-named folder made there: %v", err)
	}
	if os.Geteuid() != 0 {
		locked := filepath.Join(work, "locked")
		if err := os.Mkdir(locked, 0o555); err != nil {
			t.Fatal(err)
		}
		e = api.Error{}
		if l.want(403, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: atComputer(m.ID, locked), Name: "x"}, &e); e.Code != "system_denied" {
			t.Errorf("refused by the system there: %+v", e)
		}
	}
	cancel()
	<-done
	exe.Close()
	machine(false)
	l.want(409, "socket", "GET", "/v1/internal/folders?path="+url.QueryEscape(atComputer(m.ID, "~")), nil, nil)
	// Claude at the machine as any agent (away now: not a refusal).
	if code := l.sat("socket", "channel.create", createBody(api.NewSession{Agent: api.AgentClaude, Cwd: atComputer("home-pc-2", "/")}), nil); code == 403 {
		t.Fatal("claude refused at the machine")
	}

	// Denied.
	l.public("POST", "/v1/internal/pair", "", api.PairRequest{Name: "lab"}, &p)
	cf = l.pending()
	l.want(200, "socket", "POST", "/v1/internal/needs/"+cf.ID, api.NeedAnswer{Allow: false}, nil)
	st = api.PairState{}
	if l.public("GET", "/v1/internal/pair/"+p.Request, "", nil, &st); st.Status != "denied" || st.Token != "" {
		t.Fatalf("denied: %+v", st)
	}

	// Its app removed, it is not listed.
	l.want(200, "socket", "DELETE", "/v1/internal/apps/"+atRef("home-pc-2"), nil, nil)
	var as2 api.Apps
	if l.want(200, "socket", "GET", "/v1/internal/apps", nil, &as2); slices.ContainsFunc(as2.Apps, func(a api.App) bool { return a.Computer != nil && !a.Host }) {
		t.Fatalf("a removed machine: %+v", as2.Apps)
	}
}

// Its Bot revoked, an executor's connection ends at once, not when it next connects, and it is
// not taken again.
func TestRevokeDropsExecutor(t *testing.T) {
	t.Parallel()
	hub := &remote.Hub{}
	l := startWith(t, func(s *Server, _ config.Config, _ string) { s.Remote = hub; s.WatchMachines() })
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	var tok testApp
	tok = l.newComputer("pc")
	exe, err := executor.New(executor.Options{URL: "ws" + strings.TrimPrefix(l.base, "http") + "/v1/internal/exec", Token: tok.Token, State: t.TempDir(), Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var ended error
	go func() { ended = exe.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; exe.Close() })
	connected := func() bool { _, ok := hub.Machine(tok.App.ID).Hello(); return ok }
	until := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("waiting for %s", what)
			}
		}
	}
	l.joined(hub, tok.App.ID)
	l.want(200, "socket", "DELETE", "/v1/internal/apps/"+atRef("pc"), nil, nil)
	until("its connection to end", func() bool { return !connected() })
	// It tries again, is refused, and gives up.
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the revoked executor was not refused when it connected again")
	}
	if !errors.Is(ended, executor.ErrRefused) || connected() {
		t.Fatalf("the revoked executor connecting again: %v, connected %v", ended, connected())
	}
}

// asksPair asks from outside, as no one, for a program to connect as m says: its pairing, the need.
func (l *live) asksPair(m api.PairRequest) (api.Pairing, api.Need) {
	l.t.Helper()
	var p api.Pairing
	if code := l.public("POST", "/v1/internal/pair", "", m, &p); code != 200 || p.Code == "" || p.Request == "" {
		l.t.Fatalf("asking: %d %+v", code, p)
	}
	return p, l.pending() // asked again before it is answered: still one
}

// paired is what the program that asked as p is told, taken once.
func (l *live) paired(as string, p api.Pairing) api.PairState {
	l.t.Helper()
	var st, again api.PairState
	l.want(200, as, "GET", "/v1/internal/pair/"+p.Request, nil, &st)
	if l.do(as, "GET", "/v1/internal/pair/"+p.Request, nil, &again); again.Token != "" {
		l.t.Error("its TOKEN given twice")
	}
	return st
}

// A program that asks as no one waits on a person, who gives it a Bot nothing has connected to yet
// or a new one, their own, and the channels it joins; the program is told its TOKEN, the Bot and
// the channels.
func TestPairProgram(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	var free api.App
	l.want(200, "socket", "POST", "/v1/internal/apps", api.NewApp{Name: "free"}, &free)
	given := l.madeBot(api.NewApp{Name: "given"}) // a TOKEN nothing has used yet
	taken := l.madeBot(api.NewApp{Name: "taken"})
	if code := l.public("POST", "/v1/meta", taken.Token, nil, nil); code != 200 {
		t.Fatalf("its program: %d", code)
	}
	pc := l.newComputer("pc")
	ch := l.create(200, "socket", api.NewSession{Cwd: atHost(l.work)})

	m := api.PairRequest{Name: "koishi", Program: "Koishi", Channel: ch}
	l.asksPair(m)
	p, nd := l.asksPair(m)
	if nd.Kind != api.NeedAppJoin || nd.Name != "koishi" || nd.Code != p.Code || nd.Pair == nil || nd.Pair.Type != "" || nd.Pair.Program != "Koishi" || nd.Pair.Channel != ch {
		t.Fatalf("the need: %+v", nd)
	}
	for _, x := range []struct {
		want int
		code string
		a    api.NeedAnswer
	}{
		{422, "no_such_app", api.NeedAnswer{}},
		{422, "no_such_app", api.NeedAnswer{Bot: "bot:nobody"}},
		{422, "no_such_app", api.NeedAnswer{Bot: pc.App.ID}},
		{409, "bot_connected", api.NeedAnswer{Bot: taken.App.ID}},
		{422, "bad_name", api.NeedAnswer{Make: "a/b"}},
		{422, "no_such_channel", api.NeedAnswer{Bot: free.ID, Channels: []string{"nowhere"}}},
	} {
		x.a.Allow = true
		var e api.Error
		if code := l.do("socket", "POST", "/v1/internal/needs/"+nd.ID, x.a, &e); code != x.want || e.Code != x.code {
			t.Errorf("answered %+v: %d %+v, want %d %s", x.a, code, e, x.want, x.code)
		}
	}
	// Turned down as said, it still waits, and nothing was made.
	if l.pending().ID != nd.ID {
		t.Fatal("the request is gone")
	}

	answers := func(nd api.Need, p api.Pairing, a api.NeedAnswer) api.PairState {
		t.Helper()
		a.Allow = true
		l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, a, nil)
		st := l.paired("bare", p)
		if st.Status != "allowed" || !strings.HasPrefix(st.Token, "ir_") || st.Endpoint == "" {
			t.Fatalf("allowed by %+v: %s as %s at %q", a, st.Status, st.Login, st.Endpoint)
		}
		return st
	}
	st := answers(nd, p, api.NeedAnswer{Make: "春香", Channels: []string{ch}})
	made, ok := l.s.appRef("春香")
	if !ok || made.Owner != l.s.meID() || st.Name != "春香" || st.Login != l.s.personID(made.ID) || len(st.Channels) != 1 || st.Channels[0].ID != ch || !l.s.botIn(ch, st.Login) {
		t.Fatalf("a new Bot: %+v, told %+v", made, st)
	}
	var meta struct {
		Logins []struct {
			Platform string              `json:"platform"`
			User     struct{ ID string } `json:"user"`
		} `json:"logins"`
	}
	if code := l.public("POST", "/v1/meta", st.Token, nil, &meta); code != 200 || len(meta.Logins) != 1 || meta.Logins[0].User.ID != st.Login {
		t.Fatalf("meta: %d %+v", code, meta)
	}
	hdr := http.Header{"Satori-Platform": {meta.Logins[0].Platform}, "Satori-User-ID": {st.Login}, "Authorization": {"Bearer " + st.Token}}
	var chans struct{ Data []struct{ ID string } }
	if code := l.doWith("", "POST", "/v1/channel.list", map[string]any{}, &chans, hdr); code != 200 || !slices.ContainsFunc(chans.Data, func(c struct{ ID string }) bool { return c.ID == ch }) {
		t.Fatalf("channel.list: %d %+v", code, chans)
	}

	var outside string
	if code := l.doWith("", "POST", "/v1/message.create", map[string]any{"channel_id": l.create(200, "socket", api.NewSession{Cwd: atHost(l.work)}), "content": "hi"}, &outside, hdr); code != 422 || !strings.Contains(outside, "ir bot join") {
		t.Errorf("a channel it is not in: %d %s", code, outside)
	}

	// One with a TOKEN nothing used: a new TOKEN, the old one dead.
	p, nd = l.asksPair(m)
	if st = answers(nd, p, api.NeedAnswer{Bot: given.App.ID}); st.Login != l.s.personID(given.App.ID) || len(st.Channels) != 0 {
		t.Fatalf("a Bot not connected yet: %+v", st.Login)
	}
	if code := l.public("POST", "/v1/meta", given.Token, nil, nil); code != 401 {
		t.Errorf("its old TOKEN: %d", code)
	}
	// Nobody's: its creator is now who allowed it.
	none := l.newBot("none")
	p, nd = l.asksPair(m)
	answers(nd, p, api.NeedAnswer{Bot: none.App.ID})
	if info, _ := l.s.appRef(none.App.ID); info.Owner != l.s.meID() {
		t.Errorf("a Bot with no creator, connected: %+v", info)
	}
	// Denied: nothing more.
	p, nd = l.asksPair(m)
	l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{}, nil)
	if st = l.paired("bare", p); st.Status != "denied" {
		t.Fatalf("denied: %s", st.Status)
	}
}

// ir bot by one who may itself, in person or by an agent in a turn of theirs: connected at once,
// no need, the Bot made its asker's person's; a Bot's creator who does not manage, their own only.
func TestPairProgramAtOnce(t *testing.T) {
	t.Parallel()
	l, ch, second := two(t)
	asks := func(as string, m api.PairRequest) api.PairState {
		t.Helper()
		var p api.Pairing
		l.want(200, as, "POST", "/v1/internal/pair", m, &p)
		var ns api.Needs
		if l.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns); p.Code != "" || p.Request == "" || len(ns.Pending) != 0 {
			t.Fatalf("%s asks %+v: %+v, waiting %+v", as, m, p, ns.Pending)
		}
		return l.paired(as, p)
	}
	for i, as := range []string{"socket", "agent-in:" + second} {
		name := fmt.Sprintf("bot%d", i)
		st := asks(as, api.PairRequest{Name: name, Make: true, Channel: ch})
		info, ok := l.s.appRef(name)
		if !ok || info.Owner != l.s.meID() || st.Status != "allowed" || st.Token == "" || st.Login != l.s.personID(info.ID) || !l.s.botIn(ch, st.Login) {
			t.Fatalf("%s makes %+v, told %s as %s", as, info, st.Status, st.Login)
		}
		// Nothing used its TOKEN: connected again, a new one. No Bot of a name is made unless asked.
		if again := asks(as, api.PairRequest{Name: name}); again.Token == "" || again.Token == st.Token || again.Login != st.Login || len(again.Channels) != 1 || again.Channels[0].ID != ch {
			t.Fatalf("%s connects it again: %s as %s in %+v", as, again.Status, again.Login, again.Channels)
		}
		var e api.Error
		if l.want(422, as, "POST", "/v1/internal/pair", api.PairRequest{Name: "nobody"}, &e); e.Code != "no_such_app" {
			t.Fatalf("no such Bot: %+v", e)
		}
	}
	// Who does not manage: their own Bot at once, a new one only as a person allows it.
	mate := l.addGuest("mate")
	mine := l.newBot("mine")
	l.setBotOwner(mine.App.ID, mate)
	var p api.Pairing
	if code := l.asLogin(l.s.webToken, mate, "POST", "/v1/internal/pair", api.PairRequest{Name: "mine"}, &p); code != 200 || p.Code != "" {
		t.Fatalf("a Bot's creator: %d %+v", code, p)
	}
	for _, m := range []api.PairRequest{{Name: "bot0"}, {Name: "new", Make: true}} {
		if code := l.asLogin(l.s.webToken, mate, "POST", "/v1/internal/pair", m, &p); code != 200 || p.Code == "" {
			t.Errorf("one who does not manage asks %+v: %d, its code %q", m, code, p.Code)
		}
	}
}
