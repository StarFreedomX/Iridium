package pathsafe

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWithin(t *testing.T) {
	cases := []struct {
		p, dir string
		want   bool
	}{
		// Mac and Linux.
		{"/a/b", "/a/b", true},
		{"/a/b/c", "/a/b", true},
		{"/a/bc", "/a/b", false}, // a prefix, not a folder
		{"/a", "/a/b", false},
		{"/a/b/", "/a/b", true},
		{"/a/b", "/a/b/", true},
		{"/a/b/c", "/a/b//", true},
		{"/a//b/./c", "/a/b", true},
		{"/a/b/../c", "/a/b", false},
		{"/a/b/..", "/a/b", false},
		{"/anything", "/", true},
		{"/", "/", true},
		{"/A/b", "/a", runtime.GOOS == "windows"},
		{"a/b", "/a", false}, // relative in rooted
		{"/a/b", "a", false},
		{"a/b", "a", true},
		{"..", ".", false},
		{"../../a", "..", false},
		{"../a", "..", true},
		{"", "/a", false},
		{"/a", "", false},
		// Windows, wherever: a drive, either separator, any case.
		{`C:\a\b`, `C:\a`, true},
		{`C:\a\bc`, `C:\a\b`, false},
		{`C:/a/b`, `C:\a`, true},
		{`C:\a/b\c`, `C:/a/b`, true},
		{`c:\A\B`, `C:\a`, true},
		{`C:\a`, `C:\a\`, true},
		{`C:\a\b\`, `C:\a\b`, true},
		{`C:\x`, `C:\`, true},
		{`C:\x`, `C:/`, true},
		{`C:\`, `C:\`, true},
		{`C:\x`, `D:\`, false},
		{`C:\a\..\b`, `C:\a`, false},
		{`C:\..\a`, `C:\a`, true}, // .. at a root is the root
		{`C:a`, `C:\`, false},     // the drive's own folder, not its root
		// Shares.
		{`\\server\share\a`, `\\server\share`, true},
		{`\\server\share`, `\\server\share\`, true},
		{`//server/share/a`, `\\server\share`, runtime.GOOS == "windows"}, // elsewhere a share is \\ alone
		{`\\SERVER\Share\a`, `\\server\share`, true},
		{`\\server\share2\a`, `\\server\share`, false},
		{`\\server\shareX`, `\\server\share`, false},
		{`\\other\share\a`, `\\server\share`, false},
		// One form in the other: never.
		{`C:\a`, "/", false},
		{"/a", `C:\`, false},
		{`\\server\share\a`, "/", runtime.GOOS == "windows"},
	}
	for _, c := range cases {
		if got := Within(c.p, c.dir); got != c.want {
			t.Errorf("Within(%q, %q) = %v, want %v", c.p, c.dir, got, c.want)
		}
	}
}

// TestWithinAsRel: on this computer's own paths Within says what filepath.Rel does (the
// executor's test before it).
func TestWithinAsRel(t *testing.T) {
	rel := func(p, root string) bool {
		r, err := filepath.Rel(root, p)
		return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
	}
	paths := []string{"/", "/a", "/a/", "/a/b", "/a/bc", "/a/b/c", "/A/b", "/a/./b", "/a/../b", "/..", "/a/..b",
		"a", "a/b", "..", "../a", ".", "", "/a//b"}
	if runtime.GOOS == "windows" {
		paths = []string{`C:\`, `C:\a`, `c:\A\b`, `C:/a/b`, `C:\a\bc`, `D:\a`, `C:a`, `C:`, `\a`, `\\s\sh`, `\\s\sh\a`,
			`\\S\SH\a\b`, `\\s\other`, `C:\a\..\b`, `C:\..`, `a`, `a\b`, `..\a`}
	}
	for _, p := range paths {
		for _, root := range paths {
			if p == "" || root == "" {
				continue
			}
			if got, want := Within(p, root), rel(p, root); got != want {
				t.Errorf("Within(%q, %q) = %v; filepath.Rel says %v", p, root, got, want)
			}
		}
	}
}
