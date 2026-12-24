package assemble

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// At most MaxMsgs messages and MaxChars of words, the latest kept; the one that calls the agent
// is not counted and not cut below CallMax.
func TestFit(t *testing.T) {
	t.Parallel()
	var msgs []Msg
	for i := 1; i <= 30; i++ {
		msgs = append(msgs, Msg{Seq: int64(i), Author: "kumo", Body: fmt.Sprintf("message %d", i)})
	}
	out, more := Fit(msgs, false)
	if len(out) != MaxMsgs || more != 10 || out[0].Seq != 11 || out[len(out)-1].Seq != 30 {
		t.Fatalf("20 of 30: %d more %d, from %d", len(out), more, out[0].Seq)
	}
	// Calling: the last is the one that calls; 19 others.
	out, more = Fit(msgs, true)
	if len(out) != MaxMsgs || more != 10 || out[len(out)-1].Seq != 30 {
		t.Fatalf("calling: %d more %d", len(out), more)
	}
	// MaxChars: long ones leave out the earlier.
	long := []Msg{{Seq: 1, Body: strings.Repeat("a", 3000)}, {Seq: 2, Body: strings.Repeat("b", 3000)}, {Seq: 3, Body: strings.Repeat("c", 30000)}}
	out, more = Fit(long, true)
	if len(out) != 2 || more != 1 || out[0].Seq != 2 || out[1].Left != 10000 || Chars(out[1].Body) != CallMax {
		t.Fatalf("chars: %+v more %d", len(out), more)
	}
	// One alone past MaxChars, not the calling one: given cut.
	out, more = Fit(long[:1], false)
	if len(out) != 1 || more != 0 {
		t.Fatalf("alone: %d %d", len(out), more)
	}
	out, _ = Fit([]Msg{{Seq: 1, Body: strings.Repeat("x", 5000)}}, false)
	if out[0].Left != 1000 {
		t.Fatalf("cut: %d left", out[0].Left)
	}
	// What was said on the way fills the room people's words and replies leave, in order; it is
	// not counted as left out.
	mixed := []Msg{{Seq: 1, Body: "use green"}}
	for i := 2; i <= 40; i++ {
		mixed = append(mixed, Msg{Seq: int64(i), Body: "running the tests", Passing: true})
	}
	mixed = append(mixed, Msg{Seq: 41, Body: "all pass"}, Msg{Seq: 42, Body: "go on"})
	out, more = Fit(mixed, true)
	if len(out) != MaxMsgs || more != 0 || out[0].Seq != 1 || out[1].Seq != 24 || out[17].Seq != 40 || out[18].Seq != 41 || out[19].Seq != 42 {
		t.Fatalf("mixed: %d more %d: %+v", len(out), more, out)
	}
	// Words that take all the room leave none to what was said on the way.
	out, more = Fit([]Msg{{Seq: 1, Body: strings.Repeat("a", 3000)}, {Seq: 2, Body: strings.Repeat("b", 3900)}, {Seq: 3, Body: strings.Repeat("c", 200), Passing: true}}, false)
	if len(out) != 1 || more != 1 || out[0].Seq != 2 {
		t.Fatalf("no room: %d more %d", len(out), more)
	}
	// Not inside an escape.
	if s, _ := cutBody("ab&amp;cd", 4); s != "ab" {
		t.Fatalf("cut in an escape: %q", s)
	}
}

// The words read back: the channel, its messages, the calling one's words as @name.
func TestMessagesBack(t *testing.T) {
	t.Parallel()
	in := Of(IridiumPart(Iridium{Events: []string{"e"}}), ChannelPart(Channel{ID: "c&1", Name: "x", Members: []Member{{Name: "kumo", ID: "kumo"}},
		Msgs: []Msg{{Seq: 4, Author: "Ha\"ku", Body: "a &lt; b"}, {Seq: 5, Author: "kumo", Choice: 4, ChoiceBy: "Ha\"ku", Body: `<at name="Mio"/> go &amp; see`}}}))
	text := in.String()
	if !strings.Contains(text, `<choice of="4" by="Ha&quot;ku"/>`) {
		t.Fatalf("missing choice tag in:\n%s", text)
	}
	if ChannelOf(text) != "c&1" {
		t.Fatalf("channel: %q", ChannelOf(text))
	}
	ms := Messages(text)
	if len(ms) != 2 || ms[0].Seq != 4 || ms[0].Who != `Ha"ku` || ms[1].ID != "5" || ms[1].Who != "kumo" {
		t.Fatalf("%+v", ms)
	}
	if w, ok := Calling(text); !ok || w != "@Mio go & see" {
		t.Fatalf("calling: %q %v", w, ok)
	}
	if _, ok := Calling("[kumo] hi"); ok {
		t.Fatal("words of no channel")
	}
	if !Framed(text) || Framed("[kumo] <channel id=\"x\">") {
		t.Fatal("framed")
	}
}

// The Link hosts and Lite Bash connections of the person a turn is for: each one's system,
// files-only / not connected status; first in <iridium>, the events after it. None: omitted.
func TestComputers(t *testing.T) {
	t.Parallel()
	line := ComputersLine("kumo", []Computer{
		{Name: "host@otae", OS: "linux", Link: true},
		{Name: "host@mac", OS: "darwin", Link: true},
		{Name: "kumodeMacBoo", OS: "darwin"},
		{Name: "kumo-win", OS: "windows", Offline: true},
		{Name: "box"},
	})
	got := Of(IridiumPart(Iridium{Computers: line, Events: []string{Resumed("ir 问题")}})).String()
	want := "<iridium>\nkumo's links: host@otae (Linux), host@mac (macOS)\nkumo's Lite Bash: kumodeMacBoo (macOS), kumo-win (Windows, not connected), box\nIridium restarted"
	if !strings.HasPrefix(got, want) {
		t.Errorf("got:\n%s\nwant prefix:\n%s", got, want)
	}
	if got := ComputersLine("kumo", []Computer{{Name: "host@otae", OS: "linux", Link: true, Offline: true}}); got != "kumo's links: host@otae (Linux, not connected)" {
		t.Errorf("links only: %q", got)
	}
	if got := ComputersLine("a<b", nil); got != "" {
		t.Errorf("none should be omitted: %q", got)
	}
}

func TestUpdateAndTakePrompt(t *testing.T) {
	t.Parallel()
	upd := UpdateBlock(Update{Reason: "updated", Prompt: Instructions(Self{Agent: "codex", IR: true}), IR: true, Channel: "dev"})
	// Alone inside <iridium> before <channel>: empty <iridium> wrapper is stripped cleanly.
	in := Of(IridiumPart(Iridium{Update: upd}), ChannelPart(Channel{ID: "c1", Msgs: []Msg{{Seq: 1, Author: "kumo", Body: "hi"}}}))
	prompt, rest := TakePrompt(in)
	if prompt != upd {
		t.Fatalf("prompt:\n%s\nwant:\n%s", prompt, upd)
	}
	if strings.Contains(rest.String(), "<iridium>") || !strings.HasPrefix(rest.String(), `<channel id="c1">`) {
		t.Fatalf("rest should strip empty <iridium>:\n%s", rest.String())
	}
	// Alone with nothing after <iridium>: kept in the turn so the turn is never empty.
	alone := Of(IridiumPart(Iridium{Update: upd}))
	if p, r := TakePrompt(alone); p != "" || r.String() != alone.String() {
		t.Fatalf("alone should stay in turn: p=%q r=%q", p, r.String())
	}
}

func TestAuthorPlatformRenderAndParse(t *testing.T) {
	t.Parallel()
	in := Of(ChannelPart(Channel{
		ID: "c1",
		Msgs: []Msg{
			{Seq: 1, Author: "kumo", Body: "local"},
			{Seq: 2, Author: "kumo", Platform: "Kumo-2", Body: "from link"},
			{Seq: 3, Author: `a"b`, Platform: `QQ & "Bot"`, Quote: 2, Body: "from bot"},
		},
	}))
	text := in.String()
	if !strings.Contains(text, `<message id="1"><author name="kumo"/>local</message>`) {
		t.Fatalf("local author unexpectedly got platform:\n%s", text)
	}
	if !strings.Contains(text, `<message id="2"><author name="kumo" platform="Kumo-2"/>from link</message>`) {
		t.Fatalf("link author missing platform:\n%s", text)
	}
	ms := Messages(text)
	if len(ms) != 3 {
		t.Fatalf("parsed %d messages: %+v", len(ms), ms)
	}
	if ms[0].Who != "kumo" || ms[0].Platform != "" || ms[0].Words != "local" {
		t.Errorf("ms[0]: %+v", ms[0])
	}
	if ms[1].Who != "kumo" || ms[1].Platform != "Kumo-2" || ms[1].Words != "from link" {
		t.Errorf("ms[1]: %+v", ms[1])
	}
	if ms[2].Who != `a"b` || ms[2].Platform != `QQ & "Bot"` || ms[2].Words != `<quote id="2"/>from bot` {
		t.Errorf("ms[2]: %+v", ms[2])
	}
}

func TestSystemPromptRemoteFilePassthrough(t *testing.T) {
	t.Parallel()
	claude := System(Self{Session: "s1", Name: "agent", Agent: "claude", IR: true}).String()
	if !strings.Contains(claude, "/@ir/<computer>@<node>/<path>") || !strings.Contains(claude, "Read (text & images), then mcp__ir__edit / mcp__ir__write") {
		t.Errorf("claude prompt:\n%s", claude)
	}
	dsh := System(Self{Session: "s1", Name: "agent", Agent: "dsh", IR: true}).String()
	if !strings.Contains(dsh, "single-file read/edit/write/read_image") || !strings.Contains(dsh, "Images: read_image") {
		t.Errorf("dsh prompt:\n%s", dsh)
	}
	agy := System(Self{Session: "s1", Name: "agent", Agent: "agy", IR: true}).String()
	if !strings.Contains(agy, "read_file/edit_file/write_file are local-disk only") || !strings.Contains(agy, "/@ir/ files: use ir MCP read/edit/write") || !strings.Contains(agy, "local images: read_file") {
		t.Errorf("agy prompt:\n%s", agy)
	}
	codex := System(Self{Session: "s1", Name: "agent", Agent: "codex", IR: true}).String()
	if !strings.Contains(codex, "apply_patch/view_image are local-disk only") || !strings.Contains(codex, "/@ir/ files: use ir MCP read/edit/write") || !strings.Contains(codex, "local images: view_image") {
		t.Errorf("codex prompt:\n%s", codex)
	}
	for _, s := range []string{claude, dsh, agy, codex} {
		for _, bad := range []string{"ir_read", "see tool", "<computer>@<node>:<path>", "your files are there"} {
			if strings.Contains(strings.ToLower(s), bad) {
				t.Errorf("prompt unexpectedly contains %q:\n%s", bad, s)
			}
		}
	}
	noIR := System(Self{Session: "s1", Name: "agent", IR: false}).String()
	if strings.Contains(noIR, "/@ir/") {
		t.Errorf("system prompt without IR unexpectedly includes /@ir/")
	}
}

func TestProcRefIDsAndTakeover(t *testing.T) {
	t.Parallel()
	text := "Please inspect [Demo Web](ir:proc/demo-web) and `[Code Example](ir:proc/ignored-inline)`.\n" +
		"```\n[Fence Example](ir:proc/ignored-fence)\n```\n" +
		"[Demo Web](ir:proc/demo-web)\n[Agent](ir:proc/agent:s-123)"
	ids := ProcRefIDs(text)
	if len(ids) != 2 || ids[0] != "demo-web" || ids[1] != "agent:s-123" {
		t.Fatalf("unexpected ProcRefIDs: %v", ids)
	}

	exit := 1
	longCJK := strings.Repeat("中文报错信息", 100) // > 400 runes, multi-byte UTF-8
	block := ProcTakeover(ProcRef{
		ID:        "demo-web",
		Name:      "Demo Web",
		Kind:      "service",
		Mode:      "console",
		State:     "failed",
		Port:      5173,
		Cwd:       "/tmp/demo",
		Argv:      []string{"/usr/bin/node", "server.js", "--password=super-secret-flag"},
		Restart:   "on-failure",
		StopCmd:   "stop",
		ExitCode:  &exit,
		RecentErr: longCJK,
	})
	for _, want := range []string{
		`<proc id="demo-web"`,
		`state="failed"`,
		`exit="1"`,
		`port="5173"`,
		`bin="node"`,
		`stderr: …`,
		`POST internal/procs/demo-web/{start|stop|restart|stdin}`,
		`</proc>`,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("ProcTakeover missing %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "super-secret-flag") {
		t.Errorf("ProcTakeover leaked CLI flag secret:\n%s", block)
	}
	if !utf8.ValidString(block) {
		t.Errorf("ProcTakeover produced invalid UTF-8 after rune truncation")
	}

	agentBlock := ProcTakeover(ProcRef{ID: "agent:s-123", Name: "Makiko", Kind: "agent", State: "running", PID: 42})
	if !strings.Contains(agentBlock, "POST internal/procs/agent:s-123/stop") {
		t.Errorf("agent ProcTakeover missing stop hint:\n%s", agentBlock)
	}
}
