package server

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Each member's Harness and Link offering (kumo #975, #994, #1005): a host row uses the kinds of
// its Harness (a new row every kind); an Admin (and the Master) may offer kinds within their own
// Harness over a Link, whereas a non-admin cannot; a Link's offers already made stay.
func TestMemberHarness(t *testing.T) {
	t.Parallel()
	l := start(t)
	peer := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	master := l.addGuest("master")
	admin := l.addGuest("admin")
	member := l.addGuest("member")
	l.want(200, "socket", "PUT", "/v1/internal/machines/host/master", api.SetMaster{Who: l.s.personID(master)}, nil)
	if err := l.s.setHostAccess(admin, store.Access{Admin: true}); err != nil {
		t.Fatal(err)
	}
	if err := l.s.setHostAccess(member, store.Access{Bash: true, All: true, Harness: []string{api.AllHarness}}); err != nil {
		t.Fatal(err)
	}
	as := func(login, method, path string, body, out any) int {
		t.Helper()
		return l.asLogin(l.s.webToken, login, method, path, body, out)
	}
	set := func(by, who string, isAdmin bool, harness []string) int {
		t.Helper()
		return as(by, http.MethodPut, grantPath("host", who), api.MachineGrant{Admin: isAdmin, Harness: harness}, nil)
	}
	canLink := func(login string, kind api.Agent) bool {
		t.Helper()
		var list []api.AgentInfo
		if code := as(login, "GET", "/v1/internal/agents", nil, &list); code != 200 {
			t.Fatalf("agents: %d", code)
		}
		i := slices.IndexFunc(list, func(a api.AgentInfo) bool { return a.Agent == kind })
		return i >= 0 && list[i].CanLink
	}
	hostRow := func(who string) store.Access {
		t.Helper()
		m, err := l.s.st.AccessList(store.Host)
		if err != nil {
			t.Fatal(err)
		}
		return m.Users[l.s.personID(who)]
	}

	// A new row uses every kind; the kinds' rosters are gone.
	if a := hostRow(admin); !slices.Equal(a.Harness, []string{api.AllHarness}) {
		t.Fatalf("a new row: %+v", a)
	}
	if code := as(admin, "GET", "/v1/internal/machines/agent:claude/access", nil, nil); code != 422 {
		t.Fatalf("agent:claude's roster: %d, want 422", code)
	}
	// Master and Admin can offer kinds in their Harness; non-admin member cannot.
	if !canLink(master, api.AgentClaude) || !canLink(admin, api.AgentClaude) || canLink(member, api.AgentClaude) {
		t.Fatal("canLink: Master and Admin yes, non-admin member no")
	}

	// Cannot edit oneself.
	if code := set(admin, l.s.personID(admin), true, []string{"claude"}); code != 403 {
		t.Fatalf("editing oneself: %d, want 403", code)
	}
	newLink := func(by string) (serverlink.View, int) {
		var v serverlink.View
		code := as(by, "POST", "/v1/internal/serverlinks", serverlink.NewLink{Name: "Hub", URL: peer.base, As: "spoke"}, &v)
		return v, code
	}
	if _, code := newLink(member); code != 403 {
		t.Fatalf("non-admin creates Link: %d, want 403", code)
	}
	// Limit admin's Harness to claude alone -> canLink follows admin's own Harness; creating a Link needs Admin.
	if code := set(master, l.s.personID(admin), true, []string{"claude"}); code != 200 {
		t.Fatalf("set admin Harness: %d", code)
	}
	if !canLink(admin, api.AgentClaude) || canLink(admin, api.AgentCodex) {
		t.Fatal("canLink follows admin's own Harness")
	}
	if _, code := newLink(admin); code != 200 {
		t.Fatalf("an Admin creates Link: %d", code)
	}

	// Harness: a kind out of it is neither started nor called; the Master's has every kind.
	if code := set(master, l.s.personID(admin), true, []string{"nope"}); code != 400 {
		t.Fatalf("an unknown kind: %d, want 400", code)
	}
	ch := l.create(200, "socket", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)})
	call := func(login string) int {
		t.Helper()
		return l.satAs(login, "message.create", map[string]any{"channel_id": ch, "content": `<at name="claude"/> hi`}, nil)
	}
	if code := set(master, l.s.personID(admin), true, []string{"codex"}); code != 200 {
		t.Fatalf("Harness set: %d", code)
	}
	if code := l.satAs(admin, "channel.create", createBody(api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)}), nil); code != 403 {
		t.Fatalf("started out of its Harness: %d, want 403", code)
	}
	if code := call(admin); code != 403 {
		t.Fatalf("called out of its Harness: %d, want 403", code)
	}
	if code := call(master); code != 200 {
		t.Fatalf("the Master calls it: %d", code)
	}
	if code := set(master, l.s.personID(admin), true, []string{"codex", "claude", "codex"}); code != 200 {
		t.Fatalf("Harness widened: %d", code)
	}
	if a := hostRow(admin); !slices.Equal(a.Harness, []string{"codex", "claude"}) {
		t.Fatalf("Harness kept once each: %+v", a.Harness)
	}
	if code := l.satAs(admin, "channel.create", createBody(api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)}), nil); code != 200 {
		t.Fatalf("started in its Harness: %d", code)
	}
}

func TestHarnessVisibilityAndFarWake(t *testing.T) {
	t.Parallel()
	provider, client := start(t), start(t)
	_, nodeProvider := pairBoth(t, provider, client)
	linkID, ok := provider.s.links.Of(client.s.self)
	if !ok {
		t.Fatal("missing Link on provider")
	}

	g, err := client.s.st.AddWorkspace("dev", client.work)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := provider.s.st.AddWorkspace("shared", provider.work)
	if err != nil {
		t.Fatal(err)
	}

	guest := client.addGuest("ichiryu")
	if err := client.s.setHostAccess(guest, store.Access{Guilds: []int64{g}, Harness: []string{}}); err != nil {
		t.Fatal(err)
	}
	provider.want(200, "socket", "PUT", grantPath("link:"+linkID, client.s.personID(client.s.meID())), api.MachineGrant{Admin: true, All: true, Harness: []string{api.AllHarness}}, nil)
	provider.want(200, "socket", "PUT", grantPath("link:"+linkID, client.s.personID(guest)), api.MachineGrant{Guilds: []int64{pg}, Harness: []string{"claude"}}, nil)

	// 1. GET /v1/internal/agents marks denied kinds for a restricted caller without host Harness.
	var guestAgents []api.AgentInfo
	if code := client.asLogin(client.s.webToken, guest, "GET", "/v1/internal/agents", nil, &guestAgents); code != 200 {
		t.Fatalf("guest GET agents: %d", code)
	}
	for _, a := range guestAgents {
		if !a.Denied {
			t.Fatalf("guest with empty host Harness should have %s denied: %+v", a.Agent, a)
		}
	}

	// 2. GET /v1/internal/roles hides bound roles outside the caller's Harness locally and via ?channel= over a Link.
	client.want(200, "socket", "POST", "/v1/internal/roles", api.NewRole{Name: "LocalClaude", Agent: api.AgentClaude, Persona: "p"}, nil)
	var guestRoles []api.Role
	if code := client.asLogin(client.s.webToken, guest, "GET", "/v1/internal/roles", nil, &guestRoles); code != 200 {
		t.Fatalf("guest GET roles: %d", code)
	}
	if len(guestRoles) != 0 {
		t.Fatalf("guest should see no bound local roles without host Harness, got %+v", guestRoles)
	}

	provider.want(200, "socket", "POST", "/v1/internal/roles", api.NewRole{Name: "AllowedClaude", Agent: api.AgentClaude, Persona: "p"}, nil)
	provider.want(200, "socket", "POST", "/v1/internal/roles", api.NewRole{Name: "BlockedCodex", Agent: api.AgentCodex, Persona: "p"}, nil)
	pch := provider.create(200, "socket", api.NewSession{Cwd: atHost(provider.work), Workspace: pg})
	var chRoles []api.Role
	qCh := "?channel=" + url.QueryEscape(nodeProvider+"/"+pch)
	if code := client.asLogin(client.s.webToken, guest, "GET", "/v1/internal/roles"+qCh, nil, &chRoles); code != 200 {
		t.Fatalf("guest GET remote channel roles: %d", code)
	}
	if len(chRoles) != 1 || chRoles[0].Name != "AllowedClaude" {
		t.Fatalf("remote ?channel= roles must still filter by Link Harness, got %+v", chRoles)
	}

	// 3. Waking a linked peer's agent in a local channel follows what that peer's Link grants the caller
	// (claude allowed, codex refused), while waking a local client agent still requires host Harness.
	ch := client.create(200, "web", api.NewSession{Cwd: atHost(client.work), Workspace: g})
	var localMs api.ChannelMembers
	client.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "LocalBot"}, &localMs)
	li := slices.IndexFunc(localMs.Members, func(m api.ChannelMember) bool { return m.Session != "" })
	if li < 0 {
		t.Fatalf("local agent missing in members: %+v", localMs.Members)
	}
	localBot := localMs.Members[li].Member
	addRemote := func(kind api.Agent, nick string) api.ChannelMember {
		known := map[string]bool{}
		var before api.ChannelMembers
		client.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &before)
		for _, m := range before.Members {
			known[m.Member] = true
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			var raw string
			code := client.do("web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: nodeProvider, Agent: kind, Nick: nick}, &raw)
			if code == 200 {
				var after api.ChannelMembers
				client.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &after)
				for _, m := range after.Members {
					if m.Session != "" && !known[m.Member] {
						return m
					}
				}
				t.Fatalf("added provider %s (%s) not found in members: %+v", kind, nick, after.Members)
			}
			if time.Now().After(deadline) {
				t.Fatalf("adding provider %s (%s): %d %s", kind, nick, code, raw)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	farClaude := addRemote(api.AgentClaude, "Shinichi")
	farCodex := addRemote(api.AgentCodex, "UnsharedCodex")
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if gr, known := client.s.receivedGrant(caller{Identity: client.s.webWho(guest, "")}, provider.s.self); known && slices.Equal(gr.Harness, []string{"claude"}) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("guest Link grant from provider not synced")
		}
	}

	if code := client.satAs(guest, "message.create", map[string]any{"channel_id": ch, "content": `<at id="` + localBot + `"/> hi`}, nil); code != 403 {
		t.Fatalf("guest calling local agent without host Harness: %d, want 403", code)
	}
	if code := client.satAs(guest, "message.create", map[string]any{"channel_id": ch, "content": `<at id="` + farCodex.Member + `"/> hi`}, nil); code != 403 {
		t.Fatalf("guest calling linked provider agent without peer Harness: %d, want 403", code)
	}
	if code := client.satAs(guest, "message.create", map[string]any{"channel_id": ch, "content": `<at id="` + farClaude.Member + `"/> guest-woke-far`}, nil); code != 200 {
		t.Fatalf("guest calling linked provider agent granted by peer: %d, want 200", code)
	}
	client.waitSaid("web", ch, "ok: #", "guest-woke-far")

	// 4. When the peer's LinkAccess is unknown (e.g. right after restart or while offline),
	// waking falls back to local mayStart instead of refusing an Admin with a false peer-Harness 403.
	savedAccess, hadAccess := client.s.receivedAccess.Load(provider.s.self)
	if !hadAccess {
		t.Fatal("expected provider receivedAccess to be cached")
	}
	client.s.receivedAccess.Delete(provider.s.self)
	client.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": `<at id="` + farClaude.Member + `"/> unknown-peer-admin`}, nil)
	client.waitSaid("web", ch, "ok: #", "unknown-peer-admin")
	if code := client.satAs(guest, "message.create", map[string]any{"channel_id": ch, "content": `<at id="` + farClaude.Member + `"/> unknown-peer-guest`}, nil); code != 403 {
		t.Fatalf("guest without local Harness calling far agent while peer access unknown: %d, want 403", code)
	}
	client.s.receivedAccess.Store(provider.s.self, savedAccess)

	// 5. Full end-to-end channel script and local agent-turn waking a linked far agent,
	// while mayWakeKind refuses a script or agent turn whose holder lacks peer Harness on provider.
	farShown := client.s.ch.ShownIn(ch, farClaude.Session)
	scriptPath := "/v1/internal/channels/" + ch + "/scripts"
	client.want(200, "web", "POST", scriptPath, api.NewScript{
		Name: "pingfar",
		Run:  `echo "@` + farShown + ` from-script-stdout"`,
		On:   []api.Trigger{{Command: "/pingfar"}},
	}, nil)
	var srun api.ScriptRun
	client.want(200, "web", "POST", scriptPath+"/pingfar/run", api.ScriptTry{Text: "go"}, &srun)
	client.waitSaid("web", ch, "ok: #", "from-script-stdout")
	client.wantSat(200, "script-in:"+ch+"/pingfar", "message.create", map[string]any{"channel_id": ch, "content": `<at name="` + farShown + `"/> from-script-irsay`}, nil)
	client.waitSaid("web", ch, "ok: #", "from-script-irsay")
	pingScript, ok, err := client.s.st.Script(ch, "pingfar")
	if err != nil || !ok {
		t.Fatalf("load pingfar script: ok=%v err=%v", ok, err)
	}
	if err := client.s.mayWakeKind(client.s.activeScriptCaller(pingScript), farClaude.Session); err != nil {
		t.Fatalf("mayWakeKind for authorized channel script: %v", err)
	}

	scripter := client.addGuest("scripter")
	if err := client.s.setHostAccess(scripter, store.Access{Bash: true, Guilds: []int64{g}, Harness: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	provider.want(200, "socket", "PUT", grantPath("link:"+linkID, client.s.personID(scripter)), api.MachineGrant{Guilds: []int64{pg}, Harness: []string{"codex"}}, nil)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if gr, known := client.s.receivedGrant(caller{Identity: client.s.webWho(scripter, "")}, provider.s.self); known && slices.Equal(gr.Harness, []string{"codex"}) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("scripter Link grant from provider not synced")
		}
	}
	if code := client.asLogin(client.s.webToken, scripter, "POST", scriptPath, api.NewScript{
		Name: "deniedfar",
		Run:  `echo noop`,
		On:   []api.Trigger{{Command: "/deniedfar"}},
	}, nil); code != 200 {
		t.Fatalf("scripter create script: %d", code)
	}
	deniedScript, ok, err := client.s.st.Script(ch, "deniedfar")
	if err != nil || !ok {
		t.Fatalf("load deniedfar script: ok=%v err=%v", ok, err)
	}
	if err := client.s.mayWakeKind(client.s.activeScriptCaller(deniedScript), farClaude.Session); err == nil {
		t.Fatal("mayWakeKind for channel script without peer Harness: got nil, want Denied")
	}

	localSid := localMs.Members[li].Session
	client.s.noteOrigin(caller{Identity: client.s.webWho(scripter, "")}, localSid, "")
	if err := client.s.mayWakeKind(caller{Identity: client.s.webWho(scripter, ""), agent: true, session: localSid}, farClaude.Session); err == nil {
		t.Fatal("mayWakeKind for agent turn without peer Harness: got nil, want Denied")
	}
	client.s.noteOrigin(caller{Identity: client.s.webWho(client.s.meID(), "")}, localSid, "")
	if err := client.s.mayWakeKind(caller{Identity: client.s.webWho(client.s.meID(), ""), agent: true, session: localSid}, farClaude.Session); err != nil {
		t.Fatalf("mayWakeKind for authorized agent turn: %v", err)
	}
	client.wantSat(200, "agent-in:"+localSid, "message.list", map[string]any{"channel_id": ch}, nil)
	client.wantSat(200, "agent-in:"+localSid, "message.create", map[string]any{"channel_id": ch, "content": `<at id="` + farClaude.Member + `"/> from-agent-turn`}, nil)
	client.waitSaid("web", ch, "ok: #", "from-agent-turn")

	// 6. GET /v1/internal/me carries the caller's host Harness so live Harness changes refresh client caches.
	if err := client.s.setHostAccess(guest, store.Access{Guilds: []int64{g}, Harness: []string{"claude", "agy"}}); err != nil {
		t.Fatal(err)
	}
	var me api.Me
	if code := client.asLogin(client.s.webToken, guest, "GET", "/v1/internal/me", nil, &me); code != 200 {
		t.Fatalf("guest GET me: %d", code)
	}
	if !slices.Equal(me.Harness, []string{"claude", "agy"}) {
		t.Fatalf("me.Harness = %+v, want [claude agy]", me.Harness)
	}
}
