package files

import (
	"os"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A file shown by its path is linked as the words are said, however the path is written; code, an
// address and a file not there stay as written. The record reads the same link once the file is gone.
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
		{`![a](` + pic + ` "title")`, "![a](" + one + ")"},
		{"![b](<" + odd + ">) ![c](" + odd + ")", "![b](" + two + ") ![c](" + two + ")"},
		{"![d](" + strings.ReplaceAll(odd, " ", "%20") + ")", "![d](" + two + ")"},
	} {
		if got := r.s.Embed("s1", c.in, link); got != c.out {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.out)
		}
	}
	for _, same := range []string{
		"`![a](" + pic + ")`", "```\n![a](" + pic + ")\n```", "[a](" + pic + ")",
		"![a](https://x.test/a.png)", "![a](" + one + ")", "![a](" + pic + ".gone)",
	} {
		if got := r.s.Embed("s1", same, link); got != same {
			t.Errorf("%s: became %s", same, got)
		}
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
