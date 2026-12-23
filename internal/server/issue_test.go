package server

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

// 签发 for a login already here (kumo, 2026-12-22): the Master's by hand, for a person who lost
// their account, and this machine's own ir's. Nobody issues for itself, the Master neither; no
// other admin, guest or agent issues for anyone.
func TestIssueForLogin(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	join := func(name string) *browser {
		var inv api.Invite
		l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: name, Bash: name != "pad"}, &inv)
		return enter(l, inv.URL)
	}
	kumo, admin, pad := join("kumo"), join("admin"), join("pad")
	l.grantAdmin(kumo)
	l.grantAdmin(admin)
	var me api.Me
	kumo.do("GET", "/v1/internal/me", nil, &me)
	l.want(200, "socket", "PUT", "/v1/internal/machines/host/master", api.SetMaster{Who: me.ID}, nil)

	for _, c := range []struct {
		who  string
		b    *browser
		to   string
		want int
	}{
		{"a guest", pad, "pad", 403},
		{"a guest", pad, "admin", 403},
		{"a guest", pad, "nosuch", 403},
		{"an admin", admin, "admin", 403},
		{"an admin", admin, "pad", 403},
		{"an admin", admin, "kumo", 403},
		{"the Master", kumo, "kumo", 403},
		{"the Master", kumo, "nosuch", 422},
	} {
		if code := c.b.do("POST", "/v1/internal/invites", api.NewInvite{Login: c.to}, nil); code != c.want {
			t.Errorf("%s issues for %s: %d, want %d", c.who, c.to, code, c.want)
		}
	}
	for _, to := range []string{"pad", "admin", "kumo"} {
		if code := l.do("agent", "POST", "/v1/internal/invites", api.NewInvite{Login: to}, nil); code != 403 {
			t.Errorf("an agent issues for %s: %d", to, code)
		}
	}

	// What opens the link is logged in as that person, once.
	opens := func(url, name string) {
		t.Helper()
		var me api.Me
		if n := enter(l, url); n.do("GET", "/v1/internal/me", nil, &me) != 200 || me.Name != name {
			t.Fatalf("the device let in as %s: %+v", name, me)
		}
		var devs api.Devices
		if l.want(200, "socket", "GET", "/v1/internal/apps/"+l.s.self+"/logins/"+name+"/devices", nil, &devs); len(devs.Links) != 0 {
			t.Fatalf("a used link still waits: %+v", devs.Links)
		}
	}
	for _, to := range []string{"pad", "admin"} {
		var got api.Invite
		if code := kumo.do("POST", "/v1/internal/invites", api.NewInvite{Login: to}, &got); code != 200 || got.URL == "" || got.Name != to {
			t.Fatalf("the Master issues for %s: %d %+v", to, code, got)
		}
		opens(got.URL, to)
	}
	// ir login link <login>, in this machine's terminal: the Master's own way back.
	var got api.Invite
	l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{Login: "kumo"}, &got)
	opens(got.URL, "kumo")
}
