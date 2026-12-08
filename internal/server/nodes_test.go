package server

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/discover"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// Nodes by name (docs/node.md "名字", "接口"): GET internal/nodes lists this one first, then each
// Iridium linked here, an old name kept as an alias; this node's own name is taken; a name that
// finds nothing is 422 no_such_node or no_such_computer; host names this node's own place.
func TestNodes(t *testing.T) {
	t.Parallel()
	l := startWith(t, func(s *Server, cfg config.Config, _ string) {
		empty := t.TempDir()
		s.Discover = discover.New(discover.Options{ClaudeDir: cfg.ClaudeHome, CodexHome: empty, PiSessions: empty, DshHome: empty, Store: s.st, Hub: s.hub, Procs: discover.ProcFS{Root: empty}, Logf: t.Logf})
		s.Folders = discover.DefaultFolders("/")
	})
	// A name of its own: the host's may be longer than an app's may be (CI's runners).
	if err := l.s.st.Keep(serverNameKey, "here-node"); err != nil {
		t.Fatal(err)
	}
	east, _, err := l.s.gate().CreateApp("east", linkAppType)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.s.gate().CreateApp("abc", linkAppType); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.s.gate().CreateApp(l.s.ownName(), "bot"); !errors.Is(err, gate.ErrNameTaken) {
		t.Fatalf("this node's own name taken by an app: %v", err)
	}
	west := "west"
	if _, err := l.s.gate().UpdateProfile(east.ID, gate.Profile{Name: &west}); err != nil {
		t.Fatal(err)
	}

	var ns []api.Node
	l.want(200, "socket", "GET", "/v1/internal/nodes", nil, &ns)
	if len(ns) != 3 || ns[0].ID != "" || ns[0].Kind != "self" || ns[0].Name != l.s.ownName() || !ns[0].Online {
		t.Fatalf("this node first: %+v", ns)
	}
	if ns[1].Name != "abc" || ns[2].Name != "west" || ns[2].ID != east.ID || ns[2].Kind != "link" || ns[2].Online || strings.Join(ns[2].Aliases, ",") != "east" {
		t.Fatalf("the links by name, the old one an alias: %+v", ns)
	}
	// The old name still finds it.
	if id, err := l.s.nodeRef("east"); err != nil || id != east.ID {
		t.Fatalf("east: %q %v", id, err)
	}
	for _, ref := range []string{"", "host", "主机", "本机", "local", "Iridium", l.s.ownName()} {
		if id, err := l.s.nodeRef(ref); err != nil || id != "" {
			t.Fatalf("%q is this node: %q %v", ref, id, err)
		}
	}

	var raw string
	for path, code := range map[string]string{
		"/v1/internal/sessions?node=nope":                         "no_such_node",
		"/v1/internal/usage?node=nope":                            "no_such_node",
		"/v1/internal/folders?path=" + url.QueryEscape("nope:/x"): "no_such_computer",
		"/v1/internal/folders?machine=nope&path=/x":               "no_such_computer",
	} {
		if got := l.do("socket", "GET", path, nil, &raw); got != 422 || !strings.Contains(raw, `"`+code+`"`) {
			t.Fatalf("%s: %d %s, want 422 %s", path, got, raw, code)
		}
	}
	// A node is a place too (docs/node.md "目标"): its files, not connected now.
	if got := l.do("socket", "GET", "/v1/internal/files?path="+url.QueryEscape("west:/x"), nil, &raw); got != 409 || !strings.Contains(raw, `"offline"`) {
		t.Fatalf("west's files: %d %s, want 409 offline", got, raw)
	}
	// host is this node's own place, as a prefix and as the deprecated machine=.
	for _, path := range []string{
		"/v1/internal/folders?machine=host&path=" + url.QueryEscape(l.work),
		"/v1/internal/files?machine=host&path=" + url.QueryEscape(l.work),
		"/v1/internal/folders?path=" + url.QueryEscape("host:"+l.work),
		"/v1/internal/files?path=" + url.QueryEscape("主机:"+l.work),
	} {
		l.want(200, "socket", "GET", path, nil, nil)
	}
	var all, here, far []api.Session
	l.want(200, "socket", "GET", "/v1/internal/sessions", nil, &all)
	l.want(200, "socket", "GET", "/v1/internal/sessions?node=host", nil, &here)
	l.want(200, "socket", "GET", "/v1/internal/sessions?node=west", nil, &far)
	if len(far) != 0 || len(here) != len(all) {
		t.Fatalf("sessions by node: all %d, here %d, west %d", len(all), len(here), len(far))
	}
}
