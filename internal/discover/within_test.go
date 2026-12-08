package discover

import "testing"

// within: folder keys (place.Key) at the same computer, as that computer's paths are.
func TestWithinKeys(t *testing.T) {
	for _, c := range []struct {
		p, dir string
		want   bool
	}{
		{"/a/b", "/a", true},
		{"/a/bc", "/a/b", false},
		{"app1:/a/b", "app1:/a", true},
		{"app1:/a/b", "app2:/a", false},
		{"app1:/a/b", "/a", false},
		{"/a/b", "app1:/a", false},
		{"app1:C:/Users/k/x", "app1:C:/Users/k", true},
		{"app1:c:/users/K/x", "app1:C:/Users/k", true}, // Windows: any case
		{"app1:C:/Users/kx", "app1:C:/Users/k", false},
		{"app1:C:/x", "app1:C:/", true},
		{"app1://server/share/x", "app1://server/share", true},
		{"app1:/Users/K/x", "app1:/Users/k", false}, // a Mac's: its case
	} {
		if got := within(c.p, c.dir); got != c.want {
			t.Errorf("within(%q, %q) = %v, want %v", c.p, c.dir, got, c.want)
		}
	}
}
