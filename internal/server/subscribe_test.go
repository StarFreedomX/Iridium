package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
)

// Subscriptions beside words (docs/channels.md "订阅事件"): an event wakes an agent with the
// words it was given; a time does, said in the channel; two agents that wake each other are
// refused as the second is set.
func TestSubscriptions(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "first"})
	l.waitReply("web", ch, "ok: first")
	first := l.agentOf(ch)
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "greeter", On: []api.Trigger{{Event: []string{"join"}, Text: "say hello"}}}, &ms)
	greeter := ms.Members[len(ms.Members)-1].Session
	l.idle(greeter)

	// Another joins: the greeter is woken by it, given its subscription's words.
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "late"}, &ms)
	l.waitSaid("web", ch, "@greeter ", "late", "[woken: a member joins] say hello")

	// A time: a line of the channel, then the agent woken by it.
	tick := []api.Trigger{{Cron: "* * * * *", Text: "tick"}}
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/agent:"+greeter, api.MemberPatch{On: &tick}, nil)
	l.idle(greeter)
	l.s.cronAgents(time.Now().Truncate(time.Minute))
	l.waitSaid("web", ch, "iridium", "定时", "@greeter")
	l.waitSaid("web", ch, "@greeter ", "[woken: at ", "] tick")

	// A ring: the first wakes on the greeter's last words, the greeter on the first's.
	l.idle(greeter)
	l.idle(first)
	on := onFrom("agent:" + first)
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/agent:"+greeter, api.MemberPatch{On: &on}, &ms)
	if len(ms.Warn) != 0 {
		t.Errorf("no ring yet: %v", ms.Warn)
	}
	// Refused, and nothing changed: the first wakes as it did.
	back := onFrom("*", "agent:"+greeter)
	var e api.Error
	l.want(422, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/agent:"+first, api.MemberPatch{On: &back}, &e)
	if e.Code != "bad_on" || !strings.Contains(e.Message, "@greeter") {
		t.Errorf("the ring: %+v", e)
	}
	l.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &ms)
	found := false
	for _, m := range ms.Members {
		if m.Session != first {
			continue
		}
		// Its triggers as text: printed as they are, a trigger's message is only an address.
		if on := channel.EncodeTriggers(m.On); strings.Contains(on, greeter) {
			t.Errorf("the ring kept: %s", on)
		}
		found = true
	}
	if !found {
		t.Errorf("the first agent is no member: %+v", ms.Members)
	}
	// Nor one that joins with it: anyone's last words wake the greeter, and the greeter's it.
	anyone := []api.Trigger{{Message: &api.MessageTrigger{}}}
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/agent:"+greeter, api.MemberPatch{On: &anyone}, &ms)
	l.want(422, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "echo", On: onFrom("agent:" + greeter)}, &e)
	// A person's words beside: no ring.
	people := onFrom("*")
	l.want(200, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/agent:"+first, api.MemberPatch{On: &people}, &ms)
	l.waitSaid("web", ch, "iridium", "唤醒：")
}

// What an on may have (kumo, 2026-12-07): an agent's message, cron and join; a command's command
// too. The rest is refused with what is left. "agent:*" is any agent's last words: a command
// watching them runs on each; two agents on it are a ring, refused; a command on it that names
// an agent is a loop, warned.
func TestOnTrimmed(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "first"})
	l.waitReply("web", ch, "ok: first")
	first := l.agentOf(ch)
	member := "/v1/internal/channels/" + ch + "/members/agent:" + first
	scripts := "/v1/internal/channels/" + ch + "/scripts"
	var e api.Error
	for _, bad := range [][]api.Trigger{{{Event: []string{"leave"}}}, {{Event: []string{"wake"}}}, {{Command: "go"}}} {
		l.want(422, "web", "PATCH", member, api.MemberPatch{On: &bad}, &e)
		if e.Code != "bad_on" || !strings.Contains(e.Message, `{cron}, {event: ["join"]}`) || strings.Contains(e.Message, "{command}") {
			t.Errorf("%+v: %+v", bad, e)
		}
	}
	l.want(422, "web", "POST", scripts, api.NewScript{Name: "x", Run: "true", On: []api.Trigger{{Event: []string{"error"}}}}, &e)
	if e.Code != "bad_on" || !strings.Contains(e.Message, `{command}, {cron}, {event: ["join"]}`) {
		t.Errorf("a script's: %+v", e)
	}
	l.want(422, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "asker", On: []api.Trigger{{Event: []string{"ask"}}}}, &e)

	// A command watching every agent's words: it runs on the agent's, not on a person's.
	var x api.Script
	l.want(200, "web", "POST", scripts, api.NewScript{Name: "watch", Run: `echo "seen: $IR_TEXT"`, On: []api.Trigger{{Message: &api.MessageTrigger{From: []string{"agent:*"}}}}}, &x)
	if len(x.Warn) != 0 {
		t.Errorf("no loop: %v", x.Warn)
	}
	_, sr := l.send("web", ch, api.Send{Text: "go"})
	l.waitSaid("web", ch, "iridium", fmt.Sprintf("seen: ok: #%d: go", sr.Seq))
	var runs []api.ScriptRun
	l.want(200, "web", "GET", scripts+"/watch/runs", nil, &runs)
	if len(runs) != 1 {
		t.Errorf("runs: %+v", runs)
	}

	// Two agents on any agent's words: a ring, refused.
	anyAgent := []api.Trigger{{Message: &api.MessageTrigger{From: []string{"agent:*"}}}}
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "b", On: anyAgent}, &ms)
	l.idle(ms.Members[len(ms.Members)-1].Session)
	l.want(422, "web", "PATCH", member, api.MemberPatch{On: &anyAgent}, &e)
	if e.Code != "bad_on" || !strings.Contains(e.Message, "@b") {
		t.Errorf("the ring: %+v", e)
	}

	// A command on any agent's words that names one: a loop, warned, kept.
	l.want(200, "web", "POST", scripts, api.NewScript{Name: "poke", Run: `echo "@b again"`, On: anyAgent}, &x)
	if len(x.Warn) == 0 || !strings.Contains(x.Warn[0], "「poke」") || !strings.Contains(x.Warn[0], "@b") {
		t.Errorf("the loop: %v", x.Warn)
	}
}
