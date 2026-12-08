package prompts

import (
	"slices"
	"testing"
)

// The changes are numbered in order from 1, each of a section of the system prompt, with a reason.
func TestChanges(t *testing.T) {
	t.Parallel()
	sections := []string{"self", "glossary", "rules", "ir", "role", "memory"}
	for i, c := range Changes() {
		if c.ID != i+1 || c.Version == "" || c.Reason == "" || !slices.Contains(sections, c.Section) {
			t.Errorf("change %d: %+v", i+1, c)
		}
	}
	if Latest() != len(Changes()) || len(Since(Latest(), nil)) != 0 || len(Since(0, func(s string) bool { return s == "rules" })) == 0 {
		t.Error("Since")
	}
}

// Seven templates: five of the system prompt, one of Iridium's words, one of a channel's, and a
// file of the lines that go with words not Iridium's.
func TestTemplates(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"self", "glossary", "rules", "ir", "role", "memory", "changed", "todo-name", "event-name-taken", "event-secret", "event-compacted", "event-work-moved", "event-joined-from", "posted-in-work", "channel-open", "members", "message", "more", "todo-title", "tag"} {
		if !slices.Contains(Blocks(), want) {
			t.Errorf("no block %q", want)
		}
	}
	if Body(`a<b&c>"`) != `a&lt;b&amp;c>"` || Attr("a\"<&\nb") != "a&quot;&lt;&amp; b" || Unbody(Body("x<&y")) != "x<&y" {
		t.Error("escapes")
	}
}
