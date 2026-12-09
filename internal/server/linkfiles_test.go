package server

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

// A node is a place (docs/node.md "目标"): B reads what A shares of its files, the folders of the
// groups A's link shares, as "<A's name>:<path>", read only; nothing outside them, nothing at all
// while none is shared. A session B opens at A goes in a folder of them, never another.
func TestLinkFolders(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	rm := pairLink(t, a, b)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	g, h := filepath.Join(a.work, "g"), filepath.Join(a.work, "h")
	for name, body := range map[string]string{"g/a.txt": "hello", "g/.env": "SECRET=1", "g/sub/b.txt": "b", "h/secret.txt": "no"} {
		p := filepath.Join(a.work, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gid, err := a.s.st.CreateWorkspace("g", g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.s.st.CreateWorkspace("h", h); err != nil {
		t.Fatal(err)
	}
	node, ok := b.s.gate().Endpoint(rm.App)
	if !ok || node.Name == "" {
		t.Fatalf("A at B: %+v", node)
	}
	at := func(p string) string { return url.QueryEscape("host@" + node.Name + ":" + p) }

	// Nothing shared: nothing there.
	b.want(422, "socket", "GET", "/v1/internal/files?path="+at(g), nil, nil)
	if _, err := rm.Open(ctx, sessions.Open{Login: "claude", Cwd: g}); !errors.Is(err, session.ErrBadRequest) {
		t.Fatalf("opened with nothing shared: %v", err)
	}

	links := a.s.links.List()
	a.want(200, "socket", "PATCH", "/v1/internal/serverlinks/"+links[0].ID, api.ServerLinkPatch{Groups: &[]int64{gid}}, nil)

	// Listed, by its name: no dot names, read only, the path said as it is asked again.
	var l api.DirListing
	b.want(200, "socket", "GET", "/v1/internal/files?path="+at(g), nil, &l)
	names := []string{}
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"a.txt", "sub"}) || !l.ReadOnly || l.Path != "host@"+node.Name+":"+filepath.ToSlash(g) {
		t.Fatalf("listed: %+v", l)
	}
	// The file browser opens at its first shared folder; a file read whole.
	b.want(200, "web", "GET", "/v1/internal/web/files?path="+url.QueryEscape("host@"+node.Name+":"), nil, &l)
	if l.Path != "host@"+node.Name+":"+filepath.ToSlash(g) {
		t.Fatalf("opened at: %+v", l)
	}
	var body string
	if code := b.do("web", "GET", "/v1/internal/web/files/content?path="+at(filepath.Join(g, "a.txt")), nil, &body); code != 200 || body != "hello" {
		t.Fatalf("read: %q", body)
	}
	// Copied here (ir cp otae:<path> <here>); never there.
	var raw string
	b.do("socket", "POST", "/v1/internal/files/copy", api.Copy{From: "host@" + node.Name + ":" + filepath.Join(g, "a.txt"), To: atHost(filepath.Join(b.work, "a.txt"))}, &raw)
	if got, err := os.ReadFile(filepath.Join(b.work, "a.txt")); err != nil || string(got) != "hello" {
		t.Fatalf("copied: %q %v %s", got, err, raw)
	}
	b.do("socket", "POST", "/v1/internal/files/copy", api.Copy{From: atHost(filepath.Join(b.work, "a.txt")), To: "host@" + node.Name + ":" + filepath.Join(g, "c.txt")}, &raw)
	if _, err := os.Stat(filepath.Join(g, "c.txt")); err == nil {
		t.Fatalf("copied there: %s", raw)
	}
	// The picker's subfolders.
	var fs api.Folders
	b.want(200, "socket", "GET", "/v1/internal/folders?path="+at(g), nil, &fs)
	if !slices.Equal(fs.Folders, []string{"sub"}) {
		t.Fatalf("folders: %+v", fs)
	}
	// Outside the shared folders, a dot name, a write: refused.
	b.want(403, "web", "GET", "/v1/internal/web/files/content?path="+at(filepath.Join(h, "secret.txt")), nil, nil)
	if code := b.do("web", "GET", "/v1/internal/web/files/content?path="+at(filepath.Join(g, ".env")), nil, nil); code == 200 {
		t.Fatal("a dot name read")
	}
	b.want(403, "socket", "POST", "/v1/internal/folders", api.NewFolder{Path: "host@" + node.Name + ":" + g, Name: "x"}, nil)
	if _, err := os.Stat(filepath.Join(g, "x")); err == nil {
		t.Fatal("made at A")
	}
	// No terminal there.
	b.want(422, "socket", "POST", "/v1/internal/terms", api.NewTerm{Computer: node.Name}, nil)

	// A session opened in a shared folder runs there; in another, refused.
	if _, err := rm.Open(ctx, sessions.Open{Login: "claude", Cwd: h}); !errors.Is(err, session.ErrBadRequest) {
		t.Fatalf("opened outside: %v", err)
	}
	// Added to a channel at B by a place at A: A's agent, in that folder.
	ch := b.create(200, "web", api.NewSession{Cwd: atHost(b.work)})
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Cwd: "host@" + node.Name + ":" + filepath.Join(g, "sub")}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	st, err := a.s.ss.State(ms.Members[i].Session)
	if err != nil || st.Cwd != filepath.Join(g, "sub") {
		t.Fatalf("at A: %+v %v", st, err)
	}
	// A folder at another place is no folder of A's.
	b.want(400, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: rm.App, Agent: api.AgentClaude, Cwd: atHost(g)}, nil)
}
