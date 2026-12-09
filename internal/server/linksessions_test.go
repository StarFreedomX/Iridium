package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

// pairLink links a to b (a offers claude as login claude): b's app for a, once a has dialed b's
// sessions connection.
func pairLink(t *testing.T, a, b *live) *sessions.Remote {
	t.Helper()
	var made serverlink.View
	a.want(200, "socket", "POST", "/v1/internal/serverlinks", serverlink.NewLink{Name: "Bee", URL: b.base, As: "east",
		Offered: []serverlink.OfferState{{Login: "claude", Agent: api.AgentClaude}}}, &made)
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ns api.Needs
		b.want(200, "socket", "GET", "/v1/internal/needs", nil, &ns)
		i := slices.IndexFunc(ns.Pending, func(n api.Need) bool { return n.Kind == api.NeedAppJoin && n.Name == "east" })
		if i >= 0 {
			b.want(200, "socket", "POST", "/v1/internal/needs/"+ns.Pending[i].ID, api.NeedAnswer{Allow: true}, nil)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no pairing need at B")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for {
		var apps api.Apps
		b.want(200, "socket", "GET", "/v1/internal/apps", nil, &apps)
		for _, x := range apps.Apps {
			if x.Type == "iridium" {
				if rm := b.s.far.Remote(x.ID); rm.Online() {
					return rm
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("A never served B its sessions")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// B asks A for a session of what A shares, and makes it one of its own Sessions: its state is
// A's, at A; what B sets is set there; its owner's settings are not B's to set.
func TestLinkSessions(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := rm.Open(ctx, sessions.Open{Login: "nobody"}); !errors.Is(err, session.ErrBadRequest) {
		t.Fatalf("a login not shared: %v", err)
	}
	// What it may start with, asked of a: its kind's here (the fake agent lists none till probed).
	if _, err := rm.Choices(ctx, "claude"); err != nil {
		t.Fatalf("choices: %v", err)
	}
	if _, err := rm.Choices(ctx, "nobody"); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("choices of none: %v", err)
	}
	id, err := rm.Open(ctx, sessions.Open{Login: "claude", Effort: "low"})
	if err != nil {
		t.Fatal(err)
	}
	b.s.far.Put(id, rm.App)
	st, err := b.s.ss.State(id)
	if err != nil || st.Node != rm.App || st.Agent != api.AgentClaude || st.Effort != "low" {
		t.Fatalf("B's state of it: %+v %v", st, err)
	}
	if err := b.s.ss.SetEffort(ctx, id, "high"); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.s.ss.State(id); st.Effort != "high" {
		t.Fatalf("set at A: %q", st.Effort)
	}
	if err := b.s.ss.SetMode(ctx, id, "plan"); err == nil {
		t.Fatal("B set A's mode")
	}
	// None of A's own: as if there were none.
	own, err := a.s.m.Create(ctx, api.NewSession{Agent: api.AgentClaude, Cwd: t.TempDir()}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	b.s.far.Put(own, rm.App)
	if _, err := b.s.ss.State(own); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("A's own session seen from B: %v", err)
	}
	// Its page's state at B is A's, as it changes there.
	b.s.far.Drop(own)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var got api.SessionState
		b.want(200, "socket", "GET", "/v1/internal/sessions/"+id, nil, &got)
		if got.Effort == "high" && got.Node == rm.App {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("B's page: %+v", got)
		}
	}
}

// Another Iridium's agent added to a channel here: its session made there and none here; called,
// it answers in the channel as an agent of this one's does; out of every channel, that Iridium
// is told it is done with.
func TestFarMember(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	own := b.agentOf(ch)
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: rm.App, Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Session != own })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	far, nick := ms.Members[i].Session, ms.Members[i].Shown
	if ms.Members[i].Node != rm.App {
		t.Fatalf("not at A: %+v", ms.Members[i])
	}
	if _, err := b.s.m.State(far); err == nil {
		t.Fatal("a session of B's own behind it")
	}
	if r, ok := b.s.farOf(far); !ok || r.App != rm.App || r.Login != "claude" {
		t.Fatalf("not kept as A's: %+v", r)
	}
	if _, err := a.s.m.State(far); err != nil {
		t.Fatalf("none at A: %v", err)
	}
	// A keeps B's call as its own too: the turn that took it is B's (route.Call.Ir).
	turns := make(chan string, 4)
	a.s.ss.Watch(func(n session.Notice) {
		if n.Session == far && n.Kind == session.NoticeTaken {
			turns <- n.Turn
		}
	})
	b.send("web", ch, api.Send{Text: "@" + nick + " ping"})
	b.waitSaid("web", ch, "ok: #", `<at name="`+nick+`"/> ping`)
	cs, err := a.s.st.TurnCalls(far, <-turns)
	if err != nil || len(cs) != 1 || cs[0].Ir == "" || cs[0].Channel != ch || cs[0].Seq == 0 {
		t.Fatalf("A's call: %+v %v", cs, err)
	}
	if ls := a.s.links.List(); len(ls) != 1 || cs[0].Ir != ls[0].ID {
		t.Fatalf("not B's link: %q", cs[0].Ir)
	}
	// A file it names is asked of A, never looked for here.
	b.want(422, "web", "GET", "/v1/internal/sessions/"+far+"/files/nope", nil, nil)
	// One A gives is served here as a file here is: sandboxed, never sniffed; what may run script
	// (SVG, XML, HTML, a type A says none of) never inline unless sandboxed.
	for name, body := range map[string]string{
		"x.svg":  `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"x.xml":  `<x:script xmlns:x="http://www.w3.org/1999/xhtml">alert(1)</x:script>`,
		"x.html": `<script>alert(1)</script>`,
		"noext":  `<html><script>alert(1)</script></html>`,
		"x.png":  "\x89PNG\r\n\x1a\n",
	} {
		p := filepath.Join(a.work, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := a.s.files.Link(far, p)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := b.web.Get(b.base + "/v1/internal/sessions/" + far + "/files/" + strings.TrimPrefix(l.Link, "ir:"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		h := resp.Header
		inline := strings.HasPrefix(h.Get("Content-Disposition"), "inline")
		if resp.StatusCode != 200 || !strings.HasSuffix(h.Get("Content-Security-Policy"), "; sandbox") || h.Get("X-Content-Type-Options") != "nosniff" ||
			inline != (name == "x.svg" || name == "x.png") || strings.Contains(h.Get("Content-Type"), "html") && inline {
			t.Fatalf("%s from A: %d %v", name, resp.StatusCode, h)
		}
	}
	// Out of the channel: A is told, and it is forgotten here.
	b.want(200, "web", "DELETE", "/v1/internal/channels/"+ch+"/members/agent:"+far, nil, nil)
	if b.s.far.Far(far) != "" {
		t.Fatal("still routed there")
	}
	if a.s.st.Kept("driven:"+far) != "" {
		t.Fatal("A still runs it for B")
	}
}

// A file said to an agent A runs for B is put into its uploads at A (Sessions.Upload) as it is
// given: it names A's path, whose bytes are the file's; B's path never reaches it (docs/link.md
// "会话接口").
func TestFarMemberFiles(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: rm.App, Agent: "claude", Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	far, nick := ms.Members[i].Session, ms.Members[i].Shown
	data := []byte("%PDF-1.4\n% a file of B's\n")
	var u api.Upload
	b.want(200, "web", "POST", "/v1/internal/sessions/"+ch+"/uploads", api.NewUpload{Name: "X.pdf", Size: int64(len(data))}, &u)
	put, err := b.s.files.Put(u.ID, 0, bytes.NewReader(data), int64(len(data)))
	if err != nil || put.Received != int64(len(data)) {
		t.Fatalf("put: %+v %v", put, err)
	}
	sum := sha256.Sum256(data)
	b.want(200, "web", "POST", "/v1/internal/uploads/"+u.ID+"/complete", api.CompleteUpload{Sha256: hex.EncodeToString(sum[:])}, &u)
	if u.File == nil || !strings.HasPrefix(u.File.Path, b.work) {
		t.Fatalf("B's upload: %+v", u)
	}
	b.send("web", ch, api.Send{Text: "@" + nick + " read it", Attachments: []string{u.File.Ref}})
	var given string
	for deadline := time.Now().Add(10 * time.Second); given == "" && time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		p, _ := a.s.ss.Messages(far, 0, 0)
		for _, bl := range p.Blocks {
			if bl.Kind == api.BlockKindUser && strings.Contains(bl.Text, "read it") {
				given = bl.Text
			}
		}
	}
	m := regexp.MustCompile("\\[附件\\] `([^`]+)`").FindStringSubmatch(given)
	if m == nil || strings.Contains(given, u.File.Path) || strings.Contains(given, b.work) {
		t.Fatalf("given at A:\n%s", given)
	}
	if got, err := os.ReadFile(m[1]); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("A's file %s: %q %v", m[1], got, err)
	}
	if st, err := a.s.ss.State(far); err != nil || !strings.HasPrefix(m[1], filepath.Join(st.Cwd, ".iridium", "uploads")) {
		t.Fatalf("not in its uploads at A: %s (%+v %v)", m[1], st, err)
	}
}

// A session B named by its own ID before 0.2.108 (A made another for it, and took B's ID for it
// on every call): after the upgrade 0.2.121-far-ids, A answers B's next Open by its own ID, and B
// renames every record of it to that one (its far row and last state, its place in the channel,
// name, card, overlay, messages); calls go by it, and A takes no other ID for it.
func TestFarIDs(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	own := b.agentOf(ch)
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: rm.App, Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Session != own })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	x, nick := ms.Members[i].Session, ms.Members[i].Shown
	b.send("web", ch, api.Send{Text: "@" + nick + " ping"})
	b.waitSaid("web", ch, "ok: #", `<at name="`+nick+`"/> ping`)
	if err := b.s.st.SetProfile(store.ChannelProfileKey(x), store.Profile{Avatar: "#2f4f6f"}); err != nil {
		t.Fatal(err)
	}
	if err := b.s.st.SetName(x, "Helper there"); err != nil {
		t.Fatal(err)
	}
	b.s.keepFarState(api.SessionState{Session: api.Session{ID: x, Agent: api.AgentClaude}})
	// As 0.2.108 left it: B names it by an ID of its own, A keeps that it is x. Its states from A
	// stop first (a call made after them: each told before its answer is had).
	b.s.far.Drop(x)
	if _, err := rm.Choices(ctx, "claude"); err != nil {
		t.Fatal(err)
	}
	const bid = "0a0a0a0a-1111-2222-3333-444444444444"
	if _, err := b.s.ch.ReID(x, bid); err != nil {
		t.Fatal(err)
	}
	b.s.far.Put(bid, rm.App)
	whose, _, _ := strings.Cut(a.s.st.Kept(session.DrivenKey+x), "/")
	a.s.st.Keep(drivesKey(whose, bid), x)
	a.s.st.Keep(session.DrivenKey+x, whose+"/"+bid)
	// A takes no ID but its own (no Alias).
	if err := b.s.ss.SetEffort(ctx, bid, "max"); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("called by B's ID: %v", err)
	}

	if err := b.s.upgradeFarIDs(); err != nil {
		t.Fatal(err)
	}
	if r, _ := b.s.farOf(bid); !r.Pending {
		t.Fatal("not asked again")
	}
	b.s.openPending(rm)

	if _, ok := b.s.farOf(bid); ok {
		t.Fatal("B's ID still kept")
	}
	if r, ok := b.s.farOf(x); !ok || r.Pending || r.App != rm.App || r.Login != "claude" {
		t.Fatalf("far row: %+v %v", r, ok)
	}
	if b.s.far.Far(x) != rm.App || b.s.far.Far(bid) != "" {
		t.Fatalf("routed: %q %q", b.s.far.Far(x), b.s.far.Far(bid))
	}
	if v := b.s.st.Kept(farStatePrefix + x); !strings.Contains(v, x) || b.s.st.Kept(farStatePrefix+bid) != "" {
		t.Fatalf("last state: %s", v)
	}
	if !slices.Contains(b.s.ch.Of(x), ch) || len(b.s.ch.Of(bid)) > 0 {
		t.Fatalf("in: %v %v", b.s.ch.Of(x), b.s.ch.Of(bid))
	}
	if p := b.s.st.Profile(store.ChannelProfileKey(x)); p.Avatar != "#2f4f6f" {
		t.Fatalf("card: %+v", p)
	}
	if o := b.s.st.Overlay(x); o.Name != "Helper there" {
		t.Fatalf("overlay: %+v", o)
	}
	msgs, err := b.s.st.ChannelMessages(ch, 0, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, m := range msgs {
		if strings.Contains(m.Author+m.Data+m.Ref+m.Text, bid) {
			t.Fatalf("names B's ID still: %+v", m)
		}
		if strings.Contains(m.Author, x) {
			named++
		}
	}
	if named == 0 {
		t.Fatalf("no message of it: %+v", msgs)
	}
	// A's own record of whose it is names it by its one ID now (its ir goes to B by it).
	if got := a.s.st.Kept(session.DrivenKey + x); got != whose+"/"+x {
		t.Fatalf("A's driven row: %q", got)
	}
	// Called by its one ID: in the channel, and set at A.
	b.send("web", ch, api.Send{Text: "@" + nick + " pong"})
	b.waitSaid("web", ch, "ok: #", `<at name="`+nick+`"/> pong`)
	if err := b.s.ss.SetEffort(ctx, x, "max"); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.s.ss.State(x); st.Effort != "max" {
		t.Fatalf("at A: %q", st.Effort)
	}
	// Asked by B's old ID, A answers its own; one A never ran for it is not carried on anew.
	if got, err := rm.Open(ctx, sessions.Open{Login: "claude", Resume: bid, Only: true}); err != nil || got != x {
		t.Fatalf("opened by B's ID: %q %v", got, err)
	}
	if _, err := rm.Open(ctx, sessions.Open{Login: "claude", Resume: "nope", Only: true}); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("made anew: %v", err)
	}
}

// The apps with a session pending are known without a read: loaded, kept, and unmarked once none
// of theirs is pending.
func TestFarPending(t *testing.T) {
	t.Parallel()
	b := start(t)
	b.s.st.Keep(farPrefix+"p1", `{"app":"east","login":"claude","pending":true}`)
	b.s.st.Keep(farPrefix+"p2", `{"app":"west","login":"claude"}`)
	b.s.loadFar()
	if !b.s.farPending.apps["east"] || b.s.farPending.apps["west"] {
		t.Fatalf("loaded: %v", b.s.farPending.apps)
	}
	// Its Iridium not connected: still pending, so still marked.
	b.s.openPending(b.s.far.Remote("east"))
	if !b.s.farPending.apps["east"] {
		t.Fatal("unmarked while pending")
	}
	if err := b.s.keepFar("p1", farRow{App: "east", Login: "claude"}); err != nil {
		t.Fatal(err)
	}
	b.s.openPending(b.s.far.Remote("east"))
	if b.s.farPending.apps["east"] {
		t.Fatal("marked with none pending")
	}
	if err := b.s.keepFar("p2", farRow{App: "west", Login: "claude", Pending: true}); err != nil {
		t.Fatal(err)
	}
	if !b.s.farPending.apps["west"] {
		t.Fatal("not marked as kept")
	}
}

// An agent run here for another Iridium (B), in a turn B called: its ir is B's, as an agent of
// B's own is, in B's channels it is a member of; another Iridium's TOKEN names only its own.
func TestFarAgentIr(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	own := b.agentOf(ch)
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: rm.App, Agent: "claude", Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	far, nick := ms.Members[i].Session, ms.Members[i].Shown
	// Out of a turn of B's: here, where B's channel is none.
	a.wantSat(422, "agent-in:"+far, "message.create", map[string]any{"channel_id": ch, "content": "lost"}, nil)
	b.send("web", ch, api.Send{Text: "@" + nick + " HOLD"})
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if c, ok := a.s.route.WorkChannel(far); ok && c.Ir != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("A keeps no call of B's for its turn")
		}
	}
	var sent []map[string]any
	a.wantSat(200, "agent-in:"+far, "message.create", map[string]any{"channel_id": ch, "content": "from its ir"}, &sent)
	b.waitSaid("web", ch, "@"+b.s.ch.Shown(far), "from its ir") // its model's name, as A tells it now
	// What it reads is B's channel too.
	var page struct {
		Data []struct {
			Content string `json:"content"`
		} `json:"data"`
	}
	a.wantSat(200, "agent-in:"+far, "message.list", map[string]any{"channel_id": ch}, &page)
	if !slices.ContainsFunc(page.Data, func(m struct {
		Content string `json:"content"`
	}) bool {
		return strings.Contains(m.Content, "from its ir")
	}) {
		t.Fatalf("read at A: %+v", page.Data)
	}
	// What it asks of itself is B's too: its channels there.
	var self api.Self
	a.want(200, "agent-in:"+far, "GET", "/v1/internal/self", nil, &self)
	if !slices.ContainsFunc(self.Channels, func(m api.MeChannel) bool { return m.Channel == ch }) {
		t.Fatalf("its self at A: %+v", self.Channels)
	}
	// B tells it it has ir: A sends it on (Hello.Gives).
	if !(relayHost{b.s}).HasIR(far) {
		t.Error("B takes the agent A runs for it as one with no ir")
	}
	// A's TOKEN at B names no session but one B keeps as A's.
	hdr := http.Header{HeaderSession: {own}}
	var tok string
	for _, x := range a.s.links.Tokens() {
		tok = x
	}
	if !strings.HasPrefix(tok, "ir_") {
		t.Fatal("no TOKEN of A's for B")
	}
	if code := b.doWith(tok, "POST", "/v1/message.create", map[string]any{"channel_id": ch, "content": "forged"}, nil, hdr); code == 200 {
		t.Fatal("A spoke as B's own agent")
	}
}

// A turn of a session run here for another Iridium (B) is B's use: counted to B (the link, B
// being no app here), whose call it was at B under it, both named; never "link", never this
// one's own (docs/link.md "用量").
func TestFarUsageCounted(t *testing.T) {
	t.Parallel()
	b := start(t)
	var srv *Server
	s, cfg, work := setupWith(t, func(o *session.Options) {
		o.Owner = func(id string) (string, string) { return srv.Owner(id) }
	})
	srv = s
	a := serveLive(t, s, cfg, work, nil)
	rm := pairLink(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: rm.App, Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	far, nick := ms.Members[i].Session, ms.Members[i].Shown
	// The caller at B has a face: it is taken across with the call, shown with the usage at A.
	if code := b.doWith("socket", "PUT", "/v1/internal/me/profile", map[string]string{"avatar": testFace(t)}, nil, http.Header{"Content-Type": {"application/json"}}); code != 200 {
		t.Fatalf("B's face: %d", code)
	}
	b.send("web", ch, api.Send{Text: "@" + nick + " ping"})
	b.waitSaid("web", ch, "ok:", `<at name="`+nick+`"/> ping`)
	whose := a.s.drivenFor(far)
	if ls := a.s.links.List(); len(ls) != 1 || whose != "link:"+ls[0].ID {
		t.Fatalf("run for %q", whose)
	}
	var u api.Usage
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		a.want(200, "socket", "GET", "/v1/internal/usage", nil, &u)
		if len(u.Rows) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no usage at A")
		}
	}
	caller := whose + "/" + b.s.meID() // B's owner, who sent it there
	for _, r := range u.Rows {
		if r.Via != whose || r.Terminal != caller {
			t.Fatalf("row: %+v", r)
		}
	}
	if w := u.Terminals[whose]; w.Name != "Bee" || w.Type != linkAppType {
		t.Fatalf("B: %+v", w)
	}
	if w := u.Terminals[caller]; w.Name == "" || w.App != whose {
		t.Fatalf("its caller: %+v", w)
	}
	// Its face, taken from B in the background.
	var face string
	for deadline := time.Now().Add(10 * time.Second); face == ""; time.Sleep(20 * time.Millisecond) {
		a.want(200, "socket", "GET", "/v1/internal/usage", nil, &u)
		face = u.Terminals[caller].Avatar
		if face == "" && time.Now().After(deadline) {
			t.Fatal("no face of the caller at A")
		}
	}
	var img string
	if code := a.do("web", "GET", face, nil, &img); code != 200 {
		t.Fatalf("its face: %d", code)
	}
	if !strings.HasPrefix(img, "\x89PNG") && !strings.HasPrefix(img, "\xff\xd8") {
		t.Fatalf("its face at %s: %.16q", face, img)
	}
	// B says whose a call no one's input began is (farCaller), as it would count it: never no one.
	if c := b.s.farCaller(far, session.Call{From: "x"}); c.Who != b.s.meID() || c.Name == "" || c.Face == "" {
		t.Fatalf("B's call of no one's: %+v", c)
	}
	// A turn its agent begins itself, its message's caller not known (a restart): the caller
	// whose call was given last.
	if who, via := a.s.Owner(far); who != caller || via != whose {
		t.Fatalf("its own turn's: %q by %q", who, via)
	}
	// A call that says no one (B before 0.2.111) is of the caller there whose call was given last.
	ls := a.s.links.List()
	p := linkPeer{s: a.s, l: serverlink.Link{ID: ls[0].ID, App: ls[0].App}}
	if got, want := p.From(far, session.Call{}), session.FromLogin(whose, b.s.meID(), "link"); got != want {
		t.Fatalf("a call of no one's from %q, want %q", got, want)
	}
}

// testFace is a small picture in base64, as a face is given.
func testFace(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

// An ask of a turn another Iridium's person woke goes to that person there, never to this one's
// host (kumo, 2026-12-08): A takes the input as B's person's (linkOrigin) and tells B whose the
// ask is (Ask.For); B lists it for that person alone; at A it needs no one. Named by its agent's
// name, never by the channel's words it was first given.
func TestFarAskOrigin(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	own := b.agentOf(ch)
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Node: rm.App, Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Session != own })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	far, nick := ms.Members[i].Session, ms.Members[i].Shown
	b.send("web", ch, api.Send{Text: "@" + nick + " please ASK"})
	var ap api.Approvals
	for end := time.Now().Add(15 * time.Second); len(ap.Pending) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no approval at B")
		}
		b.want(200, "web", "GET", "/v1/internal/approvals", nil, &ap)
	}
	got := ap.Pending[0]
	if got.Session != far || got.Ask == nil || got.Ask.Kind != "permission" || got.Ask.Card == nil || got.Name != "helper" {
		t.Fatalf("B's approval: %+v %+v", got, got.Ask)
	}
	// At A: B's person's, as B's app here names them; none of A's own.
	ls := a.s.links.List()
	if len(ls) != 1 {
		t.Fatalf("links: %+v", ls)
	}
	whose := linkPeer{s: a.s, l: serverlink.Link{ID: ls[0].ID, App: ls[0].App}}.whose()
	o, ok := a.s.askOriginOf(far, got.Ask.RequestID)
	if !ok || o.App != whose || o.Login == "" || o.Host() {
		t.Fatalf("whose at A: %+v %v", o, ok)
	}
	if got.Ask.For != o.Login {
		t.Fatalf("told B %q, A has %q", got.Ask.For, o.Login)
	}
	for _, as := range []string{"socket", "web"} {
		var mine api.Approvals
		a.want(200, as, "GET", "/v1/internal/approvals", nil, &mine)
		if len(mine.Pending) != 0 {
			t.Fatalf("A's %s told: %+v", as, mine.Pending)
		}
		var ns api.Needs
		a.want(200, as, "GET", "/v1/internal/needs", nil, &ns)
		if slices.ContainsFunc(ns.Pending, func(n api.Need) bool { return n.Session == far }) {
			t.Fatalf("A's %s needs it: %+v", as, ns.Pending)
		}
	}
	// Not another person's there, who may answer it too.
	other := b.addPanel("other")
	var theirs api.Approvals
	if code := b.asLogin(b.s.webToken, other, "GET", "/v1/internal/approvals", nil, &theirs); code != 200 || len(theirs.Pending) != 0 {
		t.Fatalf("another told at B: %d %+v", code, theirs.Pending)
	}
	// Answered at B: gone at A.
	if code := b.answer("web", api.CardAnswer{Card: got.Ask.Card.ID, Option: session.OptionDeny}); code != 200 {
		t.Fatalf("answered: %d", code)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if st, err := a.s.ss.State(far); err == nil && len(st.Asks) == 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("still asked at A")
		}
	}
	// A turn its agent begins itself after a restart (no input seen): still B's person's.
	a.s.turns.mu.Lock()
	delete(a.s.turns.last, far)
	a.s.turns.mu.Unlock()
	if o, ok := a.s.selfBegun(far); !ok || o.App != whose || o.Host() {
		t.Fatalf("its own turn at A: %+v %v", o, ok)
	}
	// Its title at A is its agent's name, not "please ASK".
	if st, err := a.s.ss.State(far); err != nil || st.Title != "helper" {
		t.Fatalf("its title at A: %q %v", st.Title, err)
	}
}
