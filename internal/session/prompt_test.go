package session

import (
	"strings"
	"testing"
)

func TestSystemPrompt(t *testing.T) {
	t.Parallel()
	p := SystemPrompt("zh")
	for _, want := range []string{`<self id="agent:s1"`, `language="Chinese"`, "<glossary>", "<rules>", `<at name="…"/>`, "<ir>", "ir api [METHOD]", "ir run --secret", "POST internal/links path=<path>", "](ir:<id>)", `channel.update channel_id=<id> data.name="<title>"`, "ir api help <route | topic | words>", "ir sh <machine>"} {
		if !strings.Contains(p, want) {
			t.Errorf("no %q in:\n%s", want, p)
		}
	}
	// The admin commands and the routes past common are left to ir --help and ir api help.
	if strings.Contains(p, "ir public") || strings.Contains(p, "# common") || len([]rune(p)) > 3000 {
		t.Errorf("admin commands in the prompt:\n%s", p)
	}
	if p := SystemPrompt(""); strings.Contains(p, "language=") {
		t.Error("a language with none known")
	}
	if p := SystemPrompt("en"); !strings.Contains(p, `language="English"`) {
		t.Error("English")
	}
}
