package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/pathsafe"
)

// A file shown by its path is linked as the words are said, however the path is written; inline
// code, fenced code, an address and a file not there stay as written. A standalone backticked
// embed line for a real file is unwrapped cleanly, while a missing one stays as code with no
// failure reported. The record reads the same link once the file is gone.
func TestEmbed(t *testing.T) {
	r := newRig(t)
	pic, odd := r.file("out/chart.png", "one"), r.file("out/my shot (2).png", "two")
	link := func(p string) (api.FileLink, error) { return r.s.Link("s1", p) }
	want := func(p string) string {
		t.Helper()
		l, err := r.s.Link("s1", p)
		if err != nil {
			t.Fatal(err)
		}
		return l.Link
	}
	one, two := want(pic), want(odd)
	for _, c := range []struct{ in, out string }{
		{"See ![a chart](" + pic + ").", "See ![a chart](" + one + ")."},
		{"![](file://" + pic + ")", "![](" + one + ")"},
		{"![](file://localhost" + pic + ")", "![](" + one + ")"},
		{`![a](` + pic + ` "title")`, "![a](" + one + ")"},
		{"![b](<" + odd + ">) ![c](" + odd + ")", "![b](" + two + ") ![c](" + two + ")"},
		{"![d](" + strings.ReplaceAll(odd, " ", "%20") + ")", "![d](" + two + ")"},
		{"`![a](" + pic + ")`", "![a](" + one + ")"},
		{"preview:\n  `![a](" + pic + ")`  \ndone", "preview:\n  ![a](" + one + ")  \ndone"},
	} {
		if got := r.s.Embed("s1", c.in, link); got != c.out {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.out)
		}
	}
	for _, same := range []string{
		"Use `![a](" + pic + ")` here",
		"`![a](" + pic + ".gone)`",
		"```\n![a](" + pic + ")\n```",
		"```\n`![a](" + pic + ")`\n```",
		"[a](" + pic + ")",
		"![a](https://x.test/a.png)",
		"![a](" + one + ")",
		"![a](" + pic + ".gone)",
	} {
		if got := r.s.Embed("s1", same, link); got != same {
			t.Errorf("%s: became %s", same, got)
		}
	}
	// EmbedWith reports failed unbackticked paths, never standalone backtick syntax examples.
	out, failed := r.s.EmbedWith("s1", "`![ex]("+pic+".gone)`\n![real]("+pic+".missing)", link)
	if !strings.Contains(out, "`![ex]("+pic+".gone)`") || len(failed) != 1 || failed[0].Path != pic+".missing" {
		t.Fatalf("EmbedWith: out=%q failed=%+v", out, failed)
	}

	os.Remove(pic)
	blocks := []api.Block{{Kind: api.BlockKindAssistant, Text: "![a](" + pic + ")"}}
	r.s.AnnotateBlocks("s1", "", blocks)
	if f := blocks[0].Files; blocks[0].Text != "![a]("+one+")" || len(f) != 1 || f[0].Path != one {
		t.Errorf("the record: %s %+v", blocks[0].Text, f)
	}
	if got := r.s.EmbeddedText("s2", "![a]("+pic+")"); strings.Contains(got, "ir:") {
		t.Errorf("another session's record: %s", got)
	}
}

// LinkEmbed allows a session to snapshot regular non-dot files inside its own EmbedDir subdir
// (such as Antigravity's brain/<conversation-id>/scratch/) while keeping the agent's home, dot
// subdirs, other sessions, symlinks, and normal Link calls strictly denied.
func TestLinkEmbedOwnDir(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	agyHome := filepath.Join(dir, ".gemini", "antigravity-cli")
	brain := filepath.Join(agyHome, "brain")
	ownScratch := filepath.Join(brain, "conv-1", "scratch")
	ownHidden := filepath.Join(brain, "conv-1", ".system_generated")
	otherScratch := filepath.Join(brain, "conv-2", "scratch")
	for _, d := range []string{ownScratch, ownHidden, otherScratch} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	preview := filepath.Join(ownScratch, "preview.html")
	secret := filepath.Join(agyHome, "antigravity-oauth-token")
	hidden := filepath.Join(ownHidden, "transcript.jsonl")
	other := filepath.Join(otherScratch, "other.html")
	escape := filepath.Join(ownScratch, "escape.txt")
	for p, body := range map[string]string{
		preview: "<h1>ok</h1>",
		secret:  "super-secret-token",
		hidden:  "internal log",
		other:   "other conv",
	} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(secret, escape); err != nil {
		t.Fatal(err)
	}

	s := New(Options{
		State: state,
		Guard: pathsafe.New(nil, []string{filepath.Join(dir, ".gemini")}, nil),
		EmbedDir: func(session string) (string, string) {
			if session == "s1" {
				return brain, "conv-1"
			}
			return "", ""
		},
	})

	// Normal Link still denies the file under ~/.gemini.
	if _, err := s.Link("s1", preview); !errors.Is(err, pathsafe.ErrDenied) {
		t.Fatalf("Link(preview): got %v, want ErrDenied", err)
	}

	// LinkEmbed snapshots the session's own non-dot file and serves the copy even after removal.
	l, err := s.LinkEmbed("s1", preview)
	if err != nil {
		t.Fatalf("LinkEmbed(preview): %v", err)
	}
	if err := os.Remove(preview); err != nil {
		t.Fatal(err)
	}
	served, err := s.Linked(l.File.Ref)
	if err != nil {
		t.Fatalf("Linked(copy): %v", err)
	}
	b, err := os.ReadFile(served)
	if err != nil || string(b) != "<h1>ok</h1>" {
		t.Fatalf("served copy: %q err=%v", string(b), err)
	}

	// Secrets, dot subdirs, other sessions, and symlink escapes stay strictly denied.
	for name, p := range map[string]string{
		"secret":      secret,
		"dot subdir":  hidden,
		"other conv":  other,
		"symlink":     escape,
	} {
		if _, err := s.LinkEmbed("s1", p); !errors.Is(err, pathsafe.ErrDenied) {
			t.Errorf("LinkEmbed(%s): got %v, want ErrDenied", name, err)
		}
	}
	if _, err := s.LinkEmbed("s2", other); !errors.Is(err, pathsafe.ErrDenied) {
		t.Errorf("LinkEmbed(other session): got %v, want ErrDenied", err)
	}
}
