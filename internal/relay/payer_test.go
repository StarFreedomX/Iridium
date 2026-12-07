package relay

import (
	"context"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

// say has author say text in ch (a person's words, or Iridium's note): its number.
func (g *rig) say(ch, author, kind, text string) int64 {
	g.t.Helper()
	m, _, err := g.log.Say(channel.Message{ChannelMessage: store.ChannelMessage{Channel: ch, Author: author, Kind: kind, Text: text}})
	if err != nil {
		g.t.Fatal(err)
	}
	return m.Seq
}

// A turn Iridium begins (a greeting, a wake-up) is counted to a person (kumo, 2026-12-07): the
// newest person's message it is given, else the one it is for (who invited it), else its opener,
// else no one: Iridium's own row (system), never an owner (kumo, 2026-12-07: there is none). This
// machine's own way in as no one is no one. Its words stay Iridium's.
func TestIridiumTurnsPaidByPerson(t *testing.T) {
	g := newRig(t)
	g.channel("c1", 0, "a")
	g.say("c1", "kumo", channel.KindUser, "hi")
	g.say("c1", "mapo", channel.KindUser, "make it")
	seq := g.say("c1", api.SystemID, channel.KindEvent, "kumo 邀请了 a")
	kumo := gate.Identity{App: gate.WebApp, Login: "kumo"}
	greet := func(origin *gate.Identity) session.Call {
		t.Helper()
		n := len(g.ss.given("a"))
		if _, err := g.r.Deliver(context.Background(), Delivery{Channel: "c1", To: "a", Seq: seq, Said: "hello?", From: session.From(api.SystemID, ""), Origin: origin}); err != nil {
			t.Fatal(err)
		}
		got := g.ss.given("a")
		if len(got) != n+1 {
			t.Fatalf("given: %+v", got)
		}
		return got[n].call
	}
	// The greeting of an agent kumo invited, given mapo's words it had not seen: mapo's.
	if c := greet(&kumo); c.Who != "mapo" || c.From != api.SystemID {
		t.Errorf("greeting with a person's words: %+v", c)
	}
	// Nothing unseen: the one who invited it.
	if c := greet(&kumo); c.Who != "kumo" {
		t.Errorf("greeting with none: %+v", c)
	}
	// A cron's wake-up, none unseen and no one it is for: its opener, else Iridium's own.
	g.h.openers = map[string]gate.Identity{"a": {App: gate.WebApp, Login: "opener"}}
	if c := greet(nil); c.Who != "opener" {
		t.Errorf("a wake-up with none: %+v", c)
	}
	g.h.openers = nil
	if c := greet(nil); c.Who != api.SystemID {
		t.Errorf("a wake-up, no opener: %+v", c)
	}
	// For this machine's own way in as no one, opened by it too: Iridium's own.
	host := gate.HostIdentity
	g.h.openers = map[string]gate.Identity{"a": host}
	if c := greet(&host); c.Who != api.SystemID {
		t.Errorf("for the host, opened by it: %+v", c)
	}
}

// Its quota back, an agent goes on counted as the turn it goes on with was: who sent it, or,
// one of Iridium's own, whom that one was counted to; none known, its opener.
func TestQuotaBackPaid(t *testing.T) {
	was := QuotaMargin
	QuotaMargin = 0
	t.Cleanup(func() { QuotaMargin = was })
	refused := func(in *store.Input, opener string) session.Call {
		t.Helper()
		g := newRig(t)
		g.channel("c1", 0, "a")
		g.withFacts("a")
		if opener != "" {
			g.h.openers = map[string]gate.Identity{"a": {App: gate.WebApp, Login: opener}}
		}
		g.called("a", "t1", "c1", 1)
		if in != nil {
			in.ID, in.Session, in.State = g.rt.Open("a")[0].Input, "a", "sent"
			if err := g.st.AddInput(*in); err != nil {
				t.Fatal(err)
			}
		}
		g.notice("a", "t1", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("a", "t1", session.Notice{Kind: session.NoticeQuota, Resets: time.Now().Add(50 * time.Millisecond).UnixMilli()})
		g.notice("a", "t1", session.Notice{Kind: session.NoticeTurnEnd, Failed: "You've hit your limit"})
		g.wait("woken", func() bool { return len(g.ss.given("a")) > 0 })
		return g.ss.given("a")[0].call
	}
	if c := refused(&store.Input{Terminal: api.SystemID, Text: "hello?", Payer: "mapo"}, "opener"); c.Who != "mapo" || c.From != FromIridium {
		t.Errorf("going on with a greeting: %+v", c)
	}
	if c := refused(&store.Input{Terminal: "kumo", Text: "make it"}, "opener"); c.From != "kumo" {
		t.Errorf("going on with a person's: %+v", c)
	}
	if c := refused(nil, "opener"); c.Who != "opener" || c.From != FromIridium {
		t.Errorf("going on, none known: %+v", c)
	}
	if c := refused(nil, ""); c.Who != api.SystemID {
		t.Errorf("going on, no opener: %+v", c)
	}
}
