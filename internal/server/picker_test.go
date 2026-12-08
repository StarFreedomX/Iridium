package server

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
)

// The folder picker here: within its roots, the first its ~; folders only, none hidden, a link
// where it leads to a folder within them; no parent at the top; outside them 403, none 422. A
// new folder where the browser shows, outside the roots too; a name any computer takes, none on
// the way hidden.
func TestPickerHere(t *testing.T) {
	t.Parallel()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(root, "home")
	for _, d := range []string{"b", "A", "c/d", ".hidden"} {
		os.MkdirAll(filepath.Join(home, d), 0o700)
	}
	os.WriteFile(filepath.Join(home, "file.txt"), nil, 0o600)
	outside := filepath.Join(root, "outside")
	os.MkdirAll(outside, 0o700)
	os.Symlink(filepath.Join(home, "c"), filepath.Join(home, "link-c"))
	os.Symlink(outside, filepath.Join(home, "link-out"))
	os.Symlink(filepath.Join(home, "none"), filepath.Join(home, "gone"))
	l := startWith(t, func(s *Server, _ config.Config, _ string) { s.FolderRoots = []string{home} })
	q := func(p string) string { return "/v1/internal/folders?path=" + url.QueryEscape(p) }

	var fl api.Folders
	l.want(200, "socket", "GET", q("~"), nil, &fl)
	if fl.Path != home || fl.Parent != "" || !slices.Equal(fl.Folders, []string{"A", "b", "c", "link-c"}) {
		t.Errorf("~: %+v", fl)
	}
	fl = api.Folders{}
	l.want(200, "socket", "GET", q("~/c"), nil, &fl)
	if fl.Path != filepath.Join(home, "c") || fl.Parent != home || !slices.Equal(fl.Folders, []string{"d"}) {
		t.Errorf("~/c: %+v", fl)
	}
	for _, p := range []string{outside, filepath.Join(home, "link-out"), filepath.Join(home, "c", "..", "..")} {
		l.want(403, "socket", "GET", q(p), nil, nil)
	}
	l.want(422, "socket", "GET", q(filepath.Join(home, "none")), nil, nil)

	var made api.FolderReply
	l.want(200, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: outside, Name: "new one"}, &made)
	if made.Path != filepath.Join(outside, "new one") {
		t.Errorf("made: %+v", made)
	}
	for _, name := range []string{"", ".", "..", ".dot", "a/b", `a\b`, "a:b", "a?", "  "} {
		l.want(400, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: home, Name: name}, nil)
	}
	l.want(403, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: filepath.Join(home, ".hidden"), Name: "x"}, nil)
	l.want(422, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: filepath.Join(home, "file.txt"), Name: "x"}, nil)
}

// The picker at a computer as here: a link there shown where it leads to a folder, a hidden one
// not; the parent the folder above.
func TestPickerThere(t *testing.T) {
	t.Parallel()
	l, there, _, _ := acrossRig(t, false, nil)
	box := filepath.Join(there, "box")
	for _, d := range []string{"z", ".hidden", "real"} {
		os.MkdirAll(filepath.Join(box, d), 0o700)
	}
	os.Symlink(filepath.Join(box, "real"), filepath.Join(box, "to-real"))
	os.Symlink(filepath.Join(box, "none"), filepath.Join(box, "gone"))
	os.WriteFile(filepath.Join(box, "f"), nil, 0o600)
	var fl api.Folders
	l.want(200, "socket", "GET", "/v1/internal/folders?machine=pc&path="+url.QueryEscape(box), nil, &fl)
	if !slices.Equal(fl.Folders, []string{"real", "to-real", "z"}) || fl.Parent == "" {
		t.Errorf("folders there: %+v", fl)
	}
}
