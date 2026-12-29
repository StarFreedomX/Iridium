package server

import (
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestHandColorChoices(t *testing.T) {
	t.Parallel()
	l := start(t)
	a := api.NewMember{Agent: api.AgentClaude, Color: "#369", PreviewColor: "yellow"}
	b := api.NewMember{Agent: api.AgentClaude, Color: "rgb(52,102,153)"}
	setup := &api.ChannelSetup{Agents: []api.NewMember{a, b}}
	room := api.NewSession{Cwd: atHost(l.work), Members: setup}
	if code := l.createFault(409, "web", room); code != "color_taken" {
		t.Fatal(code)
	}
	room.Members = nil
	ch := l.create(200, "web", room)
	var refusal api.Error
	before := l.said("web", ch)
	l.wantSat(409, "web", "message.create", map[string]any{"channel_id": ch, "content": "do not send", "_data": map[string]any{"members": setup}}, &refusal)
	if refusal.Code != "color_taken" || !slices.Equal(before, l.said("web", ch)) || len(l.memberIDs(ch)) != 0 {
		t.Fatalf("partial hand: %+v", refusal)
	}
	path := "/v1/internal/channels/" + ch + "/members"
	var ms api.ChannelMembers
	l.want(200, "web", "POST", path, a, &ms)
	id := l.agentOf(ch)
	if !slices.ContainsFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session == id && m.Color == "#336699" }) {
		t.Fatal(ms.Members)
	}
	l.want(409, "web", "POST", path, b, &refusal)
	if refusal.Code != "color_taken" {
		t.Fatal(refusal)
	}
	b.Color = "invalid"
	l.want(400, "web", "POST", path, b, &refusal)
	if refusal.Code != "bad_color" {
		t.Fatal(refusal)
	}
}

func TestLinkedAgentColor(t *testing.T) {
	t.Parallel()
	host, room := start(t), start(t)
	peer := pairLink(t, host, room)
	ch := room.create(200, "web", api.NewSession{Cwd: atHost(room.work), Agent: api.AgentClaude, Color: "#369"})
	var ms api.ChannelMembers
	room.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: peer.App, Nick: "Helper", Color: "orange"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == peer.App })
	if i < 0 {
		t.Fatal(ms.Members)
	}
	far := ms.Members[i]
	path := "/v1/internal/members/" + url.PathEscape(far.Member)
	var refusal api.Error
	patch := func(color api.Color) api.ProfilePatch { return api.ProfilePatch{Color: &color} }
	room.want(409, "web", "PATCH", path, patch("#33669a"), &refusal)
	if refusal.Code != "color_taken" || host.s.agentColors.Get(far.Session) != "orange" {
		t.Fatal(refusal)
	}
	room.want(200, "web", "PATCH", path, patch("#eee"), nil)
	if host.s.agentColors.Get(far.Session) != "#eeeeee" {
		t.Fatal("colour not saved on the host")
	}
	room.send("web", ch, api.Send{Text: "@Helper HOLD"})
	waitFarTurn(t, host, room, far.Session)
	self := func(status int, c api.Color) {
		t.Helper()
		host.want(status, "agent-in:"+far.Session, "PATCH", "/v1/internal/self", patch(c), nil)
	}
	self(409, "#336698")
	self(200, "#eee")
	self(200, "#eeeeef")
	self(400, "unknown")
	self(200, "")
	if host.s.agentColors.Get(far.Session) != "" {
		t.Fatal("colour not cleared")
	}
}

func TestGuestAgentColor(t *testing.T) {
	t.Parallel()
	w := newAccessWorld(t)
	path := "/v1/internal/members/" + w.helperA
	if status, body := w.do('B', "PATCH", path, []byte(`{"color":"#111"}`), ""); status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	if status, _ := w.do('B', "PATCH", path, []byte(`{"color":"blue","persona":"new"}`), ""); status != 403 {
		t.Fatal(status)
	}
	if status, _ := w.do('B', "PATCH", "/v1/internal/members/"+w.helperB, []byte(`{"color":"red"}`), ""); status < 400 {
		t.Fatal(status)
	}
}

// Two members edited at once cannot both take the same free colour.
func TestConcurrentAgentColors(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Agent: "claude", Color: "red"})
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: "claude", Color: "green"}, nil)
	start := make(chan struct{})
	var wg sync.WaitGroup
	var status [2]int
	for i, id := range l.memberIDs(ch) {
		wg.Go(func() {
			<-start
			status[i] = l.do("web", "PATCH", "/v1/internal/members/"+id, api.ProfilePatch{Color: new(api.Color("#111"))}, nil)
		})
	}
	close(start)
	wg.Wait()
	slices.Sort(status[:])
	if status != [2]int{200, 409} {
		t.Fatalf("colour claims: %v", status)
	}
}
