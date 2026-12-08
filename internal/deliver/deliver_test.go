package deliver

import (
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// of is one message subscription of from.
func of(from ...string) []api.Trigger {
	return []api.Trigger{{Message: &api.MessageTrigger{From: from}}}
}

func TestMentions(t *testing.T) {
	nicks := []string{"claude", "claude2", "审稿"}
	for text, want := range map[string]string{
		"@claude look":                          "claude",
		"hi @Claude2, and @claude":              "claude2 claude",
		"@审稿 看一下":                               "审稿",
		"请@审稿看一下":                               "", // inside words: "审稿看一下" is not the nick
		"请 @审稿，看一下 @claude。":                    "审稿 claude",
		"mail me@claude.dev or a@claude":        "",
		"`@claude` and\n```\n@claude2\n```\nno": "",
		"> @claude said\nfine":                  "",
		"@claudette @nobody":                    "",
		"@claude @claude":                       "claude",
		"see https://x.dev/@claude":             "",
	} {
		if got := strings.Join(Mentions(text, nicks), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	// A name has what a nick may not (a space, a dot; an agent's user id, a colon): the longest
	// that fits is named.
	names := []string{"Opus 5.5", "Opus", "agent:s-1"}
	for text, want := range map[string]string{
		"@Opus 5.5 look":       "Opus 5.5",
		"@opus look":           "Opus",
		"@Opus 5.55":           "Opus",
		"ask @agent:s-1, then": "agent:s-1",
		"@agent:s-12":          "",
	} {
		if got := strings.Join(Mentions(text, names), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	for n, ok := range map[string]bool{"claude2": true, "审稿": true, "a b": false, "": false, "a@b": false, "x-y_z": true} {
		if ValidNick(n) != ok {
			t.Errorf("ValidNick(%q) != %v", n, ok)
		}
	}
}

// An agent is called by "@" and its name in the channel, or its user id.
func TestCalled(t *testing.T) {
	agents := []Agent{{Session: "a", Call: "Rin"}, {Session: "b", Call: "Opus 5.5"}, {Session: "d", Call: "克劳德大小姐"}}
	if got := strings.Join(Called("@rin @agent:b, @克劳德大小姐 and @agent:a", agents), " "); got != "a b d" {
		t.Errorf("called: %q", got)
	}
}

func TestRoute(t *testing.T) {
	agents := []Agent{{"s1", "claude", of("*")}, {"s2", "codex", nil}, {"s3", "pi", of("web/kumo", "agent:s1")}}
	wake := func(d Decision) string { return strings.Join(d.Wake, " ") }
	person := From{Member: "web/kumo"}
	// A person: whoever is named; nobody named, those whose set has them.
	if d := Route("hello", nil, person, agents); wake(d) != "s1 s3" {
		t.Errorf("a person, nobody named: %+v", d)
	}
	if d := Route("hello", nil, From{Member: "qq/123"}, agents); wake(d) != "s1" {
		t.Errorf("another person: %+v", d)
	}
	// Named: only whom it names, not those whose set has the sender too; one not of the channel
	// is no one.
	if d := Route("hello", []string{"s2", "zz"}, person, agents); wake(d) != "s2" || len(d.Named) != 1 {
		t.Errorf("a person naming one: %+v", d)
	}
	// An agent: whom it names, or those subscribed to it ("*" is people alone); never itself.
	if d := Route("done", nil, From{Member: "agent:s1", Session: "s1"}, agents); wake(d) != "s3" {
		t.Errorf("an agent speaking: %+v", d)
	}
	if d := Route("done", nil, From{Member: "agent:s2", Session: "s2"}, agents); wake(d) != "" {
		t.Errorf("an agent nobody follows: %+v", d)
	}
	if d := Route("done", nil, From{Member: "agent:s1", Session: "s1", Quiet: true}, agents); wake(d) != "" {
		t.Errorf("an agent on its way: %+v", d)
	}
	if d := Route("done", []string{"s2", "s1"}, From{Member: "agent:s1", Session: "s1"}, agents); wake(d) != "s2" {
		t.Errorf("an agent naming: %+v", d)
	}
	if ValidNick("全体成员") || ValidNick("全体AGENT") {
		t.Error("a reserved name taken as a nick")
	}
	for set, want := range map[string]bool{"*": true, "web/*": true, "web/kumo": true, "qq/*": false, "agent:s1": false, "agent:*": false} {
		if Receives([]string{set}, "web/kumo") != want {
			t.Errorf("Receives(%q, web/kumo) != %v", set, want)
		}
	}
	// A Link whole (唤醒's row of another Iridium): its people speak as "<node>/<login>".
	if !Receives([]string{"otae/*"}, "otae/kumo") || Receives([]string{"otae/*"}, "otae2/kumo") || Receives([]string{"otae/*"}, "agent:s1") {
		t.Error("a Link's <node>/*")
	}
	if Receives([]string{"*", "web/*"}, "agent:s1") || !Receives([]string{"agent:s1"}, "agent:s1") {
		t.Error("an agent's words: only an entry of its own")
	}
	// "agent:*": every agent's turn's last words, a script's none; never the agent's own.
	if !Receives([]string{"agent:*"}, "agent:s1") || Receives([]string{"agent:*"}, "script:x") {
		t.Error("agent:*")
	}
	anyAgent := []api.Trigger{{Message: &api.MessageTrigger{From: []string{"agent:*"}}}}
	watchers := []Agent{{"a", "a", anyAgent}, {"b", "b", of("*")}}
	if d := Route("done", nil, From{Member: "agent:c", Session: "c"}, watchers); strings.Join(d.Wake, " ") != "a" {
		t.Errorf("another agent's words: %+v", d)
	}
	if d := Route("done", nil, From{Member: "agent:a", Session: "a"}, watchers); len(d.Wake) != 0 {
		t.Errorf("its own words: %+v", d)
	}
	if d := Route("hi", nil, From{Member: "web/kumo"}, watchers); strings.Join(d.Wake, " ") != "b" {
		t.Errorf("a person's words: %+v", d)
	}
}

// A reaction goes to whom a message that names nobody would: those whose receive set has its
// author; an agent's only to those subscribed to it, never to itself.
func TestReacts(t *testing.T) {
	agents := []Agent{{Session: "a", Call: "a", On: of("*")}, {Session: "b", Call: "b", On: nil}, {Session: "c", Call: "c", On: of("agent:a", "ir_web/kumo")}}
	for _, tc := range []struct {
		from From
		want string
	}{
		{From{Member: "ir_web/kumo"}, "a c"},
		{From{Member: "ir_web/bob"}, "a"},
		{From{Member: "agent:a", Session: "a"}, "c"},
		{From{Member: "agent:c", Session: "c"}, ""},
	} {
		if got := strings.Join(Reacts(tc.from, agents), " "); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.from, got, tc.want)
		}
	}
}

// Words, commands, an event's text: a subscription fires on what it names; each agent is woken
// once, given the words of the subscriptions that woke it.
func TestFires(t *testing.T) {
	words := api.Trigger{Message: &api.MessageTrigger{Words: []string{"XiaoKe"}}, Text: "hi"}
	cmd := api.Trigger{Command: "standup", Text: "standup"}
	agents := []Agent{{"x", "xiaoke", []api.Trigger{words, words, cmd}}, {"y", "y", of("*")}}
	d := Route("ask xiaoke please", nil, From{Member: "web/kumo"}, agents)
	if strings.Join(d.Wake, " ") != "x y" || len(d.Texts["x"]) != 1 || d.Texts["x"][0].Text != "hi" {
		t.Fatalf("%+v", d)
	}
	// Named, only whom it names, once: the words naming it set off nothing more.
	if d := Route("@xiaoke look", []string{"x"}, From{Member: "web/kumo"}, agents); strings.Join(d.Wake, " ") != "x" || d.Texts != nil {
		t.Fatalf("%+v", d)
	}
	if args, ok := Fires(cmd, "web/kumo", "/standup now"); !ok || args != "now" {
		t.Fatal(args, ok)
	}
	if _, ok := Fires(cmd, "agent:z", "/standup"); ok {
		t.Fatal("an agent's words are no command")
	}
	if MaxHops != 30 || MaxIdle != 4 {
		t.Fatal(MaxHops, MaxIdle)
	}
}
