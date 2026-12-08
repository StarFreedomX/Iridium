package server

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
)

// What a person here does to an agent of a channel another Iridium shares (docs/link.md "谁";
// kumo, 2026-12-08: 远端和本地一样): its model, effort, stop, its command (/compact), its
// wake-up, its model menu's list, out of the channel, done there as that person's login there,
// which that Iridium takes for a guest of the channels the link shares: what it lets such a guest
// do goes, what it does not comes back as its refusal. 存为角色 keeps a role here, of what that
// one says of the agent. A guest here does none of it.
func TestLinkRemoteActs(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	node, room, whose := remoteRoom(t, a, b)
	a.want(200, "web", "POST", "/v1/internal/channels/"+room+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "Mio"}, nil)
	a.want(200, "web", "POST", "/v1/internal/channels/"+room+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "Kai"}, nil)
	worker, kai := "", ""
	var ms api.ChannelMembers
	a.want(200, "web", "GET", "/v1/internal/channels/"+room+"/members", nil, &ms)
	for _, m := range ms.Members {
		switch {
		case m.Session != "" && m.Nick == "Kai":
			kai = m.Session
		case m.Session != "":
			worker = m.Session
		}
	}
	if worker == "" || kai == "" {
		t.Fatalf("no agent in room: %+v", ms)
	}
	ch := url.PathEscape(node + "/" + room)
	rec := url.PathEscape(node + "/" + worker)
	member := url.PathEscape(node + "/agent:" + worker)

	// Its model and effort, set from B.
	b.want(200, "web", "PUT", "/v1/internal/sessions/"+rec+"/model", api.SetModel{Model: "haiku"}, nil)
	b.want(200, "web", "PUT", "/v1/internal/sessions/"+rec+"/effort", api.SetEffort{Effort: "high"}, nil)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var st api.SessionState
		a.want(200, "web", "GET", "/v1/internal/sessions/"+worker, nil, &st)
		if st.Pick == "haiku" && st.Effort == "high" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("its model and effort at A: %q %q", st.Pick, st.Effort)
		}
	}
	// Its turn stopped, as a guest of the channel stops it.
	b.want(200, "web", "POST", "/v1/internal/sessions/"+rec+"/interrupt", nil, nil)
	// What it may run with, as A says.
	var choices api.AgentChoices
	b.want(200, "web", "GET", "/v1/internal/agents/claude/choices?channel="+ch, nil, &choices)

	// Its wake-up: senders named as here (B's own login, an agent of A's), as there at A.
	me := b.s.meID()
	on := []api.Trigger{{Message: &api.MessageTrigger{From: []string{"*", me, node + "/agent:" + kai}}}}
	var got api.ChannelMembers
	b.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/"+member, api.MemberPatch{On: &on}, &got)
	a.want(200, "web", "GET", "/v1/internal/channels/"+room+"/members", nil, &ms)
	at := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session == worker })
	if at < 0 || len(ms.Members[at].On) == 0 || ms.Members[at].On[0].Message == nil ||
		!slices.Equal(ms.Members[at].On[0].Message.From, []string{"*", whose + "/" + me, "agent:" + kai}) {
		t.Fatalf("its wake-up at A: %+v", ms.Members)
	}
	// The members as B has them: its ids, the wake-up's senders as here.
	b.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &got)
	at = slices.IndexFunc(got.Members, func(m api.ChannelMember) bool { return m.Member == node+"/agent:"+worker })
	if got.Channel != node+"/"+room || at < 0 || got.Members[at].Node != node || got.Members[at].Cwd != "" ||
		!slices.Equal(got.Members[at].On[0].Message.From, []string{"*", me, node + "/agent:" + kai}) {
		t.Fatalf("its members at B: %+v", got)
	}

	// A command to it: its alone, not said in the channel.
	var sent []satori.Message
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": node + "/" + room, "content": `<at id="` + node + `/agent:` + worker + `"/> /compact again`}, &sent)
	a.waitSaid("web", worker, " user /compact again")
	var page satori.BidiList[satori.Message]
	a.wantSat(200, "web", "message.list", map[string]any{"channel_id": room}, &page)
	for _, m := range page.Data {
		if strings.Contains(m.Content, "/compact") {
			t.Fatalf("a command said in the channel: %+v", m)
		}
	}

	// 存为角色: a role here, of what A says of it.
	var role api.Role
	b.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Session: node + "/" + worker}, &role)
	if role.Agent != api.AgentClaude || role.Name != "Mio" || role.Model != "haiku" || role.Effort != "high" {
		t.Fatalf("its role at B: %+v", role)
	}

	// What A does not let a guest do: a mode that asks nobody; an agent of a channel not shared.
	if code := b.do("web", "PUT", "/v1/internal/sessions/"+rec+"/mode", api.SetMode{Mode: "bypassPermissions"}, nil); code != 403 {
		t.Fatalf("a bypass mode from B: %d", code)
	}
	var made satori.Channel
	a.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": "hall"}, "_data": map[string]any{"cwd": a.work}}, &made)
	a.want(200, "web", "POST", "/v1/internal/channels/"+made.ID+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "Rio"}, nil)
	hidden := ""
	a.want(200, "web", "GET", "/v1/internal/channels/"+made.ID+"/members", nil, &ms)
	for _, m := range ms.Members {
		if m.Session != "" {
			hidden = m.Session
		}
	}
	if code := b.do("web", "PUT", "/v1/internal/sessions/"+url.PathEscape(node+"/"+hidden)+"/model", api.SetModel{Model: "haiku"}, nil); code < 400 {
		t.Fatalf("an agent of a channel not shared, from B: %d", code)
	}
	if code := b.do("web", "DELETE", "/v1/internal/channels/"+url.PathEscape(node+"/"+made.ID)+"/members/"+url.PathEscape(node+"/agent:"+hidden), nil, nil); code < 400 {
		t.Fatalf("a channel not shared, from B: %d", code)
	}

	// A guest of B's does none of it.
	guest := b.addGuest("visitor")
	as := http.Header{"Satori-Platform": {"ir_web"}, "Satori-User-ID": {guest}}
	for _, x := range []struct{ method, path string }{
		{"PUT", "/v1/internal/sessions/" + rec + "/model"},
		{"POST", "/v1/internal/sessions/" + rec + "/interrupt"},
		{"PATCH", "/v1/internal/channels/" + ch + "/members/" + member},
		{"DELETE", "/v1/internal/channels/" + ch + "/members/" + member},
	} {
		if code := b.doWith(b.s.webToken, x.method, x.path, map[string]any{}, nil, as); code != 403 {
			t.Fatalf("%s %s by a guest of B: %d", x.method, x.path, code)
		}
	}

	// Out of the channel.
	b.want(200, "web", "DELETE", "/v1/internal/channels/"+ch+"/members/"+member, nil, &got)
	a.want(200, "web", "GET", "/v1/internal/channels/"+room+"/members", nil, &ms)
	if slices.ContainsFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session == worker }) {
		t.Fatalf("still in the channel at A: %+v", ms.Members)
	}
}

// What a person here does to a channel another Iridium shares, as to one here (docs/link.md
// "对方 agent 的操作"; kumo, 2026-12-08: 远端和本地一样): its name (pin, colour), its profile and
// face, an agent added there (from what it has: its kinds, its roles), one taken out and archived
// and brought back, an agent's name, its UltraCode, its commands read, a question of a turn this
// one started answered: done there as this one's login there, a guest of the channels the link
// shares; what such a guest may not (archive a channel one not a guest is in, run a command), its
// refusal the answer.
func TestLinkRemoteChannelActs(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	node, room, _ := remoteRoom(t, a, b)
	here := node + "/" + room
	ch := url.PathEscape(here)
	var ms api.ChannelMembers

	// Renamed (its pin and colour the same call's _data, kept by a sessions index tests have none of).
	b.wantSat(200, "web", "channel.update", map[string]any{"channel_id": here, "data": map[string]any{"name": "lounge"}}, nil)
	if c, _ := a.s.ch.Channel(room); c.Name != "lounge" {
		t.Fatalf("its name at A: %q", c.Name)
	}
	// Archived: not where one not a guest is (A's host made it), A's refusal the answer.
	if code := b.sat("web", "channel.update", map[string]any{"channel_id": here, "_data": map[string]any{"archived": true}}, nil); code != 403 {
		t.Fatalf("archived from B: %d", code)
	}

	// Its profile and face.
	var card api.Profile
	b.want(200, "web", "PATCH", "/v1/internal/channels/"+ch, api.ProfilePatch{Avatar: strp("🌿")}, &card)
	b.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/profile", nil, &card)
	if card.ID != here || card.Name != "lounge" || !strings.HasPrefix(card.Avatar, "/v1/internal/nodes/") || !card.Mine {
		t.Fatalf("its profile from B: %+v", card)
	}
	var img bytes.Buffer
	_ = png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	b.want(200, "web", "PUT", "/v1/internal/channels/"+ch+"/avatar", map[string]any{"avatar": base64.StdEncoding.EncodeToString(img.Bytes())}, nil)
	if _, _, ok, _ := a.s.st.Avatar(channelAvatarKey(room)); !ok {
		t.Fatal("its face not at A")
	}

	// What there is to add there, A's: its kinds, its roles (their faces here).
	var kinds []api.AgentInfo
	b.want(200, "web", "GET", "/v1/internal/agents?channel="+ch, nil, &kinds)
	if !slices.ContainsFunc(kinds, func(k api.AgentInfo) bool { return k.Agent == api.AgentClaude }) {
		t.Fatalf("A's kinds: %+v", kinds)
	}
	a.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Name: "Sora", Agent: api.AgentClaude}, nil)
	var roles []api.Role
	b.want(200, "web", "GET", "/v1/internal/roles?channel="+ch, nil, &roles)
	at := slices.IndexFunc(roles, func(r api.Role) bool { return r.Name == "Sora" })
	if at < 0 {
		t.Fatalf("A's roles: %+v", roles)
	}
	// An agent added there, made there; one as A's role.
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "Mio"}, &ms)
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Role: roles[at].ID}, &ms)
	worker, sora := "", ""
	a.want(200, "web", "GET", "/v1/internal/channels/"+room+"/members", nil, &ms)
	for _, m := range ms.Members {
		switch {
		case m.Session != "" && m.Nick == "Mio":
			worker = m.Session
		case m.Session != "":
			sora = m.Session
		}
	}
	if worker == "" || sora == "" {
		t.Fatalf("not added at A: %+v", ms.Members)
	}
	// Not in another folder, not one of A's sessions: what a guest adds is a new agent in its folder.
	if code := b.do("web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Session: worker}, nil); code != 403 {
		t.Fatalf("a session of A's added from B: %d", code)
	}
	rec := url.PathEscape(node + "/" + worker)

	// Its name, its UltraCode.
	// (A session's name is kept by a sessions index tests have none of: past A's check is enough.)
	if code := b.do("web", "PATCH", "/v1/internal/sessions/"+rec, api.SessionPatch{Name: strp("Mira")}, nil); code == 403 || code == 404 {
		t.Fatalf("its name from B: %d", code)
	}
	if code := b.do("web", "PATCH", "/v1/internal/sessions/"+rec, api.SessionPatch{Color: new(api.ColorGreen)}, nil); code == 403 || code == 404 {
		t.Fatalf("its colour from B: %d", code)
	}
	if code := b.do("web", "PUT", "/v1/internal/sessions/"+rec+"/ultracode", map[string]any{"on": false}, nil); code >= 500 || code == 403 {
		t.Fatalf("its UltraCode from B: %d", code)
	}

	// Its commands read; none run.
	var scripts []map[string]any
	b.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/scripts", nil, &scripts)
	if code := b.do("web", "POST", "/v1/internal/channels/"+ch+"/scripts", map[string]any{"name": "x", "code": "1"}, nil); code != 403 {
		t.Fatalf("a command made from B: %d", code)
	}

	// A question of a turn B's person started: answered from B, by the channel's id.
	var sent []satori.Message
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": here, "content": `<at id="` + node + `/agent:` + worker + `"/> please QUESTION`}, &sent)
	var q api.Ask
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if s, err := a.s.m.State(worker); err == nil && len(s.Asks) > 0 {
			q = s.Asks[0]
			break
		}
		if time.Now().After(end) {
			t.Fatal("no question")
		}
	}
	for _, x := range []string{"#0.1", "#1.0", "#submit"} {
		b.wantSat(200, "web", "internal/button", map[string]any{"id": "ask:" + worker + ":" + q.RequestID + x, "channel_id": here}, nil)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if s, err := a.s.m.State(worker); err == nil && len(s.Asks) == 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the question answered from B still there")
		}
	}

	// Out and archived, then back.
	member := url.PathEscape(node + "/agent:" + sora)
	var got api.ChannelMembers
	b.want(200, "web", "DELETE", "/v1/internal/channels/"+ch+"/members/"+member+"?archive=1", nil, &got)
	if !slices.ContainsFunc(got.Archived, func(m api.ChannelMember) bool { return m.Member == node+"/agent:"+sora }) {
		t.Fatalf("not archived, as B has it: %+v", got)
	}
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/archived/"+member, nil, &got)
	a.want(200, "web", "GET", "/v1/internal/channels/"+room+"/members", nil, &ms)
	if !slices.ContainsFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session == sora }) {
		t.Fatalf("not back at A: %+v", ms.Members)
	}

	// Brought in with words (the empty channel's hand), as a guest brings one in.
	was := len(ms.Members)
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": here, "content": "hello", "_data": map[string]any{"members": map[string]any{"agents": []map[string]any{{"agent": "claude", "nick": "Rin"}}}}}, &sent)
	a.want(200, "web", "GET", "/v1/internal/channels/"+room+"/members", nil, &ms)
	if len(ms.Members) != was+1 || !slices.ContainsFunc(ms.Members, func(m api.ChannelMember) bool { return m.Nick == "Rin" }) {
		t.Fatalf("not brought in at A: %+v", ms.Members)
	}
}

// A channel made in a group a link shares, by a person of the other Iridium, as a guest of it
// makes one (docs/link.md "对方 agent 的操作"): in the group's folder, its id here "<node>/<id>";
// moved in the list, pinned, coloured there as such a guest does; not in another folder, not in
// a group not shared, not moved out of its group.
func TestLinkRemoteChannelCreate(t *testing.T) {
	t.Parallel()
	// Folder groups listed (Satori's guilds): folder discovery at A.
	b, a := start(t), startWith(t, withStartedDiscover(t))
	node, _, _ := remoteRoom(t, a, b)
	ws, err := a.s.st.Workspaces()
	if err != nil {
		t.Fatal(err)
	}
	g := slices.IndexFunc(ws, func(w store.Workspace) bool { return w.Name == "g" })
	if g < 0 {
		t.Fatalf("no group g: %+v", ws)
	}
	guild := fmt.Sprint(node, "/", ws[g].ID)
	var made satori.Channel
	b.wantSat(200, "web", "channel.create", map[string]any{"guild_id": guild, "data": map[string]any{"name": "new"}}, &made)
	id, ok := strings.CutPrefix(made.ID, node+"/")
	if !ok {
		t.Fatalf("its id at B: %q", made.ID)
	}
	c, is := a.s.ch.Channel(id)
	if !is || c.Name != "new" {
		t.Fatalf("not made at A: %+v", c)
	}
	var st api.SessionState
	a.want(200, "web", "GET", "/v1/internal/sessions/"+id, nil, &st)
	if st.Cwd != ws[g].Path || st.Workspace != ws[g].ID {
		t.Fatalf("its folder and group at A: %q %d", st.Cwd, st.Workspace)
	}
	// Moved in its group's list (dragged there), pinned, coloured: as a guest of it moves it.
	b.wantSat(200, "web", "channel.update", map[string]any{"channel_id": made.ID, "_data": map[string]any{"order": 12345, "pinned": true, "color": "blue"}}, nil)
	var rows []api.Session
	a.want(200, "web", "GET", "/v1/internal/sessions", nil, &rows)
	at := slices.IndexFunc(rows, func(r api.Session) bool { return r.ID == id })
	if at < 0 || rows[at].Order != 12345 || !rows[at].Pinned || rows[at].Color != "blue" {
		t.Fatalf("its place, pin and colour at A: %+v", rows)
	}
	// Not into another group.
	if code := b.sat("web", "channel.update", map[string]any{"channel_id": made.ID, "_data": map[string]any{"workspace": 0}}, nil); code < 400 {
		t.Fatalf("moved out of its group from B: %d", code)
	}
	// Another folder; a group not shared.
	if code := b.sat("web", "channel.create", map[string]any{"guild_id": guild, "_data": map[string]any{"cwd": a.work}}, nil); code < 400 {
		t.Fatalf("a channel in another folder from B: %d", code)
	}
	h, err := a.s.st.CreateWorkspace("h", a.work+"/h")
	if err != nil {
		t.Fatal(err)
	}
	if code := b.sat("web", "channel.create", map[string]any{"guild_id": fmt.Sprint(node, "/", h)}, nil); code < 400 {
		t.Fatalf("a channel in a group not shared from B: %d", code)
	}
}
