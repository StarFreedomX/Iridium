package server

import (
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// Words sent with members (message.create's _data.members; kumo, 2026-12-07: the empty channel's
// cards): the agents come in first, each told as guild-member-added and said in a line of
// Iridium's, then the words, which wake them. The same input id sent again brings none in twice.
func TestWordsBringMembersIn(t *testing.T) {
	t.Parallel()
	l := start(t)
	var tok api.Token
	l.want(200, "socket", "POST", "/v1/internal/apps", api.NewApp{Name: "koishi"}, &tok)
	bot := l.botOf(tok.App.ID)
	w := l.satoriDial(nil)
	w.send(satori.OpIdentify, satori.Identify{Token: tok.Token})
	var ready satori.Ready
	if op, err := w.read(&ready); op != satori.OpReady || err != nil {
		t.Fatalf("READY: %d %v", op, err)
	}
	room := l.create(200, "socket", api.NewSession{Cwd: l.work, Members: &api.ChannelSetup{People: []string{"ir_web/*", "local/*", tok.App.ID + "/" + bot}}})
	const id = "0a1b2c3d-0000-4000-8000-000000000001"
	body := map[string]any{"channel_id": room, "content": "hello", "_data": map[string]any{"id": id, "members": api.ChannelSetup{Agents: []api.NewMember{{Agent: api.AgentClaude}}}}}
	l.wantSat(200, "web", "message.create", body, nil)
	var seen []string
	var agent string
	w.event(func(ev satori.Event) bool {
		if ev.Channel == nil || ev.Channel.ID != room {
			return false
		}
		switch {
		case ev.Type == "guild-member-added" && ev.User != nil && strings.HasPrefix(ev.User.ID, "agent:"):
			agent = ev.User.ID
			if ev.Member == nil || ev.Member.User == nil || ev.Member.User.ID != agent {
				t.Fatalf("guild-member-added: member %+v", ev.Member)
			}
			seen = append(seen, "added")
		case ev.Type == "message-created" && ev.XData != nil && ev.XData.Kind == "note":
			seen = append(seen, "note")
		case ev.Type == "message-created" && ev.XData != nil && ev.XData.Kind == "user":
			seen = append(seen, "words")
			return true
		}
		return false
	})
	if strings.Join(seen, " ") != "added words" { // next: the bot is the join line's doer, not told its own doing
		t.Fatalf("events: %v", seen)
	}
	l.waitReply("web", room, "ok: hello")
	// Sent again (the page lost the answer): no second agent.
	l.wantSat(200, "web", "message.create", body, nil)
	if n := len(l.s.ch.Agents(room)); n != 1 {
		t.Fatalf("%d agents in it, want 1", n)
	}
	// Two at once, what wakes them not said: the words call each.
	two := map[string]any{"channel_id": room, "content": "both", "_data": map[string]any{"members": api.ChannelSetup{Agents: []api.NewMember{{Agent: api.AgentClaude}, {Agent: api.AgentClaude}}}}}
	l.wantSat(200, "web", "message.create", two, nil)
	if n := len(l.s.ch.Agents(room)); n != 3 {
		t.Fatalf("%d agents in it, want 3", n)
	}
	l.waitReply("web", room, "both")
	// People are PUT …/people's, not the words'.
	bad := map[string]any{"channel_id": room, "content": "x", "_data": map[string]any{"members": api.ChannelSetup{People: []string{"*"}}}}
	l.wantSat(400, "web", "message.create", bad, nil)
}
