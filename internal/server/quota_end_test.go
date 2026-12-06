package server

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

// TestChannelCallWaitsForItsTurn's second half with the end of the quota turn held back: the
// next message is given as that turn is over, its end not yet told.
func TestQuotaTurnEndHeld(t *testing.T) {
	t.Parallel()
	var held atomic.Value
	held.Store("")
	var armed atomic.Bool
	at, hold := make(chan struct{}, 1), make(chan struct{})
	s, cfg, work := setupWith(t, func(o *session.Options) {
		o.OnEvent = func(id string, e agent.Event) {
			if _, end := e.(agent.TurnEnd); end && id == held.Load() && armed.CompareAndSwap(true, false) {
				at <- struct{}{}
				<-hold
			}
		}
	})
	l := serveLive(t, s, cfg, work, nil)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "first"})
	l.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude}, &ms)
	second := ms.Members[len(ms.Members)-1].Session
	l.idle(second)
	other := l.create(200, "web", api.NewSession{Cwd: l.work})
	l.want(200, "web", "POST", "/v1/internal/channels/"+other+"/members", api.NewMember{Session: second, On: channel.EveryoneOn}, nil)
	held.Store(second)
	armed.Store(true)
	if code, _ := l.send("web", other, api.Send{Text: "more of its own QUOTA"}); code != 200 {
		t.Fatalf("send: %d", code)
	}
	select {
	case <-at:
	case <-time.After(10 * time.Second):
		t.Fatal("no end")
	}
	code, r := l.send("web", ch, api.Send{Text: "@claude2 once it is back"})
	close(hold)
	if code != 200 {
		t.Fatalf("send: %d", code)
	}
	l.waitSaid("web", ch, " @claude2 ", fmt.Sprintf("ok: #%d: <at name=\"claude2\"/> once it is back", r.Seq))
	for _, m := range l.said("web", ch) {
		if strings.Contains(m, "hit your limit") || strings.Contains(m, "more of its own") {
			t.Errorf("another turn's reply said in the channel: %s", m)
		}
	}
}

// docs/inputs.md, timing 5: refused for its quota in a turn a login's call began, the agent is
// woken once it is back, and that turn's usage is that login's, as the call's was, never
// Iridium's own. Not parallel: it moves relay.QuotaMargin.
func TestQuotaBackCountedToCaller(t *testing.T) {
	was := relay.QuotaMargin
	relay.QuotaMargin = -2 * time.Hour // the fake's quota is back in an hour: at once
	t.Cleanup(func() { relay.QuotaMargin = was })
	s, cfg, work := setupWith(t, nil)
	l := serveLive(t, s, cfg, work, nil)
	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "first"})
	l.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude}, &ms)
	second := ms.Members[len(ms.Members)-1].Session
	l.idle(second)
	bot := l.newApp("bot")
	l.nameIn(ch, bot.App.ID)
	if code, _ := l.send(bot.Token, ch, api.Send{Text: "@claude2 build it QUOTA"}); code != 200 {
		t.Fatalf("send: %d", code)
	}
	// Woken: Iridium's words, its input sent as from the login that called it.
	var woken, called string
	for deadline := time.Now().Add(20 * time.Second); woken == "" || called == ""; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not woken: %q %q", woken, called)
		}
		ins, _ := l.s.st.Injections(second, 20)
		for _, in := range ins {
			switch {
			case strings.Contains(in.Record, "quota is back"):
				woken = in.Input
			case strings.Contains(in.Record, "QUOTA"):
				called = in.Input
			}
		}
	}
	wt, wl, _, ok := l.s.st.Source(woken)
	ct, cl, _, _ := l.s.st.Source(called)
	if !ok || wt != ct || wl != cl || ct != bot.App.ID || cl == "" {
		t.Fatalf("woken as from %q %q, called by %q %q", wt, wl, ct, cl)
	}
	// Both turns' usage: counted alike, to the app the login came by, not to Iridium.
	var rows []store.Usage
	for deadline := time.Now().Add(20 * time.Second); len(rows) < 2; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no usage of the woken turn: %+v", rows)
		}
		all, _ := l.s.st.UsageSince(0)
		rows = slices.DeleteFunc(all, func(u store.Usage) bool { return u.Session != second })
	}
	for _, u := range rows {
		if !strings.HasPrefix(u.Terminal, bot.App.ID) || u.Terminal != rows[0].Terminal || u.Via != rows[0].Via {
			t.Errorf("turns counted to %q (via %q) and %q (via %q), want the app %s's", u.Terminal, u.Via, rows[0].Terminal, rows[0].Via, bot.App.ID)
		}
	}
}
