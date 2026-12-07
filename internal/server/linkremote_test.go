package server

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// Channels across a Link through Satori (docs/node.md "目标"): what A shares with B is at B as
// "<A>/<id>": listed after B's own, read, spoken in (its words A's as "<B>/<who>"), changed only
// by who said them, its events in B's outbox; nothing else of A's is there; B's guests and apps
// have none of it; an agent of B is held to what it read there; A gone, its rows stay, offline.
func TestLinkRemoteChannels(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	node := rm.App
	g, err := a.s.st.CreateWorkspace("g", a.work+"/g")
	if err != nil {
		t.Fatal(err)
	}
	h, err := a.s.st.CreateWorkspace("h", a.work+"/h")
	if err != nil {
		t.Fatal(err)
	}
	var made satori.Channel
	a.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": "room"}, "_data": map[string]any{"cwd": a.work}}, &made)
	room := made.ID
	other := a.create(200, "socket", api.NewSession{Cwd: a.work})
	a.s.st.Assign(room, g, true)
	a.s.st.Assign(other, h, true)
	link := a.s.links.List()[0]
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link.ID, api.ServerLinkPatch{Groups: &[]int64{g}}, nil)
	l, _ := a.s.links.Get(link.ID)
	whose := linkPeer{s: a.s, l: l}.whose()
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": room, "content": "hello from A"}, nil)
	here, there := node+"/"+room, node+"/"+other

	// B's outbox, as followed from now.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var events []satori.Event
	go b.s.sat.Follow(ctx, satori.Caller{App: gate.HostID, Login: gate.HostID}, 0, func(f satori.Forwarded) error {
		if strings.HasPrefix(f.Session, node+"/") {
			mu.Lock()
			events = append(events, f.Event)
			mu.Unlock()
		}
		return nil
	})

	// Listed after B's own: the group shared and its channel, A's row of it; not the other.
	var gl satori.List[satori.Guild]
	b.wantSat(200, "web", "guild.list", nil, &gl)
	ids := func(n int, id func(int) string) []string {
		var out []string
		for i := range n {
			out = append(out, id(i))
		}
		return out
	}
	gids := ids(len(gl.Data), func(i int) string { return gl.Data[i].ID })
	if !slices.Contains(gids, fmt.Sprint(node, "/", g)) || slices.Contains(gids, fmt.Sprint(node, "/", h)) || slices.Contains(gids, node+"/"+satori.Loose) {
		t.Fatalf("guilds: %v", gids)
	}
	var cl satori.List[satori.Channel]
	b.wantSat(200, "web", "channel.list", nil, &cl)
	i := slices.IndexFunc(cl.Data, func(c satori.Channel) bool { return c.ID == here })
	if i < 0 || cl.Data[i].Data == nil || cl.Data[i].Data.Node != node || cl.Data[i].Data.Offline || slices.ContainsFunc(cl.Data, func(c satori.Channel) bool { return c.ID == there }) {
		t.Fatalf("channels: %+v", cl.Data)
	}
	b.wantSat(200, "web", "channel.list", map[string]any{"guild_id": fmt.Sprint(node, "/", g)}, &cl)
	if len(cl.Data) != 1 || cl.Data[0].ID != here {
		t.Fatalf("channels of the group: %+v", cl.Data)
	}
	var got satori.Channel
	b.wantSat(200, "web", "channel.get", map[string]any{"channel_id": here}, &got)
	if got.ID != here || got.Name != "room" {
		t.Fatalf("channel: %+v", got)
	}
	// Not shared: none, as one not there.
	b.wantSat(422, "web", "channel.get", map[string]any{"channel_id": there}, nil)
	b.wantSat(422, "web", "message.list", map[string]any{"channel_id": there}, nil)
	b.wantSat(422, "web", "guild.get", map[string]any{"guild_id": fmt.Sprint(node, "/", h)}, nil)
	b.wantSat(422, "web", "channel.list", map[string]any{"guild_id": fmt.Sprint(node, "/", h)}, nil)
	// No channel made or changed there, by any name of A.
	b.wantSat(403, "web", "channel.update", map[string]any{"channel_id": here, "data": map[string]any{"name": "x"}}, nil)
	b.wantSat(403, "web", "channel.delete", map[string]any{"channel_id": here}, nil)

	// Read: its words, the channel by its id here.
	var ml satori.BidiList[satori.Message]
	b.wantSat(200, "web", "message.list", map[string]any{"channel_id": here}, &ml)
	j := slices.IndexFunc(ml.Data, func(m satori.Message) bool { return m.Content == "hello from A" })
	if j < 0 || ml.Data[j].Channel == nil || ml.Data[j].Channel.ID != here {
		t.Fatalf("read: %+v", ml.Data)
	}
	hello := ml.Data[j].ID

	// Said from B: at A by "<B>/<login>", its row made; its own words changed, not A's.
	var sent []satori.Message
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": here, "content": "hi from B"}, &sent)
	if len(sent) != 1 || sent[0].ID == "" {
		t.Fatalf("sent: %+v", sent)
	}
	ms, _ := a.s.ch.List(room, 0, -1, 100)
	k := slices.IndexFunc(ms, func(m channel.Message) bool { return m.Text == "hi from B" })
	if k < 0 || !strings.HasPrefix(ms[k].Author, whose+"/") || strings.Contains(ms[k].Author, "agent:") {
		t.Fatalf("at A: %+v", ms)
	}
	if u, ok := a.s.linkUserOf(ms[k].Author); !ok || !u.Joined || u.Name == "" || u.For == "" {
		t.Fatalf("its row at A: %+v %v", u, ok)
	}
	b.wantSat(403, "web", "message.update", map[string]any{"channel_id": here, "message_id": hello, "content": "changed"}, nil)
	b.wantSat(403, "web", "message.delete", map[string]any{"channel_id": here, "message_id": hello}, nil)
	b.wantSat(200, "web", "message.update", map[string]any{"channel_id": here, "message_id": sent[0].ID, "content": "hi from B, again"}, nil)

	// Said at A: in B's outbox, its ids B's.
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": room, "content": "news from A"}, nil)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		mu.Lock()
		n := slices.IndexFunc(events, func(e satori.Event) bool {
			return e.Type == "message-created" && e.Message != nil && strings.Contains(e.Message.Content, "news from A")
		})
		var e satori.Event
		if n >= 0 {
			e = events[n]
		}
		mu.Unlock()
		if n >= 0 {
			if e.Channel == nil || e.Channel.ID != here || e.Guild == nil || e.Guild.ID != fmt.Sprint(node, "/", g) {
				t.Fatalf("the event: %+v %+v", e.Channel, e.Guild)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no event at B: %+v", events)
		}
	}

	// Unread at B: read to "hi from B", then A's words since are unread.
	path := "/v1/internal/channels/" + url.PathEscape(here) + "/read"
	b.want(200, "web", "POST", path, api.Read{Seq: mustSeq(t, sent[0].ID)}, nil)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var u api.ChannelUnreads
		b.want(200, "web", "GET", "/v1/internal/unread", nil, &u)
		if x, ok := u[here]; ok && x.N >= 1 && x.End > x.Read {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("unread: %+v", u)
		}
	}

	// B's guests and apps: none of it.
	bot := b.newApp("qq").Token
	b.wantSat(403, bot, "message.list", map[string]any{"channel_id": here}, nil)
	b.wantSat(200, bot, "channel.list", nil, &cl)
	if slices.ContainsFunc(cl.Data, func(c satori.Channel) bool { return strings.HasPrefix(c.ID, node+"/") }) {
		t.Fatalf("listed to an app: %+v", cl.Data)
	}
	guest, err := b.s.gate().CreateWebLogin("visitor")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (satoriBackend{b.s}).Forward(ctx, satori.Caller{App: gate.WebApp, Login: guest.ID}, node, "message.list", []byte(`{"channel_id":"`+room+`"}`)); !access.IsDenied(err) {
		t.Fatalf("a guest: %v", err)
	}

	// An agent of B, having read nothing there: refused with what it missed, then speaks.
	agentB := "agent-in:" + b.create(200, "socket", api.NewSession{Cwd: b.work})
	for n := range relay.BehindMax + 1 {
		a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": room, "content": fmt.Sprintf("line %d", n)}, nil)
	}
	var e api.Error
	if code := b.sat(agentB, "message.create", map[string]any{"channel_id": here, "content": "first"}, &e); code != 409 || e.Code != "behind" || !strings.Contains(e.Message, "line 0") {
		t.Fatalf("behind: %d %+v", code, e)
	}
	b.wantSat(200, agentB, "message.create", map[string]any{"channel_id": here, "content": "read it all"}, nil)
	ms, _ = a.s.ch.List(room, 0, -1, 100)
	if k := slices.IndexFunc(ms, func(m channel.Message) bool { return m.Text == "read it all" }); k < 0 || ms[k].Author != whose+"/agent:"+strings.TrimPrefix(agentB, "agent-in:") {
		t.Fatalf("an agent's at A: %+v", ms)
	}

	// A gone: its rows as last known, offline.
	a.s.links.Close()
	for deadline := time.Now().Add(10 * time.Second); rm.Online(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("still online")
		}
	}
	b.wantSat(200, "web", "channel.list", nil, &cl)
	i = slices.IndexFunc(cl.Data, func(c satori.Channel) bool { return c.ID == here })
	if i < 0 || cl.Data[i].Data == nil || !cl.Data[i].Data.Offline {
		t.Fatalf("offline: %+v", cl.Data)
	}
	b.wantSat(200, "web", "guild.list", nil, &gl)
	if !slices.ContainsFunc(gl.Data, func(x satori.Guild) bool { return x.ID == fmt.Sprint(node, "/", g) }) {
		t.Fatalf("offline guilds: %+v", gl.Data)
	}
	b.wantSat(409, "web", "message.list", map[string]any{"channel_id": here}, nil)
}

func mustSeq(t *testing.T, id string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscan(id, &n); err != nil {
		t.Fatalf("not a number: %q", id)
	}
	return n
}
