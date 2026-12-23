package desktop

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// What a phone's page is told of each Iridium: what its page said and what its side has, nothing of
// one logged out of, no count of one silenced.
func TestMarks(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	const a, b, out, silent = "https://a.example", "https://b.example", "https://out.example", "https://silent.example"
	c := Config{Servers: []Server{{URL: a, LoggedIn: true}, {URL: b, LoggedIn: true}, {URL: out}, {URL: silent, LoggedIn: true, ApprovalReminder: "silent"}}}
	u := &ui{shows: map[string]string{"w1": a, "w2": out}, lamps: map[string]railLamps{a: {Running: true, Asks: 1, Unread: true}, b: {Asks: 9}, out: {Asks: 2}}}
	badge := func(running bool, n int) sideAt {
		return sideAt{Up: true, Side: api.Side{Badge: &api.SideBadge{Running: running, Approvals: n}}}
	}
	u.side.sides = map[string]sideAt{a: badge(false, 3), b: badge(true, 2), silent: badge(true, 4)}
	want := map[string]railLamps{a: {Running: true, Asks: 3}, b: {Running: true, Asks: 2}, out: {}, silent: {Running: true}}
	got := u.marks(c)
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %+v, want %+v", k, got[k], w)
		}
	}
	for _, s := range u.hello(c, a)["servers"].([]map[string]any) {
		w := want[s["url"].(string)]
		if s["asks"] != w.Asks || s["running"] != w.Running {
			t.Errorf("hello of %v: %v %v", s["url"], s["asks"], s["running"])
		}
	}
}

func TestDownloadName(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.example/v1/f?ref=1#%E5%9B%BE%20a.png": "图 a.png",
		"https://a.example/v1/f#..%2F..%2Fapp.json":      "app.json",
		"https://a.example/v1/log.txt#":                  "log.txt",
		"https://a.example/#":                            "download",
	} {
		link, name := downloadName(in)
		if name != want || strings.Contains(link, "#") {
			t.Errorf("%s: %q %q, want %q", in, link, name, want)
		}
	}
}

func TestAtFirst(t *testing.T) {
	for in, want := range map[string]bool{
		"https://a.example/": true, "https://a.example/?theme=dark#/": true,
		"https://a.example/#/s/x": false, "https://a.example/#/settings": false, "https://a.example/_ir/join": false,
	} {
		if atFirst(in) != want {
			t.Errorf("atFirst(%s) = %v", in, !want)
		}
	}
}

func TestCookiesOf(t *testing.T) {
	got := cookiesOf("__Host-ir=abc=; x=1")
	if len(got) != 2 || got[0].Name != "__Host-ir" || got[0].Value != "abc=" || got[1].Name != "x" {
		t.Fatalf("%+v", got)
	}
	if cookiesOf("") != nil {
		t.Fatal("cookies of none")
	}
}

// The app is kept running out of sight only while something is to notify of.
func TestNotifies(t *testing.T) {
	in := func(approvals, mentions string) Server {
		return Server{URL: "https://a", LoggedIn: true, ApprovalReminder: approvals, MentionReminder: mentions}
	}
	for _, c := range []struct {
		c    Config
		want bool
	}{
		{Config{}, false},
		{Config{Servers: []Server{{URL: "https://a"}}}, false},
		{Config{Servers: []Server{in("", "")}}, true},
		{Config{Servers: []Server{in("silent", "notification")}}, true},
		{Config{Servers: []Server{in("silent", "badge")}}, false},
		{Config{Servers: []Server{in("", "")}, DoNotDisturb: true}, false},
	} {
		if got := c.c.notifies(); got != c.want {
			t.Errorf("%+v: %v", c.c, got)
		}
	}
}
