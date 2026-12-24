package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// asLogin sends a request with an app's TOKEN as its login (Satori-User-ID): the status, and the
// body into out.
func (l *live) asLogin(token, login, method, path string, body, out any) int {
	l.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, l.base+path, r)
	req.Header.Set("Authorization", "Bearer "+token)
	if login != "" {
		req.Header.Set(HeaderLogin, login)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		l.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if out != nil {
		json.Unmarshal(raw, out)
	}
	return resp.StatusCode
}

// Who approves (decision 15): the local entry or an admin in person. Never an
// agent's ir, an app, or a guest.
func TestApprovers(t *testing.T) {
	t.Parallel()
	l := start(t)
	owner := l.addPanel("owner")
	kept, err := l.s.gate().CreateWebLogin("kept")
	if err != nil {
		t.Fatal(err)
	}
	l.s.joined(webapp.Joined{Endpoint: kept, Perms: []byte(`{"_perms":{"agents":["*"],"scope":["pc:/work"]}}`)})
	guest, err := l.s.gate().CreateWebLogin("guest")
	if err != nil {
		t.Fatal(err)
	}
	l.s.joined(webapp.Joined{Endpoint: guest, Perms: []byte(`{"bash":true}`)})
	user, err := l.s.gate().CreateWebLogin("user")
	if err != nil {
		t.Fatal(err)
	}
	l.s.joined(webapp.Joined{Endpoint: user, Perms: []byte(`{"all":true}`)})
	web := func(id string) caller { return caller{Identity: l.s.webWho(id, id)} }
	for name, c := range map[string]struct {
		c    caller
		want bool
	}{
		"host's ir":    {caller{Identity: localIdentity, socket: true}, true},
		"host's page":  {caller{Identity: localIdentity}, true},
		"agent":        {caller{Identity: localIdentity, socket: true, agent: true}, false},
		"agent in web": {caller{Identity: web(owner).Identity, socket: true, agent: true, session: "s"}, false},
		"owner":        {web(owner), true},
		"kept":         {web(kept.ID), false},
		"bash alone":   {web(guest.ID), false}, // Bash without 管理成员 manages nothing (kumo #810)
		"user only":    {web(user.ID), false},
		"app":          {caller{Identity: gate.Identity{App: "app0000000000000", Name: "bot"}}, false},
	} {
		if got := l.s.panel(c.c); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	// Over HTTP: an agent and an app are refused with a code; the host's ir lists them.
	app := l.newBot("bot")
	var e api.Error
	if l.want(403, "agent", "POST", "/v1/internal/needs/x", api.NeedAnswer{}, &e); e.Code != "no_permission" {
		t.Fatalf("an agent: %+v", e)
	}
	// An app sees only the asks of sessions it may use (none here), never the applications.
	var ns api.Needs
	if l.want(200, app.Token, "GET", "/v1/internal/needs", nil, &ns); len(ns.Pending) != 0 {
		t.Fatalf("an app's needs: %+v", ns)
	}
	l.want(403, "agent", "GET", "/v1/internal/needs", nil, nil)
	l.want(403, app.Token, "DELETE", "/v1/internal/apps/bot", nil, nil)
	l.want(403, "agent", "DELETE", "/v1/internal/apps/bot", nil, nil)
	if l.want(422, "socket", "POST", "/v1/internal/needs/x", api.NeedAnswer{}, &e); e.Code != "no_such_need" {
		t.Fatalf("no such need: %+v", e)
	}
}
