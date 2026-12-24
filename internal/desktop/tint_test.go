package desktop

import "testing"

func TestValidTint(t *testing.T) {
	for s, want := range map[string]bool{"": true, "ink": true, "wave": true, "blue": true, "#12ab9F": true, "#12ab9": false, "pink": false, "url(x)": false} {
		if validTint(s) != want {
			t.Errorf("%q: %v", s, !want)
		}
	}
}
