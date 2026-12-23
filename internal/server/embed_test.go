package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A file an agent's reply shows by its path is linked as it is said, in backticks of its own too;
// one not there stays as it was written, and the agent is told so with its next message.
func TestReplyEmbeds(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "hi"})
	l.waitReply("web", ch, "ok: hi")
	missing, page := filepath.Join(l.work, "does-not-exist.html"), filepath.Join(l.work, "ok.html")
	if err := os.WriteFile(page, []byte("<h1>ok</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := l.send("web", ch, api.Send{Text: "Preview:\n![gone](" + missing + ")\n`![page](" + page + ")`"}); code != 200 {
		t.Fatalf("send: %d", code)
	}
	said := l.waitSaid("web", ch, "@claude ", "![gone]("+missing+")")
	if m := said[len(said)-1]; !strings.Contains(m, "\n![page](ir:") {
		t.Errorf("the page is not linked: %s", m)
	}
	l.idle(l.agentOf(ch))
	if code, _ := l.send("web", ch, api.Send{Text: "and now"}); code != 200 {
		t.Fatalf("send: %d", code)
	}
	given := l.givenWith(l.agentOf(ch), "and now")
	if !strings.Contains(given, missing) || !strings.Contains(given, "file not found") {
		t.Errorf("not told of the file that is not there: %s", given)
	}
}
