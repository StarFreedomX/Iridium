package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// A shares folder groups with B over its link (docs/link.md "共享"): none at first; one shared,
// B lists the channels in it (Satori's channel.list, "<node>/<id>") and reads them; a group not
// shared is not there for B; an archived channel is shared no more; taken back, none again.
func TestLinkSharedGroups(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	_, node := pairBoth(t, a, b)
	ga, err := a.s.st.CreateWorkspace("ga", a.work+"/ga")
	if err != nil {
		t.Fatal(err)
	}
	gb, err := a.s.st.CreateWorkspace("gb", a.work+"/gb")
	if err != nil {
		t.Fatal(err)
	}
	inA := a.create(200, "socket", api.NewSession{Cwd: a.work})
	inB := a.create(200, "socket", api.NewSession{Cwd: a.work})
	a.s.st.Assign(inA, ga, true)
	a.s.st.Assign(inB, gb, true)
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": inA, "content": "words in ga"}, nil)
	links := a.s.links.List()
	if len(links) != 1 || len(links[0].Groups) != 0 {
		t.Fatalf("A's links: %+v", links)
	}
	link := links[0].ID
	remote := func() []string {
		t.Helper()
		var cl satori.List[satori.Channel]
		b.wantSat(200, "web", "channel.list", nil, &cl)
		var out []string
		for _, c := range cl.Data {
			if strings.HasPrefix(c.ID, node+"/") {
				out = append(out, c.ID)
			}
		}
		return out
	}
	// Nothing shared by default: nothing listed, nothing read.
	if got := remote(); len(got) != 0 {
		t.Fatalf("shared by default: %+v", got)
	}
	b.wantSat(422, "web", "message.list", map[string]any{"channel_id": node + "/" + inA}, nil)

	// A group not there is refused; one there is kept.
	a.want(400, "socket", "PATCH", "/v1/internal/serverlinks/"+link, api.ServerLinkPatch{Groups: &[]int64{gb + 100}}, nil)
	a.want(422, "socket", "PATCH", "/v1/internal/serverlinks/nolink", api.ServerLinkPatch{Groups: &[]int64{ga}}, nil)
	var v api.ServerLink
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link, api.ServerLinkPatch{Groups: &[]int64{ga, ga}}, &v)
	if !slices.Equal(v.Groups, []int64{ga}) {
		t.Fatalf("kept: %+v", v.Groups)
	}

	// B: ga's channel, read; gb's, nowhere.
	if got := remote(); !slices.Equal(got, []string{node + "/" + inA}) {
		t.Fatalf("shared: %+v", got)
	}
	var ml satori.BidiList[satori.Message]
	b.wantSat(200, "web", "message.list", map[string]any{"channel_id": node + "/" + inA}, &ml)
	if !slices.ContainsFunc(ml.Data, func(m satori.Message) bool { return m.Content == "words in ga" }) {
		t.Fatalf("read: %+v", ml.Data)
	}
	b.wantSat(422, "web", "message.list", map[string]any{"channel_id": node + "/" + inB}, nil)
	// An agent of B (its turn the host's) reads what B's people do.
	agentB := "agent-in:" + b.create(200, "socket", api.NewSession{Cwd: b.work})
	b.wantSat(200, agentB, "message.list", map[string]any{"channel_id": node + "/" + inA}, nil)
	// No such Iridium.
	b.wantSat(422, "web", "message.list", map[string]any{"channel_id": "nobody/" + inA}, nil)

	// An archived one is shared no more.
	a.s.st.Assign(inB, ga, true)
	archived := true
	a.wantSat(200, "socket", "channel.update", patchBody(inB, api.SessionPatch{Archived: &archived}), nil)
	if got := remote(); len(got) != 1 {
		t.Fatalf("archived listed: %+v", got)
	}

	// Taken back: none again.
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link, api.ServerLinkPatch{Groups: &[]int64{}}, &v)
	if got := remote(); len(got) != 0 || len(v.Groups) != 0 {
		t.Fatalf("taken back: %+v %+v", got, v.Groups)
	}
}

// B's people speak in a channel A shares with it (kumo, 2026-12-07), by Satori's message.create
// in "<node>/<channel>" over B's own link to A (docs/link.md "重新设计"): said there by B's app's
// login of the person, its @ waking A's agents as a person's do, a quote kept; a channel not
// shared is none.
func TestLinkSharedSay(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	_, node := pairBoth(t, a, b)
	g, err := a.s.st.CreateWorkspace("g", a.work+"/g")
	if err != nil {
		t.Fatal(err)
	}
	var made satori.Channel
	a.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": "room"}, "_data": map[string]any{"cwd": a.work}}, &made)
	room := made.ID
	var ms api.ChannelMembers
	a.want(200, "web", "POST", "/v1/internal/channels/"+room+"/members", api.NewMember{Agent: api.AgentClaude}, &ms)
	agent, nick := ms.Members[len(ms.Members)-1].Session, ms.Members[len(ms.Members)-1].Nick
	out := a.create(200, "socket", api.NewSession{Cwd: a.work})
	a.s.st.Assign(room, g, true)
	link := a.s.links.List()[0]
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link.ID, api.ServerLinkPatch{Groups: &[]int64{g}}, nil)
	said := func(ch, text string) channel.Message {
		t.Helper()
		got, err := a.s.ch.List(ch, 0, -1, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range got {
			if m.Text == text {
				return m
			}
		}
		t.Fatalf("%q not said in %s", text, ch)
		return channel.Message{}
	}
	var me api.Me
	b.want(200, "web", "GET", "/v1/internal/me", nil, &me)

	// A person of B: said in A's channel by B's app's login of it; its @ wakes A's agent.
	var sent []satori.Message
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": node + "/" + room, "content": "@" + nick + " hi from B"}, &sent)
	m := said(room, "@"+nick+" hi from B")
	if len(sent) != 1 || sent[0].ID != fmt.Sprint(m.Seq) || !strings.HasPrefix(m.Name, me.Name) || m.Kind != channel.KindUser || m.Author != link.App+"/"+me.ID {
		t.Fatalf("said: %+v as %q by %q (%+v)", m.Seq, m.Name, m.Author, sent)
	}
	a.waitSaid("web", agent, "hi from B")
	// Quoting a message there.
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": node + "/" + room, "content": `<quote id="` + fmt.Sprint(m.Seq) + `"/>by &lt;satori&gt;`}, nil)
	if m2 := said(room, "by <satori>"); m2.D.Quote != m.Seq {
		t.Fatalf("quoted: %+v", m2)
	}
	// Not shared, or no words: refused.
	if code := b.sat("web", "message.create", map[string]any{"channel_id": node + "/" + out, "content": "x"}, nil); code != 422 {
		t.Fatalf("not shared: %d", code)
	}
	if code := b.sat("web", "message.create", map[string]any{"channel_id": node + "/" + room, "content": "  "}, nil); code != 400 {
		t.Fatalf("no words: %d", code)
	}
}
