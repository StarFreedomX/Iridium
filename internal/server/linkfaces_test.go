package server

import (
	"image/color"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// The face of an agent A runs in a channel of B's is kept at B as it is read: A gone, B still
// shows it, its own, its role card's or its model's. A new one is read as A says its version.
func TestFarAgentFacesKept(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	_, node := pairBoth(t, a, b)
	model := "fake-model"
	red, green, blue := makeTestPNG(t, 600, 600, color.RGBA{220, 40, 40, 255}), makeTestPNG(t, 600, 600, color.RGBA{40, 180, 40, 255}), makeTestPNG(t, 600, 600, color.RGBA{40, 80, 220, 255})
	var role api.Role
	a.want(200, "web", "POST", "/v1/internal/roles", api.NewRole{Role: api.Role{Name: "R1", Agent: api.AgentClaude, Model: model, Persona: "p1", Avatar: green}}, &role)
	a.want(200, "web", "PUT", "/v1/internal/agents/claude/avatar?model="+url.QueryEscape(model), map[string]string{"avatar": blue}, nil)

	ch := b.create(200, "web", api.NewSession{Cwd: atHost(b.work)})
	path := "/v1/internal/channels/" + ch + "/members"
	var ms api.ChannelMembers
	for _, m := range []api.NewMember{
		{Node: node, Agent: api.AgentClaude, Model: model, Nick: "model"},
		{Node: node, Agent: api.AgentClaude, Role: role.ID, Nick: "role"},
		{Node: node, Agent: api.AgentClaude, Model: model, Nick: "own", Avatar: red},
	} {
		b.want(200, "web", "POST", path, m, &ms)
	}
	face := func(nick string) string {
		t.Helper()
		b.want(200, "web", "GET", path, nil, &ms)
		i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Nick == nick })
		if i < 0 || ms.Members[i].Avatar == "" {
			t.Fatalf("%s has no face at B: %+v", nick, ms.Members)
		}
		return ms.Members[i].Avatar
	}
	pics := map[string]string{}
	for _, nick := range []string{"model", "role", "own"} {
		for _, size := range []string{"", "&size=large"} {
			pics[nick+size] = b.wantRaw(200, "web", "GET", face(nick)+size, nil)
		}
	}
	// Changed where it runs: the new one, not the one kept.
	was, own := face("own"), ms.Members[slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Nick == "own" })].Session
	a.want(200, "web", "PUT", "/v1/internal/channels/"+own+"/avatar", map[string]string{"avatar": green}, nil)
	for end := time.Now().Add(5 * time.Second); face("own") == was; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("B never heard of the new face")
		}
	}
	if pics["own"] = b.wantRaw(200, "web", "GET", face("own"), nil); pics["own"] != pics["role"] {
		t.Fatal("B serves the face it kept, not the new one")
	}

	a.stop()
	for end := time.Now().Add(5 * time.Second); b.s.far.Remote(node).Online(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("A still online at B")
		}
	}
	for _, nick := range []string{"model", "role", "own"} {
		if got := b.wantRaw(200, "web", "GET", face(nick), nil); got != pics[nick] {
			t.Fatalf("%s: another face with A gone", nick)
		}
	}
	if got := b.wantRaw(200, "web", "GET", face("role")+"&size=large", nil); got != pics["role&size=large"] {
		t.Fatal("role: another large face with A gone")
	}
}

// A return visit (returnChannel: a channel of B's not shared with A, an agent of A's in it) shows
// the faces of the channel's agents, as its messages and members are read: none once A has no
// agent there.
func TestReturnVisitFaces(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	_, node := pairBoth(t, a, b)
	lid, _ := b.s.links.Of(a.s.self)
	for _, who := range []string{a.s.self + "/*", a.s.personID("local"), a.s.personID(a.s.meID())} {
		if err := b.s.st.ChangeAccess("link:"+lid, who, "", &store.Access{}); err != nil {
			t.Fatal(err)
		}
	}
	b.s.publishLinkAccess(lid)
	red := makeTestPNG(t, 64, 64, color.RGBA{220, 40, 40, 255})
	ch := b.create(200, "web", api.NewSession{Cwd: atHost(b.work)})
	path := "/v1/internal/channels/" + ch + "/members"
	var ms api.ChannelMembers
	b.want(200, "web", "POST", path, api.NewMember{Agent: api.AgentClaude, Nick: "theirs", Avatar: red}, &ms)
	theirs := ms.Members[len(ms.Members)-1].Session
	there := "/v1/internal/channels/" + url.PathEscape(b.s.self+"/"+theirs) + "/avatar"
	if code := a.do("web", "GET", there, nil, nil); code != 404 {
		t.Fatalf("the face of an agent in a channel A does not see: %d", code)
	}
	b.want(200, "web", "POST", path, api.NewMember{Node: node, Agent: api.AgentClaude, Nick: "ours", Avatar: red}, &ms)
	room := "/v1/internal/channels/" + url.PathEscape(b.s.self+"/"+ch) + "/members"
	for end := time.Now().Add(10 * time.Second); a.do("web", "GET", room, nil, &ms) != 200; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no return visit")
		}
	}
	n := 0
	for _, m := range ms.Members {
		if m.Nick != "theirs" && m.Nick != "ours" {
			continue
		}
		n++
		if !strings.HasPrefix(m.Avatar, "/v1/internal/nodes/") {
			t.Fatalf("%s's face: %q", m.Nick, m.Avatar)
		}
		a.want(200, "web", "GET", m.Avatar, nil, nil)
	}
	if n != 2 {
		t.Fatalf("the channel's agents at A: %+v", ms.Members)
	}
}
