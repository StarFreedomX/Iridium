package assemble

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/prompts"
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
	// Not inside an escape.
	if s, _ := cutBody("ab&amp;cd", 4); s != "ab" {
		t.Fatalf("cut in an escape: %q", s)
	}
}

// A cut message says how many characters are left and, with ir, how to read it whole.
func TestCutPointer(t *testing.T) {
	t.Parallel()
	c := ChannelWords(Channel{ID: "ch", Pull: true, Msgs: []Msg{{Seq: 9, Author: "kumo", Body: "abc", Left: 5}}}).String()
	if !strings.Contains(c, "abc[5 more characters: ir api message.get channel_id=ch message_id=9]</message>") {
		t.Fatal(c)
	}
	c = ChannelWords(Channel{ID: "ch", Msgs: []Msg{{Seq: 9, Author: "kumo", Body: "abc", Left: 5}}}).String()
	if !strings.Contains(c, "abc[5 more characters]</message>") {
		t.Fatal(c)
	}
}

// The words read back: the channel, its messages, the calling one's words as @name.
func TestMessagesBack(t *testing.T) {
	t.Parallel()
	in := Of(IridiumPart(Iridium{Events: []string{"e"}}), ChannelPart(Channel{ID: "c&1", Name: "x", Members: []Member{{Name: "kumo", ID: "kumo"}},
		Msgs: []Msg{{Seq: 4, Author: "Ha\"ku", Body: "a &lt; b"}, {Seq: 5, Author: "kumo", Quote: 4, Body: `<at name="Mio"/> go &amp; see`}}}))
	text := in.String()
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

// What is kept: each part's kind, its sections' sizes, the whole; read back from JSON.
func TestRecord(t *testing.T) {
	t.Parallel()
	in := Of(IridiumPart(Iridium{TodoName: true}), ChannelPart(Channel{ID: "c", Members: []Member{{Name: "克劳德", ID: "agent:s"}}, More: 3, Msgs: []Msg{{Seq: 1, Author: "克劳德", Body: "你好"}}}))
	r := in.Record()
	if r.Kind != KindIridium || len(r.Parts) != 2 || r.Parts[0].Kind != KindIridium || r.Parts[1].Kind != KindChannel || r.Chars != Chars(in.String()) || r.Text != in.String() {
		t.Fatalf("%+v", r)
	}
	var names []string
	sum := 0
	for _, s := range r.Parts[1].Sections {
		names = append(names, s.Name)
		sum += s.Chars
	}
	if strings.Join(names, ",") != "members,more,messages" || sum >= r.Parts[1].Chars {
		t.Fatalf("sections %v %d of %d", names, sum, r.Parts[1].Chars)
	}
	if r.Parts[1].Sections[2].Chars != Chars(`<message id="1"><author name="克劳德"/>你好</message>`) {
		t.Fatalf("chars, not bytes: %+v", r.Parts[1].Sections[2])
	}
	// Across to another Iridium and back, the same.
	b, _ := json.Marshal(in)
	var back Injection
	if err := json.Unmarshal(b, &back); err != nil || back.String() != in.String() {
		t.Fatalf("wire: %v\n%s", err, back.String())
	}
}

// The system prompt: its sections as they are, whole; more memories than given counted as more.
func TestSystem(t *testing.T) {
	t.Parallel()
	s := typicalSelf
	r := System(s).Record()
	var names []string
	for _, x := range r.Parts[0].Sections {
		names = append(names, x.Name)
	}
	if strings.Join(names, ",") != "self,glossary,rules,ir,memory" {
		t.Fatalf("sections: %v", names)
	}
	// No ir: no <ir>, nor a word of it in the rules.
	bare := s
	bare.IR = false
	if txt := System(bare).String(); strings.Contains(txt, "<ir>") || strings.Contains(txt, "ir api") {
		t.Fatal(txt)
	}
	// Many memories: all given, those past them counted as more.
	s.Memory = nil
	for i := 0; i < 10; i++ {
		s.Memory = append(s.Memory, Memory{At: 1764000000000, Text: fmt.Sprintf("memory %d %s", i, strings.Repeat("x", 150))})
	}
	s.More, s.Persona = 2, "I review Go code."
	txt := System(s).String()
	if !strings.Contains(txt, "memory 0 ") || !strings.Contains(txt, "memory 9 ") || !strings.Contains(txt, "more: ir api GET internal/self") || !strings.Contains(txt, "<role>\nI review Go code.\n</role>") {
		t.Fatal(txt)
	}
	// A role's words, however long: whole.
	s.Memory, s.Persona = nil, strings.Repeat("r", 5000)
	if !strings.Contains(System(s).String(), s.Persona) {
		t.Fatal("persona cut")
	}
}

// Iridium's words: what changed, a name to choose, events; nothing when there is nothing.
func TestIridium(t *testing.T) {
	t.Parallel()
	if !Of(IridiumPart(Iridium{})).Empty() {
		t.Fatal("empty")
	}
	w := Iridium{Changed: append([]Changed{ChangedName("Mio")}, ChangedSince(typicalSelf, 0)...), TodoName: true, Avoid: []string{"Ha", "Mi"},
		Events: []string{SecretStored("K", "ab…z", "a\nnote"), PlainAt("ir 问题", []string{"Haku"}), NameTaken("dev", "c1", "agent:x", "Rin", "Rin-2")}}
	txt := Of(IridiumPart(w)).String()
	for _, want := range []string{"<iridium>\n", `<changed reason="a person named you Mio"></changed>`, "<todo>choose your name: ir api PATCH internal/self name=<name>\n(a name as anime characters have: an everyday given name, or a thing whose meaning fits; short, easy to call; to keep names apart, not beginning with Ha, Mi)</todo>", "In channel dev, agent:x already goes by Rin; there you are Rin-2.\nTo go by another name there: ir api PATCH internal/channels/c1/members/self nick=<name>", "Write {{K}} in its place", " — a note.", "@Haku as plain text", "\n</iridium>"} {
		if !strings.Contains(txt, want) {
			t.Errorf("no %q in\n%s", want, txt)
		}
	}
	// One <changed> a section, its reasons together; the reasons alone, not the section again
	// (said back in the channel as if a message; kumo, 2026-12-09).
	if n := strings.Count(txt, "<changed "); n != 1+len(sectionsOf(prompts.Changes())) {
		t.Errorf("%d <changed>", n)
	}
	for _, not := range []string{"<rules>", "<glossary>", "<ir>", "<self "} {
		if strings.Contains(txt, not) {
			t.Errorf("%s again in\n%s", not, txt)
		}
	}
	if c := prompts.Changes()[len(prompts.Changes())-1]; !strings.Contains(txt, prompts.Attr(c.Reason)) {
		t.Errorf("no reason %q in\n%s", c.Reason, txt)
	}
	// The sections as they are now, apart: reference, taken out whole by a driver that gives them
	// as developer instructions (TakePrompt).
	w.Prompt = PromptNow(typicalSelf, 0)
	if !strings.Contains(w.Prompt, "<rules>") || !strings.Contains(w.Prompt, "<ir>") || PromptNow(typicalSelf, Latest()) != "" {
		t.Fatalf("now: %q", w.Prompt)
	}
	in := Of(IridiumPart(w), ChannelPart(Channel{ID: "c1", Msgs: []Msg{{Seq: 1, Author: "kumo", Body: "hi"}}}))
	prompt, rest := TakePrompt(in)
	if !strings.HasPrefix(prompt, "<prompt-now note=\"") || !strings.HasSuffix(prompt, "\n</prompt-now>") || !strings.Contains(prompt, "\n<rules>\n") {
		t.Errorf("taken: %q", prompt)
	}
	if r := rest.String(); r != strings.Replace(in.String(), "\n"+prompt, "", 1) || strings.Contains(r, "<rules>") || !strings.HasPrefix(r, "<iridium>\n<changed ") || !strings.Contains(r, "<todo>") || !strings.Contains(r, "<message id=\"1\">") {
		t.Errorf("rest:\n%s", r)
	}
	if p, r := TakePrompt(Input("<iridium>\n<prompt-now x>\n</iridium>")); p != "" || r.String() != "<iridium>\n<prompt-now x>\n</iridium>" {
		t.Errorf("no block: %q", p)
	}
	// None since the latest.
	if cs := ChangedSince(typicalSelf, Latest()); len(cs) != 0 {
		t.Fatalf("%+v", cs)
	}
}

// A name and a colour to choose: together where both lack, each alone; the free colours said
// where given; a colour's change told as a name's is.
func TestTodoNameColor(t *testing.T) {
	t.Parallel()
	name := "a name as anime characters have: an everyday given name, or a thing whose meaning fits; short, easy to call"
	for _, c := range []struct {
		w    Iridium
		want string
	}{
		{Iridium{TodoName: true, TodoColor: true, Avoid: []string{"Mi"}, Free: []string{"green", "purple"}},
			"<todo>choose your name and colour: ir api PATCH internal/self name=<name> color=<colour>\n(" + name + "; to keep names apart, not beginning with Mi; colour one of green, purple)</todo>"},
		{Iridium{TodoName: true, TodoColor: true},
			"<todo>choose your name and colour: ir api PATCH internal/self name=<name> color=<colour>\n(" + name + "; colour one of red, orange, yellow, green, blue, purple)</todo>"},
		{Iridium{TodoColor: true, Avoid: []string{"Mi"}, Free: []string{"red"}},
			"<todo>choose your colour: ir api PATCH internal/self color=<colour>\n(one of red)</todo>"},
		{Iridium{TodoName: true, Free: []string{"red"}},
			"<todo>choose your name: ir api PATCH internal/self name=<name>\n(" + name + ")</todo>"},
	} {
		if got := Of(IridiumPart(c.w)).String(); got != "<iridium>\n"+c.want+"\n</iridium>" {
			t.Errorf("%+v:\n%s\nwant\n%s", c.w, got, c.want)
		}
	}
	if Of(IridiumPart(Iridium{TodoColor: true})).Empty() {
		t.Error("a colour's to-do is nothing")
	}
	for c, want := range map[string]string{"green": "a person coloured you green", "": "a person took your colour; you have none"} {
		if got := ChangedColor(c).Reason; got != want {
			t.Errorf("%q: %q", c, got)
		}
	}
}

func sectionsOf(cs []prompts.Change) map[string]bool {
	out := map[string]bool{}
	for _, c := range cs {
		out[c.Section] = true
	}
	return out
}

// A direct message: "[tag] " and the words; a command, Iridium's words and a channel's as they are.
func TestMessage(t *testing.T) {
	t.Parallel()
	for _, c := range [][4]string{
		{"kumo", "t-1", "hi", "[kumo] hi"},
		{"", "t-1", "hi", "[t-1] hi"},
		{"kumo", "t-1", "/compact", "/compact"},
		{"kumo", "t-1", "<channel id=\"x\">\n</channel>", "<channel id=\"x\">\n</channel>"},
	} {
		if got := Message(c[0], c[1], c[2]).String(); got != c[3] {
			t.Errorf("%q: %q", c, got)
		}
	}
	if got := Of(IridiumPart(Iridium{Events: []string{"e"}})).Then(Message("kumo", "", "hi")).String(); got != "<iridium>\ne\n</iridium>\n[kumo] hi" {
		t.Errorf("%q", got)
	}
	if Denied("").String() != "The user said no." || Denied("not now").String() != "not now" {
		t.Error("denied")
	}
	if Attachment("/a/b.png") != "[附件] `/a/b.png`" {
		t.Error(Attachment("/a/b.png"))
	}
}

// A name is asked not to begin as the recent ones do: their first two letters, each once, sorted;
// a Chinese name by its pinyin; none for one beginning with neither.
func TestNameStarts(t *testing.T) {
	got := NameStarts([]string{"Rin", "rio", "Haku", "Mio", "mika", "克劳德", "X", "K2", "", "阿狸", "大肥鱼派", "7z"})
	if want := []string{"Al", "Da", "Ha", "K", "Ke", "Mi", "Ri", "X"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if got := NameStarts([]string{"ミオ", "1"}); got != nil {
		t.Errorf("neither Latin nor Chinese: %v", got)
	}
}
