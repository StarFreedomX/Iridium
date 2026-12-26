package server

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/testagent"
)

// agentIn adds an agent to channel ch: its session.
func (l *live) agentIn(ch, nick string) string {
	l.t.Helper()
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: nick}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Nick == nick })
	if i < 0 {
		l.t.Fatalf("no %s in %s: %+v", nick, ch, ms.Members)
	}
	return ms.Members[i].Session
}

// readsRecord: the Bot of token reads the record of agent id at l: its tool calls with their
// input and result, and the picture one gave.
func readsRecord(t *testing.T, l *live, token, id string) {
	t.Helper()
	var page satori.BidiList[satori.Message]
	l.wantSat(200, token, "internal/block.list", map[string]any{"channel_id": id}, &page)
	pic := slices.IndexFunc(page.Data, func(m satori.Message) bool { return strings.Contains(m.Content, `id="toolu_pic"`) })
	if pic < 0 || !strings.Contains(page.Data[pic].Content, "<iridium:input>") || !strings.Contains(page.Data[pic].Content, "<iridium:result") {
		t.Fatalf("the record of %s: %+v", id, page.Data)
	}
	var one satori.Message
	l.wantSat(200, token, "internal/block.get", map[string]any{"channel_id": id, "message_id": page.Data[pic].ID}, &one)
	if one.ID != page.Data[pic].ID || !strings.Contains(one.Content, "<iridium:image") {
		t.Fatalf("a call of %s: %+v", id, one)
	}
	l.wantSat(200, token, "internal/block.outline", map[string]any{"channel_id": id}, nil)
	var brief satori.BidiList[satori.Message]
	l.wantSat(200, token, "internal/block.list", map[string]any{"channel_id": id, "_data": map[string]bool{"brief": true}}, &brief)
	for _, b := range brief.XData.Blocks {
		if b.ID != "toolu_pic" || b.Result == nil {
			continue
		}
		path := "/v1/internal/sessions/" + url.PathEscape(id) + "/image?at=" + url.QueryEscape(b.Result.At) + "&n=0"
		var got string
		if code := l.do(token, "GET", path, nil, &got); code != 200 || base64.StdEncoding.EncodeToString([]byte(got)) != testagent.TinyPNG {
			t.Fatalf("the picture of %s: %d, %d bytes", id, code, len(got))
		}
		return
	}
	t.Fatalf("no picture in the summary of %s", id)
}

// workRead: from agent id's words in channel ch, the Bot of token reads the work they
// tell of: the lines they span (_data session, from, to); of node, another's channel ("<node>/").
func workRead(t *testing.T, l *live, token, node, ch, id string) {
	t.Helper()
	type words struct {
		Data struct {
			Session  string `json:"session"`
			From, To int64
		} `json:"_data"`
	}
	var said satori.BidiList[words]
	l.wantSat(200, token, "message.list", map[string]any{"channel_id": node + ch}, &said)
	i := slices.IndexFunc(said.Data, func(m words) bool { return m.Data.Session == id && m.Data.To > m.Data.From })
	if i < 0 {
		t.Fatalf("no words of %s with their lines: %+v", id, said.Data)
	}
	of := said.Data[i].Data
	var raw string
	l.wantSat(200, token, "internal/block.list", map[string]any{"channel_id": node + of.Session, "next": strconv.FormatInt(of.From, 10), "direction": "after"}, &raw)
	if !strings.Contains(raw, "toolu_pic") {
		t.Fatalf("the work of a message: %.400s", raw)
	}
}

// noRecord: the Bot of token reads nothing of agent id's record at l.
func noRecord(t *testing.T, l *live, what, token, id string) {
	t.Helper()
	for method, body := range map[string]map[string]any{
		"internal/block.list":    {"channel_id": id},
		"internal/block.get":     {"channel_id": id, "message_id": "0"},
		"internal/block.outline": {"channel_id": id},
	} {
		var raw string
		want, why := 403, "not_yours"
		if strings.Contains(id, "/") {
			want, why = 422, "no_such_session"
		}
		if code := l.sat(token, method, body, &raw); code != want || !strings.Contains(raw, why) {
			t.Fatalf("%s, %s: %d %s", what, method, code, raw)
		}
	}
	if code := l.do(token, "GET", "/v1/internal/sessions/"+url.PathEscape(id)+"/image?at=0&n=0", nil, nil); code != 403 && code != 422 {
		t.Fatalf("%s, a picture: %d", what, code)
	}
}

// A Bot reads the whole record of an agent of a channel it is in, as the person who made it does
// (kumo, 2026-12-25): read only, credentials masked; none of an agent elsewhere, none once its
// maker reads none.
func TestBotReadsRecord(t *testing.T) {
	t.Parallel()
	l := start(t)
	const val = "ghp_0123456789abcdef"
	l.want(200, "web", "PUT", "/v1/internal/secrets/GITHUB_TOKEN", api.SetSecret{Value: val}, nil)
	bot := l.newBot("scout")
	maker := l.addGuest("maker")
	if err := l.s.setHostAccess(maker, store.Access{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}); err != nil {
		t.Fatal(err)
	}
	room, hall := l.create(200, "web", api.NewSession{Cwd: atHost(l.work)}), l.create(200, "web", api.NewSession{Cwd: atHost(l.work)})
	agent, other := l.agentIn(room, "Mio"), l.agentIn(hall, "Rio")
	people := func(in ...string) {
		t.Helper()
		l.want(200, "web", "PUT", "/v1/internal/channels/"+room+"/people", api.People{People: append([]string{l.s.self + "/*"}, in...)}, nil)
	}
	people(l.s.personID(bot.App.ID))
	l.send("web", room, api.Send{Text: "@Mio " + val + " PICTURE"})
	l.waitSaid("web", room, "ok:", "PICTURE")

	noRecord(t, l, "no maker", bot.Token, agent)
	l.setBotOwner(bot.App.ID, maker)
	readsRecord(t, l, bot.Token, agent)
	workRead(t, l, bot.Token, "", room, agent)
	var raw string
	l.wantSat(200, bot.Token, "internal/block.list", map[string]any{"channel_id": agent}, &raw)
	if strings.Contains(raw, val) || !strings.Contains(raw, "[secret:GITHUB_TOKEN]") {
		t.Fatalf("a credential in the record: %.400s", raw)
	}
	noRecord(t, l, "an agent of another channel", bot.Token, other)
	noRecord(t, l, "a channel", bot.Token, room)
	// Read alone: neither its state nor its turn is the Bot's.
	for method, path := range map[string]string{"GET": "", "POST": "/interrupt"} {
		if code := l.do(bot.Token, method, "/v1/internal/sessions/"+agent+path, nil, nil); code == 200 {
			t.Fatalf("%s %s of the agent by the Bot: %d", method, path, code)
		}
	}
	// Its maker in the channel's group alone: the Bot reads the channel's words, no record.
	g, err := l.s.st.AddWorkspace("g", l.work+"/g")
	if err != nil {
		t.Fatal(err)
	}
	l.s.st.Assign(room, g, true)
	if err := l.s.setHostAccess(maker, store.Access{Guilds: []int64{g}, Harness: []string{api.AllHarness}}); err != nil {
		t.Fatal(err)
	}
	l.wantSat(200, bot.Token, "message.list", map[string]any{"channel_id": room}, nil)
	noRecord(t, l, "its maker reads none", bot.Token, agent)
	l.setBotOwner(bot.App.ID, l.s.meID())
	readsRecord(t, l, bot.Token, agent)
	people()
	noRecord(t, l, "taken out of the channel", bot.Token, agent)
}

// The files in a record a Bot reads come by its internal: URLs, as those of a channel's words.
func TestBotReadsRecordFile(t *testing.T) {
	t.Parallel()
	l := start(t)
	bot := l.newBot("scout")
	l.setBotOwner(bot.App.ID)
	room := l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Members: &api.ChannelSetup{People: []string{l.s.self + "/*", l.s.personID(bot.App.ID)}}})
	agent := l.agentIn(room, "Mio")
	ref := uploadInto(t, l, agent, "note.txt", []byte("in the record")).Ref
	src := "/v1/proxy/internal:" + bot.App.ID + "/" + url.PathEscape(bot.App.ID) + "/files/" + agent + "/" + ref
	hdr := http.Header{satori.HeaderPlatform: {bot.App.ID}, satori.HeaderUser: {bot.App.ID}}
	var got string
	if code := l.doWith(bot.Token, "GET", src, nil, &got, hdr); code != 200 || got != "in the record" {
		t.Fatalf("a file of the record: %d %q", code, got)
	}
	l.want(200, "web", "PUT", "/v1/internal/channels/"+room+"/people", api.People{People: []string{l.s.self + "/*"}}, nil)
	if code := l.doWith(bot.Token, "GET", src, nil, &got, hdr); code != 404 {
		t.Fatalf("out of the channel: %d", code)
	}
}

// Over a Link the same: a Bot of B in a channel A shares reads A's agent there as its maker does,
// named itself, not by "B's people".
func TestBotReadsRecordLink(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	node, room, whose := remoteRoom(t, a, b)
	agent := a.agentIn(room, "Mio")
	a.send("web", room, api.Send{Text: "@Mio PICTURE"})
	a.waitSaid("web", room, "ok:", "PICTURE")
	hall := a.create(200, "web", api.NewSession{Cwd: atHost(a.work)})
	g, _ := a.s.guildOf(room)
	a.s.st.Assign(hall, g, true)
	other := a.agentIn(hall, "Rio")

	bot := b.newBot("scout")
	b.setBotOwner(bot.App.ID)
	people := func(ch string, in ...string) {
		t.Helper()
		a.want(200, "web", "PUT", "/v1/internal/channels/"+ch+"/people", api.People{People: append([]string{a.s.self + "/*", whose + "/*"}, in...)}, nil)
	}
	people(room)
	people(hall)
	noRecord(t, b, "B's people alone named", bot.Token, node+"/"+agent)
	member := b.s.personID(bot.App.ID)
	people(room, member)
	readsRecord(t, b, bot.Token, node+"/"+agent)
	workRead(t, b, bot.Token, node+"/", room, agent)
	noRecord(t, b, "an agent of a channel it is not in", bot.Token, node+"/"+other)

	// The maker its calls name is one of B's people, never A's own.
	of := caller{Identity: gate.Identity{Self: a.s.self, Node: true, App: whose, Login: bot.App.ID}}
	if !a.s.botReads(of, agent) {
		t.Fatal("A does not know the Bot as its maker's")
	}
	a.s.keepLinkFor(member, linkFor{ID: a.s.personID(a.s.meID())})
	if a.s.botReads(of, agent) {
		t.Fatal("a Bot of B's read as a person of A's")
	}

	row := store.Access{Guilds: []int64{g}, Harness: []string{api.AllHarness}}
	if err := a.s.st.ChangeAccess("link:"+a.s.links.List()[0].ID, b.s.personID(b.s.meID()), "", &row); err != nil {
		t.Fatal(err)
	}
	noRecord(t, b, "its maker reads none there", bot.Token, node+"/"+agent)
}
