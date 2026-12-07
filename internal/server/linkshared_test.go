package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
)

// A shares folder groups with B over its link (docs/link.md "共享"): none at first; one shared,
// B lists the channels in it and reads them; a group not shared is not there for B, its
// channels neither listed nor read, as if there were none; taken back, none again.
func TestLinkSharedGroups(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// At A: two channels, each in a folder group of its own, words said in each.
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
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": inB, "content": "words in gb"}, nil)
	links := a.s.links.List()
	if len(links) != 1 || len(links[0].Groups) != 0 {
		t.Fatalf("A's links: %+v", links)
	}
	link := links[0].ID

	shared := func() []api.Shared {
		t.Helper()
		var out []api.Shared
		b.want(200, "socket", "GET", "/v1/internal/shared", nil, &out)
		return out
	}
	// Nothing shared by default: nothing listed, nothing read.
	if got := shared(); len(got) != 0 {
		t.Fatalf("shared by default: %+v", got)
	}
	if _, err := rm.ReadShared(ctx, inA, 0); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("read with nothing shared: %v", err)
	}
	b.want(422, "socket", "GET", "/v1/internal/shared/"+rm.App+"/"+inA, nil, nil)

	// A group not there is refused; one there is kept.
	a.want(400, "socket", "PATCH", "/v1/internal/serverlinks/"+link, api.ServerLinkPatch{Groups: &[]int64{gb + 100}}, nil)
	a.want(422, "socket", "PATCH", "/v1/internal/serverlinks/nolink", api.ServerLinkPatch{Groups: &[]int64{ga}}, nil)
	var v api.ServerLink
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link, api.ServerLinkPatch{Groups: &[]int64{ga, ga}}, &v)
	if !slices.Equal(v.Groups, []int64{ga}) {
		t.Fatalf("kept: %+v", v.Groups)
	}

	// B: ga and its channel; gb and its channel, nowhere.
	got := shared()
	if len(got) != 1 || got[0].App != rm.App || !got[0].Online || len(got[0].Groups) != 1 || got[0].Groups[0].ID != ga || got[0].Groups[0].Name != "ga" {
		t.Fatalf("shared: %+v", got)
	}
	if len(got[0].Sessions) != 1 || got[0].Sessions[0].ID != inA || got[0].Sessions[0].Cwd != "" {
		t.Fatalf("shared channels: %+v", got[0].Sessions)
	}
	var pg api.SharedPage
	b.want(200, "socket", "GET", "/v1/internal/shared/"+rm.App+"/"+inA, nil, &pg)
	if !slices.ContainsFunc(pg.Messages, func(m api.SharedMessage) bool { return m.Text == "words in ga" }) {
		t.Fatalf("read: %+v", pg)
	}
	for _, m := range pg.Messages {
		if strings.Contains(m.Text, "gb") {
			t.Fatalf("another group's words: %+v", m)
		}
	}
	// Outside the groups shared: refused as one not there, by the route and by the call.
	b.want(422, "socket", "GET", "/v1/internal/shared/"+rm.App+"/"+inB, nil, nil)
	if _, err := rm.ReadShared(ctx, inB, 0); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("read outside: %v", err)
	}
	if _, err := rm.ReadShared(ctx, "nothing-there", 0); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("read of none: %v", err)
	}
	// An archived one is shared no more.
	a.s.st.Assign(inB, ga, true)
	archived := true
	a.wantSat(200, "socket", "channel.update", patchBody(inB, api.SessionPatch{Archived: &archived}), nil)
	if got := shared(); len(got) != 1 || len(got[0].Sessions) != 1 {
		t.Fatalf("archived listed: %+v", got)
	}
	// An agent of B (its turn the host's) reads what B's people do, by the node's ID or name
	// (kumo, 2026-12-07); never a channel not shared; it says nothing there by Satori (only by
	// POST internal/shared: TestLinkSharedSay).
	agentB := "agent-in:" + b.create(200, "socket", api.NewSession{Cwd: b.work})
	var byAgent []api.Shared
	b.want(200, agentB, "GET", "/v1/internal/shared", nil, &byAgent)
	if len(byAgent) != 1 || byAgent[0].App != rm.App || len(byAgent[0].Sessions) != 1 || byAgent[0].Sessions[0].ID != inA {
		t.Fatalf("shared, to an agent: %+v", byAgent)
	}
	node, ok := b.s.gate().Endpoint(rm.App)
	if !ok || node.Name == "" {
		t.Fatalf("A as a node at B: %+v", node)
	}
	for _, ref := range []string{rm.App + "/" + inA, node.Name + "/" + inA[:8]} {
		pg = api.SharedPage{}
		b.want(200, agentB, "GET", "/v1/internal/shared/"+ref, nil, &pg)
		if !slices.ContainsFunc(pg.Messages, func(m api.SharedMessage) bool { return m.Text == "words in ga" }) {
			t.Fatalf("read by %s, to an agent: %+v", ref, pg)
		}
	}
	b.want(422, agentB, "GET", "/v1/internal/shared/"+node.Name+"/"+inB, nil, nil)
	if code := b.sat(agentB, "message.create", map[string]any{"channel_id": inA, "content": "x"}, nil); code == 200 {
		t.Fatal("A's channel spoken in at B")
	}
	// No such Iridium; this one is none.
	b.want(422, "socket", "GET", "/v1/internal/shared/nobody/"+inA, nil, nil)
	b.want(422, agentB, "GET", "/v1/internal/shared/host/"+inA, nil, nil)

	// Taken back: none again.
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link, api.ServerLinkPatch{Groups: &[]int64{}}, &v)
	if got := shared(); len(got) != 0 || len(v.Groups) != 0 {
		t.Fatalf("taken back: %+v %+v", got, v.Groups)
	}
	b.want(422, "socket", "GET", "/v1/internal/shared/"+rm.App+"/"+inA, nil, nil)
}

// A file a shared channel's message names (ir:<id>) is read at B by that channel's path, as A
// gives it; a link no message there names, or one of a channel not shared, is none.
func TestLinkSharedFiles(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	g, err := a.s.st.CreateWorkspace("g", a.work+"/g")
	if err != nil {
		t.Fatal(err)
	}
	in := a.create(200, "socket", api.NewSession{Cwd: a.work})
	out := a.create(200, "socket", api.NewSession{Cwd: a.work})
	a.s.st.Assign(in, g, true)
	link := a.s.links.List()[0].ID
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link, api.ServerLinkPatch{Groups: &[]int64{g}}, nil)
	file := func(name, body string) string {
		t.Helper()
		p := filepath.Join(a.work, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := a.s.files.Link("", p)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimPrefix(l.Link, "ir:")
	}
	pic, other, apart := file("pic.txt", "the picture"), file("other.txt", "not named"), file("apart.txt", "elsewhere")
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": in, "content": "see ![a pic](ir:" + pic + ")"}, nil)
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": out, "content": "![](ir:" + apart + ")"}, nil)

	var pg api.SharedPage
	b.want(200, "socket", "GET", "/v1/internal/shared/"+rm.App+"/"+in, nil, &pg)
	i := slices.IndexFunc(pg.Messages, func(m api.SharedMessage) bool { return strings.Contains(m.Text, pic) })
	if i < 0 || len(pg.Messages[i].Files) != 1 || pg.Messages[i].Files[0].Ref != pic || pg.Messages[i].Files[0].Name != "pic.txt" {
		t.Fatalf("the message's files: %+v", pg.Messages)
	}
	base := "/v1/internal/shared/" + rm.App + "/" + in + "/files/"
	for _, p := range []string{base + pic, base + pic + "/thumb"} {
		var got string
		if code := b.do("socket", "GET", p, nil, &got); code != 200 || got != "the picture" {
			t.Fatalf("%s: %d %q", p, code, got)
		}
	}
	// An agent of B's people reads it too.
	agentB := "agent-in:" + b.create(200, "socket", api.NewSession{Cwd: b.work})
	b.want(200, agentB, "GET", base+pic, nil, nil)
	// Not named there; named only in a channel not shared; no link at all.
	for _, p := range []string{base + other, base + apart, "/v1/internal/shared/" + rm.App + "/" + out + "/files/" + apart, base + "notalink"} {
		if code := b.do("socket", "GET", p, nil, nil); code == 200 {
			t.Fatalf("%s read", p)
		}
	}
}

// B's people and agents speak in a channel A shares with it (kumo, 2026-12-07): said there as
// "<who> · <B>", their @ waking A's agents as a person's do; a channel not shared is none; an
// agent of B with more than BehindMax there unread, or one naming it, is refused with what it
// missed, and speaks once it has it.
func TestLinkSharedSay(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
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
	a.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": "quiet"}, "_data": map[string]any{"cwd": a.work}}, &made)
	quiet := made.ID
	out := a.create(200, "socket", api.NewSession{Cwd: a.work})
	a.s.st.Assign(room, g, true)
	a.s.st.Assign(quiet, g, true)
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+a.s.links.List()[0].ID, api.ServerLinkPatch{Groups: &[]int64{g}}, nil)
	base := "/v1/internal/shared/" + rm.App + "/"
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

	// A person of B: said in A's channel by its name and B's; its @ wakes A's agent.
	var ok api.SharedSaid
	b.want(200, "web", "POST", base+room, api.SharedSend{Text: "@" + nick + " hi from B"}, &ok)
	m := said(room, "@"+nick+" hi from B")
	if ok.Seq != m.Seq || !strings.HasSuffix(m.Name, " · Bee") || m.Kind != channel.KindUser || !strings.Contains(m.Author, "/") {
		t.Fatalf("said: %+v as %q by %q (%+v)", m.Seq, m.Name, m.Author, ok)
	}
	a.waitSaid("web", agent, "hi from B")
	// Not shared, or no words: refused.
	b.want(422, "web", "POST", base+out, api.SharedSend{Text: "x"}, nil)
	b.want(400, "web", "POST", base+room, api.SharedSend{Text: "  "}, nil)
	// Satori's message.create in "<node>/<channel>" says it the same way; quoting a message there.
	var sent []satori.Message
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": rm.App + "/" + room, "content": `<quote id="` + fmt.Sprint(ok.Seq) + `"/>by &lt;satori&gt;`}, &sent)
	if m := said(room, "by <satori>"); len(sent) != 1 || sent[0].ID != fmt.Sprint(m.Seq) || m.D.Quote != ok.Seq {
		t.Fatalf("by Satori: %+v %+v", sent, m)
	}
	if code := b.sat("web", "message.create", map[string]any{"channel_id": rm.App + "/" + out, "content": "x"}, nil); code != 422 {
		t.Fatalf("by Satori, not shared: %d", code)
	}

	// An agent of B, having read nothing of quiet: more than BehindMax there, refused with them.
	agentB := "agent-in:" + b.create(200, "socket", api.NewSession{Cwd: b.work})
	for i := range relay.BehindMax + 1 {
		a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": quiet, "content": fmt.Sprintf("line %d", i)}, nil)
	}
	var behind struct {
		Code   string              `json:"code"`
		Missed []api.SharedMessage `json:"missed"`
	}
	b.want(409, agentB, "POST", base+quiet, api.SharedSend{Text: "first"}, &behind)
	if behind.Code != "behind" || len(behind.Missed) != relay.BehindMax+1 {
		t.Fatalf("behind: %+v", behind)
	}
	// Given them, it speaks: as an agent of B, its words its own.
	b.want(200, agentB, "POST", base+quiet, api.SharedSend{Text: "read it all"}, &ok)
	mine := said(quiet, "read it all")
	who, _, _ := strings.Cut(mine.Name, " · ")
	if !strings.Contains(mine.Author, "/agent:") || who == "" || len(ok.Missed) != 0 {
		t.Fatalf("an agent's: %+v %+v", mine, ok)
	}
	// One that names it: read first. What it reads at the newest page counts as read.
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": quiet, "content": "@" + who + " over to you"}, nil)
	b.want(409, agentB, "POST", base+quiet, api.SharedSend{Text: "again"}, nil)
	b.want(200, agentB, "POST", base+quiet, api.SharedSend{Text: "again"}, nil)
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": quiet, "content": "@" + who + " and again"}, nil)
	b.want(200, agentB, "GET", base+quiet, nil, nil)
	b.want(200, agentB, "POST", base+quiet, api.SharedSend{Text: "seen"}, nil)
}
