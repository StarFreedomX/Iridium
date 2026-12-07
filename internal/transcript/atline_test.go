package transcript

import "testing"

// A line names whom its <at> elements call, as words: never the element itself.
func TestOneLineAts(t *testing.T) {
	for in, want := range map[string]string{
		`<at name="kumo"/> 唤醒规则改好了`:            "@kumo 唤醒规则改好了",
		`<at type="all"/> look`:                "@全体成员 look",
		`hi <at role="agent"/>`:                "hi @全体Agent",
		`<at id="agent:x" name="A&amp;B"/> ok`: "@A&B ok",
		`<at id="agent:x"/> ok`:                "ok",
	} {
		if got := oneLine(in); got != want {
			t.Errorf("oneLine(%q) = %q, want %q", in, got, want)
		}
	}
}
