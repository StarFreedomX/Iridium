package server

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
)

// A fresh install has an owner from its first start: a login of ir_web named after the system
// account (none here: 所有者), whom this machine's ways in speak as; started again, the same.
func TestOwnerOnFreshInstall(t *testing.T) {
	t.Parallel()
	l := start(t)
	owner := l.s.ownerID()
	info, ok := l.s.gate().Find(owner)
	if owner == "" || !ok || info.Name != ownerName || l.s.st.Kept(ownerKey) != owner {
		t.Fatalf("the owner: %q %+v %v", owner, info, ok)
	}
	for _, as := range []string{"web", "socket"} {
		var me api.Me
		l.want(200, as, "GET", "/v1/internal/me", nil, &me)
		if !me.Owner || !me.Local || me.ID != owner || me.Login != owner || me.Name != ownerName {
			t.Errorf("me as %s: %+v", as, me)
		}
	}
	if err := l.s.ensureOwner(); err != nil || l.s.ownerID() != owner {
		t.Errorf("again: %q %v", l.s.ownerID(), err)
	}
	// Its login is not removed.
	l.want(409, "socket", "DELETE", "/v1/internal/apps/"+owner, nil, nil)
}

// The owner gives the mark to another login not a guest; no one else gives it, and a guest is
// not given it.
func TestOwnerHandedOver(t *testing.T) {
	t.Parallel()
	l := start(t)
	was := l.s.ownerID()
	kumo := l.addPanel("kumo")
	web := l.s.webToken
	if code := l.asLogin(web, kumo, "PUT", "/v1/internal/owner", api.SetOwnerLogin{Login: kumo}, nil); code != 403 {
		t.Errorf("one not the owner gives it: %d", code)
	}
	l.want(403, "agent", "PUT", "/v1/internal/owner", api.SetOwnerLogin{Login: kumo}, nil)
	l.want(422, "socket", "PUT", "/v1/internal/owner", api.SetOwnerLogin{Login: "nobody"}, nil)
	guest, err := l.s.gate().CreateWebLogin("guest")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.st.SetLoginGuest(guest.ID, true); err != nil {
		t.Fatal(err)
	}
	l.s.guestChanged(guest.ID)
	l.want(409, "socket", "PUT", "/v1/internal/owner", api.SetOwnerLogin{Login: guest.ID}, nil)

	var got api.SetOwnerLogin
	l.want(200, "socket", "PUT", "/v1/internal/owner", api.SetOwnerLogin{Login: kumo}, &got)
	if got.Login != kumo || l.s.ownerID() != kumo || l.s.st.Kept(ownerKey) != kumo {
		t.Fatalf("given: %+v, owner %q", got, l.s.ownerID())
	}
	var me api.Me
	if l.asLogin(web, kumo, "GET", "/v1/internal/me", nil, &me); !me.Owner {
		t.Errorf("the new owner: %+v", me)
	}
	if l.want(200, "socket", "GET", "/v1/internal/me", nil, &me); me.ID != kumo || !me.Local {
		t.Errorf("this machine speaks as the new owner: %+v", me)
	}
	me = api.Me{}
	if l.asLogin(web, was, "GET", "/v1/internal/me", nil, &me); me.Owner {
		t.Errorf("the one before: %+v", me)
	}
}

// An event in a channel is its doer's, never Iridium's (kumo, 2026-12-07); what this machine's
// owner says, the owner's login's.
func TestSystemAndOwnerAuthors(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "socket", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "first"})
	l.waitReply("socket", ch, "ok: first")
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude}, nil)
	l.waitSaid("web", ch, "event:", "加入了频道")
	ms, err := l.s.ch.Between(ch, 0, 1<<40, 100)
	if err != nil {
		t.Fatal(err)
	}
	var mine, system bool
	for _, m := range ms {
		switch {
		case m.Kind == channel.KindUser && m.Text == "first":
			mine = m.Author == l.s.ownerID()
		case m.Kind == channel.KindEvent:
			system = m.Author != api.SystemID && m.Author != "" && m.Name != ""
			if !system {
				t.Errorf("the join by %q: %+v", m.Author, m)
			}
		}
	}
	if !mine || !system {
		t.Errorf("authors: %+v", ms)
	}
}
