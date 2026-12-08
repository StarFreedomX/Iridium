package satori

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/channel"
)

// An event (kind event, docs/channels.md "事件"): Iridium's own (here app1, another Iridium) are
// told it as a message whose user is who did it, none for no one, _data.kind "event" and
// _data.event; an app not Iridium's own (app2, a Bot) is never told it nor lists it, and is told
// a member's change as Satori's internal event in its place.
func TestEventShape(t *testing.T) {
	r, _ := newActsRig(t)
	r.channel("s1")
	r.f.mu.Lock()
	r.f.peers = map[string]bool{"app1": true}
	r.f.logins["app2"] = []LoginInfo{{ID: "b1", Name: "Bot"}}
	// A login named as the agent the join is of: not whom its words call.
	r.f.named = map[string][]Mention{"s1": {{Name: "mio", ID: "app1/mio"}}}
	r.f.mu.Unlock()
	own := r.dial(nil)
	own.send(OpIdentify, Identify{Token: "ir_good"})
	own.want(OpReady, nil)
	bot := r.dial(nil)
	bot.send(OpIdentify, Identify{Token: "ir_other"})
	bot.want(OpReady, nil)

	ss := r.f.sessions["s1"].Session
	r.s.Input(ss.ID, "in-1", "hi", User{ID: "u1", Name: "Alice"}, "app1")
	join := r.s.Happened(ss.ID, User{ID: "u1", Name: "Alice"}, "Alice 邀请 @Mio 加入了频道", "u1", &channel.Event{Type: "join", Member: "agent:m1", Nick: "Mio"})
	stop := r.s.Happened(ss.ID, User{}, "已连续协作 4 轮，已暂停 #1", "", &channel.Event{Type: "stopped", Seq: 1, Count: 4})
	if join != 2 || stop != 3 {
		t.Fatalf("numbers %d %d", join, stop)
	}

	// Iridium's own: the events as messages.
	var got []Event
	for len(got) < 2 {
		var ev Event
		own.want(OpEvent, &ev)
		if ev.Type == "message-created" && ev.XData != nil && ev.XData.Kind == "event" && ev.Login.User.ID == "u1" {
			got = append(got, ev)
		}
		if ev.Type == "internal" {
			t.Errorf("Iridium's own told a member event: %+v", ev)
		}
	}
	if m := got[0].Message; m.User == nil || m.User.ID != "u1" || m.User.Name != "Alice" || m.Content != `Alice 邀请 <at id="agent:m1" name="Mio"/> 加入了频道` {
		t.Errorf("the join: %+v", m)
	}
	raw, _ := json.Marshal(got[0].Message.Data)
	if !strings.Contains(string(raw), `"kind":"event"`) || !strings.Contains(string(raw), `"event":{"member":"agent:m1","nick":"Mio","type":"join"}`) {
		t.Errorf("the join's _data: %s", raw)
	}
	if m := got[1].Message; m.User != nil {
		t.Errorf("an event by no one has no user: %+v", m.User)
	}

	// A Bot: the person's words, then the member event; never the events themselves.
	var words, member Event
	for member.Type == "" {
		var ev Event
		bot.want(OpEvent, &ev)
		switch {
		case ev.Type == "message-created" && ev.XData != nil && ev.XData.Kind == "event":
			t.Errorf("a Bot told an event: %+v", ev.Message)
		case ev.Type == "message-created":
			words = ev
		case ev.Type == "internal":
			member = ev
		}
	}
	if words.Message == nil || words.Message.Content != "hi" {
		t.Errorf("the words: %+v", words.Message)
	}
	raw, _ = json.Marshal(member)
	d := member.XData
	if member.XType != "iridium" || d == nil || d.Type != "channel-member-added" || d.Channel == nil || d.Channel.ID != "s1" ||
		d.Operator == nil || d.Operator.ID != "u1" || d.User == nil || d.User.ID != "agent:m1" || d.Kind != "" {
		t.Errorf("the member event: %s", raw)
	}
	var page BidiList[Message]
	if code, e := r.call("app2", "app2", "b1", "message.list", map[string]any{"channel_id": "s1"}, &page); code != 200 {
		t.Fatalf("message.list: %d %+v", code, e)
	}
	if len(page.Data) != 1 || page.Data[0].Content != "hi" {
		t.Errorf("a Bot lists the events: %+v", page.Data)
	}
	if code, _ := r.call("app2", "app2", "b1", "message.get", map[string]any{"channel_id": "s1", "message_id": "2"}, nil); code != 422 {
		t.Errorf("a Bot gets an event: %d", code)
	}
	page = BidiList[Message]{}
	r.call("app1", "app1", "u1", "message.list", map[string]any{"channel_id": "s1"}, &page)
	if len(page.Data) != 3 || page.Data[1].User == nil || page.Data[1].User.ID != "u1" || page.Data[2].User != nil {
		t.Errorf("Iridium's own list: %+v", page.Data)
	}
}

// An event's words call its member by its id, not by a name another goes by too (a login of
// another Iridium named "claude"): "@Claude 加入了频道", "@Claude 改名为 @Kaede" of another
// Iridium's agent, as message.list gives them.
func TestEventAtsMember(t *testing.T) {
	r := newRig(t)
	r.channel("c1")
	r.f.mu.Lock()
	r.f.peers = map[string]bool{"app1": true, "node1": true} // app1 reads: another Iridium, told events
	r.f.named = map[string][]Mention{"c1": {{Name: "claude", ID: "node1/claude"}, {Name: "kaede", ID: "node1/kaede"}}}
	r.f.mu.Unlock()
	agent := "node1/agent:far"
	r.s.Happened("c1", User{}, "@Claude 加入了频道", "", &channel.Event{Type: "join", Member: agent, Nick: "Claude"})
	r.s.Happened("c1", User{}, "@Claude 改名为 @Kaede", "", &channel.Event{Type: "rename", Member: agent, Nick: "Kaede", From: "Claude"})
	r.s.Happened("c1", User{}, "@Claude 你好", "", nil)
	var page BidiList[Message]
	r.as("u1", "message.list", map[string]string{"channel_id": "c1"}, &page)
	want := []string{
		`<at id="node1/agent:far" name="Claude"/> 加入了频道`,
		`<at id="node1/agent:far" name="Claude"/> 改名为 <at id="node1/agent:far" name="Kaede"/>`,
		`<at id="node1/claude" name="claude"/> 你好`, // no event: the names as they are
	}
	if len(page.Data) != len(want) {
		t.Fatalf("messages: %+v", page.Data)
	}
	for i, w := range want {
		if page.Data[i].Content != w {
			t.Errorf("%d: %q, want %q", i, page.Data[i].Content, w)
		}
	}
}
