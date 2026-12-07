package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/discover"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

// pairBoth pairs a to b both ways (docs/link.md "双向"): a's link to b, and b's back to a, both
// up. rm: a's sessions at b; node: a's app ID at b.
func pairBoth(t *testing.T, a, b *live) (rm *sessions.Remote, node string) {
	t.Helper()
	a.s.linkOrigin = a.base
	rm = pairLink(t, a, b)
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if id, ok := b.s.linkc.Of(rm.App); ok && b.s.linkc.Online(id) && b.s.linkc.Self(id) != "" {
			return rm, rm.App
		}
		if time.Now().After(deadline) {
			t.Fatalf("b never linked back to a: %+v", b.s.links.List())
		}
	}
}

// withDiscover gives the server its folder groups (Workspaces), as a daemon has them.
func withDiscover(t *testing.T) func(*Server, config.Config, string) {
	return func(s *Server, cfg config.Config, _ string) {
		empty := t.TempDir()
		s.Discover = discover.New(discover.Options{ClaudeDir: cfg.ClaudeHome, CodexHome: empty, PiSessions: empty, DshHome: empty, Store: s.st, Hub: s.hub, Procs: discover.ProcFS{Root: empty}, Logf: t.Logf})
	}
}

// followEvents is b's events as its page has them, from now: each event as it comes.
func followEvents(t *testing.T, l *live) <-chan satori.Event {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	dctx, dcancel := context.WithTimeout(ctx, 5*time.Second)
	defer dcancel()
	c, _, err := websocket.Dial(dctx, "ws"+strings.TrimPrefix(l.base, "http")+"/v1/events", &websocket.DialOptions{HTTPClient: l.web})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	b, _ := json.Marshal(map[string]any{"op": satori.OpIdentify, "body": satori.Identify{}})
	if err := c.Write(dctx, websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
	out := make(chan satori.Event, 1000)
	go func() {
		defer close(out)
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			var sig satori.Signal
			if json.Unmarshal(b, &sig) != nil || sig.Op != satori.OpEvent {
				continue
			}
			var ev satori.Event
			json.Unmarshal(sig.Body, &ev)
			out <- ev
		}
	}()
	return out
}

// Channels across a Link through Satori (docs/link.md "重新设计"): what A shares with B is at B
// as "<A>/<id>", by B's own link to A: listed after B's own, read, spoken in (at A by B's app's
// login of the one who speaks, approved at once, named as it is, "-2" where a channel has the
// name), changed only by who said them; A's events in B's outbox, their ids B's; nothing else of
// A's is there; B's guests have none of it; A gone, its rows stay, offline.
func TestLinkRemoteChannels(t *testing.T) {
	t.Parallel()
	b, a := start(t), startWith(t, withDiscover(t))
	_, node := pairBoth(t, a, b)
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
	a.wantSat(200, "web", "channel.create", map[string]any{"data": map[string]any{"name": "hall"}, "_data": map[string]any{"cwd": a.work}}, &made)
	hall := made.ID
	other := a.create(200, "socket", api.NewSession{Cwd: a.work})
	a.s.st.Assign(room, g, true)
	a.s.st.Assign(hall, g, true)
	a.s.st.Assign(other, h, true)
	// An agent of A's in room goes by Mio.
	a.want(200, "web", "POST", "/v1/internal/channels/"+room+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "Mio"}, nil)
	link := a.s.links.List()[0]
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+link.ID, api.ServerLinkPatch{Groups: &[]int64{g}}, nil)
	whose := link.App // B's app at A
	if whose == "" {
		t.Fatal("B is no app at A")
	}
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": room, "content": "hello from A"}, nil)
	here, there := node+"/"+room, node+"/"+other
	events := followEvents(t, b)

	// Listed after B's own: the group shared and its channels, A's rows of them, each saying its
	// node; not the other.
	var gl satori.List[satori.Guild]
	b.wantSat(200, "web", "guild.list", nil, &gl)
	gi := slices.IndexFunc(gl.Data, func(x satori.Guild) bool { return x.ID == fmt.Sprint(node, "/", g) })
	if gi < 0 || gl.Data[gi].Data == nil || gl.Data[gi].Data.Node != node || gl.Data[gi].Data.Path != "" ||
		slices.ContainsFunc(gl.Data, func(x satori.Guild) bool { return x.ID == fmt.Sprint(node, "/", h) || x.ID == node+"/"+satori.Loose }) {
		t.Fatalf("guilds: %+v", gl.Data)
	}
	var cl satori.List[satori.Channel]
	b.wantSat(200, "web", "channel.list", nil, &cl)
	i := slices.IndexFunc(cl.Data, func(c satori.Channel) bool { return c.ID == here })
	if i < 0 || cl.Data[i].Data == nil || cl.Data[i].Data.Node != node || cl.Data[i].Data.Offline || cl.Data[i].Data.Cwd != "" ||
		slices.ContainsFunc(cl.Data, func(c satori.Channel) bool { return c.ID == there }) {
		t.Fatalf("channels: %+v", cl.Data)
	}
	b.wantSat(200, "web", "channel.list", map[string]any{"guild_id": fmt.Sprint(node, "/", g)}, &cl)
	if len(cl.Data) != 2 {
		t.Fatalf("channels of the group: %+v", cl.Data)
	}
	var got satori.Channel
	b.wantSat(200, "web", "channel.get", map[string]any{"channel_id": here}, &got)
	if got.ID != here || got.Name != "room" {
		t.Fatalf("channel: %+v", got)
	}
	// Not shared: none, as one not there; nothing changed there.
	b.wantSat(422, "web", "channel.get", map[string]any{"channel_id": there}, nil)
	b.wantSat(422, "web", "message.list", map[string]any{"channel_id": there}, nil)
	b.wantSat(422, "web", "guild.get", map[string]any{"guild_id": fmt.Sprint(node, "/", h)}, nil)
	b.wantSat(422, "web", "message.create", map[string]any{"channel_id": there, "content": "x"}, nil)
	b.wantSat(403, "web", "channel.update", map[string]any{"channel_id": here, "data": map[string]any{"name": "x"}}, nil)
	b.wantSat(403, "web", "channel.delete", map[string]any{"channel_id": here}, nil)

	// Read: its words, the channel by its id here, A's people by "<node>/<id>".
	var ml satori.BidiList[satori.Message]
	b.wantSat(200, "web", "message.list", map[string]any{"channel_id": here}, &ml)
	j := slices.IndexFunc(ml.Data, func(m satori.Message) bool { return m.Content == "hello from A" })
	if j < 0 || ml.Data[j].Channel == nil || ml.Data[j].Channel.ID != here || ml.Data[j].User == nil ||
		!strings.HasPrefix(ml.Data[j].User.ID, node+"/") || ml.Data[j].User.XData == nil || ml.Data[j].User.XData.Node != node {
		t.Fatalf("read: %+v", ml.Data)
	}
	hello := ml.Data[j].ID

	// Said by B's person: at A by B's app's login of it, approved at once, named as it is (-2
	// where room has the name: A's own person goes by it too).
	var me api.Me
	b.want(200, "web", "GET", "/v1/internal/me", nil, &me)
	var sent []satori.Message
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": here, "content": "hi from B"}, &sent)
	if len(sent) != 1 || sent[0].ID == "" {
		t.Fatalf("sent: %+v", sent)
	}
	said := func(ch, text string) channel.Message {
		t.Helper()
		ms, _ := a.s.ch.List(ch, 0, -1, 100)
		k := slices.IndexFunc(ms, func(m channel.Message) bool { return m.Text == text })
		if k < 0 {
			t.Fatalf("%q not said in %s: %+v", text, ch, ms)
		}
		return ms[k]
	}
	m := said(room, "hi from B")
	if m.Author != whose+"/"+me.ID || !strings.HasPrefix(m.Name, me.Name) {
		t.Fatalf("at A: %q by %q, want %s/%s (%s)", m.Name, m.Author, whose, me.ID, me.Name)
	}
	if l, found, _ := a.s.st.Login(whose, me.ID); !found || l.ApprovedAt.IsZero() || l.Name != me.Name {
		t.Fatalf("its login at A: %+v %v", l, found)
	}
	var ns api.Needs
	a.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns)
	if slices.ContainsFunc(ns.Pending, func(n api.Need) bool { return n.Kind == api.NeedLoginJoin }) {
		t.Fatalf("asked at A: %+v", ns.Pending)
	}
	// Whom it was for, kept at A with its use; named there "<name> · <B>".
	if f, ok := a.s.linkForOf(m.Author); !ok || f.ID != me.ID {
		t.Fatalf("for, at A: %+v %v", f, ok)
	}
	if w, ok := a.s.usageWho(m.Author); !ok || !strings.HasSuffix(w.Name, " · "+a.s.Tag(whose)) || !strings.HasPrefix(w.Name, me.Name) {
		t.Fatalf("its usage name at A: %+v", w)
	}
	// Its own words changed; A's not.
	b.wantSat(403, "web", "message.update", map[string]any{"channel_id": here, "message_id": hello, "content": "changed"}, nil)
	b.wantSat(403, "web", "message.delete", map[string]any{"channel_id": here, "message_id": hello}, nil)
	b.wantSat(200, "web", "message.update", map[string]any{"channel_id": here, "message_id": sent[0].ID, "content": "hi from B, again"}, nil)
	said(room, "hi from B, again")

	// Two agents of B: a login each, by their own names; Mio is -2 in room alone.
	agent1 := b.create(200, "socket", api.NewSession{Cwd: b.work})
	agent2 := b.create(200, "socket", api.NewSession{Cwd: b.work})
	if err := b.s.ch.SetName(agent1, "Mio"); err != nil {
		t.Fatal(err)
	}
	if err := b.s.ch.SetName(agent2, "Ren"); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ agent, ch, text, name string }{
		{agent1, room, "Mio from B", "Mio-2"}, {agent1, hall, "Mio in the hall", "Mio"}, {agent2, room, "Ren from B", "Ren"},
	} {
		b.wantSat(200, "agent-in:"+x.agent, "message.list", map[string]any{"channel_id": node + "/" + x.ch}, nil)
		b.wantSat(200, "agent-in:"+x.agent, "message.create", map[string]any{"channel_id": node + "/" + x.ch, "content": x.text}, nil)
		if m := said(x.ch, x.text); m.Author != whose+"/agent:"+x.agent || m.Name != x.name {
			t.Fatalf("%s at A: %q by %q", x.text, m.Name, m.Author)
		}
	}
	if l, found, _ := a.s.st.Login(whose, "agent:"+agent1); !found || l.Name != "Mio" {
		t.Fatalf("Mio's login at A: %+v", l)
	}

	// Said at A: in B's outbox, its ids B's; B's own person's back as its own.
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": room, "content": "news from A"}, nil)
	b.wantSat(200, "web", "message.create", map[string]any{"channel_id": here, "content": "mine again"}, nil)
	var news, mine *satori.Event
	for deadline := time.After(15 * time.Second); news == nil || mine == nil; {
		select {
		case e := <-events:
			if e.Type == "message-created" && e.Message != nil {
				switch e.Message.Content {
				case "news from A":
					news = &e
				case "mine again":
					mine = &e
				}
			}
		case <-deadline:
			t.Fatalf("no events at B: %v %v", news, mine)
		}
	}
	if news.Channel == nil || news.Channel.ID != here || news.Guild == nil || news.Guild.ID != fmt.Sprint(node, "/", g) ||
		news.Message.User == nil || !strings.HasPrefix(news.Message.User.ID, node+"/") {
		t.Fatalf("A's event at B: %+v %+v %+v", news.Channel, news.Guild, news.Message.User)
	}
	if mine.Message.User == nil || mine.Message.User.ID != me.ID {
		t.Fatalf("B's own at B: %+v", mine.Message.User)
	}

	// Unread at B: read to "mine again"; A's words since are unread.
	b.want(200, "web", "POST", "/v1/internal/channels/"+url.PathEscape(here)+"/read", api.Read{Seq: mustSeq(t, mine.Message.ID)}, nil)
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": room, "content": "more from A"}, nil)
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
	ctx := context.Background()
	if _, err := (satoriBackend{b.s}).Forward(ctx, satori.Caller{App: gate.WebApp, Login: guest.ID}, node, "message.list", []byte(`{"channel_id":"`+room+`"}`)); !access.IsDenied(err) {
		t.Fatalf("a guest: %v", err)
	}

	// A gone: its rows as last known, offline.
	a.stop()
	for deadline := time.Now().Add(15 * time.Second); b.s.nodeOnline(node); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("still online")
		}
	}
	b.wantSat(200, "web", "channel.list", nil, &cl)
	i = slices.IndexFunc(cl.Data, func(c satori.Channel) bool { return c.ID == here })
	if i < 0 || cl.Data[i].Data == nil || !cl.Data[i].Data.Offline || cl.Data[i].Data.Node != node {
		t.Fatalf("offline: %+v", cl.Data)
	}
	b.wantSat(200, "web", "guild.list", nil, &gl)
	if gi := slices.IndexFunc(gl.Data, func(x satori.Guild) bool { return x.ID == fmt.Sprint(node, "/", g) }); gi < 0 || !gl.Data[gi].Data.Offline {
		t.Fatalf("offline guilds: %+v", gl.Data)
	}
	b.wantSat(409, "web", "message.list", map[string]any{"channel_id": here}, nil)
}

// An agent of B is held to what it read of A's channel (docs/channels.md "发送检查"): having read
// nothing, more than BehindMax there, refused with them; then it speaks.
func TestLinkRemoteBehind(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	_, node := pairBoth(t, a, b)
	g, err := a.s.st.CreateWorkspace("g", a.work+"/g")
	if err != nil {
		t.Fatal(err)
	}
	quiet := a.create(200, "socket", api.NewSession{Cwd: a.work})
	a.s.st.Assign(quiet, g, true)
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+a.s.links.List()[0].ID, api.ServerLinkPatch{Groups: &[]int64{g}}, nil)
	for n := range 13 {
		a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": quiet, "content": fmt.Sprintf("line %d", n)}, nil)
	}
	agent := "agent-in:" + b.create(200, "socket", api.NewSession{Cwd: b.work})
	var e api.Error
	if code := b.sat(agent, "message.create", map[string]any{"channel_id": node + "/" + quiet, "content": "first"}, &e); code != 409 || e.Code != "behind" || !strings.Contains(e.Message, "line 0") {
		t.Fatalf("behind: %d %+v", code, e)
	}
	b.wantSat(200, agent, "message.create", map[string]any{"channel_id": node + "/" + quiet, "content": "read it all"}, nil)
}

func mustSeq(t *testing.T, id string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscan(id, &n); err != nil {
		t.Fatalf("not a number: %q", id)
	}
	return n
}
