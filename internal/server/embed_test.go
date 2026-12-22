package server

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

var embeddedRef = regexp.MustCompile(`!\[plot\]\(ir:([a-z2-7]{10})\)`)

// A file an agent's reply shows by its path is the channel's as the reply is said: copied, the
// path written as its link, the original gone. The same of an agent another Iridium runs, whose
// file is there, and of what an agent says with ir.
func TestEmbeddedByPath(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work), Text: "first"})
	b.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: rm.App, Agent: "claude", Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	j := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session != "" && m.Node == "" })
	if i < 0 || j < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	put := func(l *live, name, body string) string {
		p := filepath.Join(l.work, name)
		if err := os.WriteFile(p, []byte("\x89PNG\r\n\x1a\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	shown := func(who, name string, size int64) {
		t.Helper()
		for _, m := range b.waitSaid("web", ch, who, "![plot](ir:") {
			g := embeddedRef.FindStringSubmatch(m)
			if g == nil || !strings.Contains(m, who) {
				continue
			}
			var f api.FileRef
			b.want(200, "web", "GET", "/v1/internal/sessions/"+ch+"/files/"+g[1]+"/info", nil, &f)
			if f.Name != name || f.Size != size {
				t.Fatalf("%s: %+v", who, f)
			}
			return
		}
		t.Fatalf("%s: no file", who)
	}

	here := put(b, "here.png", "1")
	b.send("web", ch, api.Send{Text: "@" + ms.Members[j].Shown + " local ![plot](" + here + ")"})
	shown(" local ", "here.png", 9)
	os.Remove(here)
	shown(" local ", "here.png", 9)

	there := put(a, "there.png", "22")
	b.send("web", ch, api.Send{Text: "@" + ms.Members[i].Shown + " far ![plot](" + there + ")"})
	shown(" far ", "there.png", 10)

	sent := put(b, "sent.png", "333")
	if code := b.sat("agent-in:"+ms.Members[j].Session, "message.create", map[string]any{"channel_id": ch, "_data": map[string]any{"text": "by ir ![plot](" + sent + ")"}}, nil); code != 200 {
		t.Fatalf("message.create: %d", code)
	}
	shown("by ir", "sent.png", 11)
	// A person's words are as written.
	mine := put(b, "mine.png", "4")
	b.send("web", ch, api.Send{Text: "mine ![plot](" + mine + ")"})
	for _, m := range b.waitSaid("web", ch, "mine ![plot]("+mine) {
		if strings.Contains(m, " mine ![plot](ir:") && !strings.Contains(m, "ok: ") {
			t.Fatalf("a person's: %s", m)
		}
	}
}
