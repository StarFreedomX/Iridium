package relay

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/session"
)

func TestDeliverQuotaLimitPreservesPayerAndWakesSelectively(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.channel("c1", 0, "a", "p")
		g.withFacts("a")
		g.withFacts("p")

		// Session "p" hit real provider quota exhaustion (3 days away, QuotaLimit=false).
		providerResets := time.Now().Add(72 * time.Hour).UnixMilli()
		g.called("p", "tp1", "c1", 1)
		g.notice("p", "tp1", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("p", "tp1", session.Notice{Kind: session.NoticeQuota, Resets: providerResets})
		g.notice("p", "tp1", session.Notice{Kind: session.NoticeTurnEnd, Failed: "You've hit your limit"})

		// Session "a" is called by another agent on behalf of a Member ("n1/member-1") and held by a Master quota limit.
		unlockAt := time.Now().Add(time.Hour).UnixMilli()
		g.ss.fail["a"] = &session.QuotaLimitError{
			Window:       "7 天",
			Tier:         "basic",
			LimitPercent: 20,
			UsedPercent:  20,
			UnlockAt:     unlockAt,
			Text:         "7 天 · 已达成员上限 20%，23:09 UTC 恢复",
		}
		memberOrigin := gate.Identity{Self: "n1", App: "n1", Login: "member-1", Name: "member-1"}
		seq := g.say("c1", "n1/agent:delegator", "delegator", "@a 请继续处理任务")
		_, err := g.r.Deliver(t.Context(), Delivery{
			Channel: "c1",
			To:      "a",
			Seq:     seq,
			Said:    "@a 请继续处理任务",
			From:    "n1/agent:delegator",
			Origin:  &memberOrigin,
		})
		if err != nil {
			t.Fatalf("Deliver on QuotaLimitError should not fail channel send, got err=%v", err)
		}

		// Verify channel notice posted and ledger.Back tagged QuotaLimit=true with original Member payer.
		foundNotice := false
		for _, ev := range g.ev.since(0) {
			if ev.m.Text == "7 天 · 已达成员上限 20%，23:09 UTC 恢复" {
				foundNotice = true
			}
		}
		if !foundNotice {
			t.Fatalf("expected channel quota limit notice, got %+v", g.ev.since(0))
		}
		la, ok := g.r.ledger.SessionLedger("a")
		if !ok || la.Back == nil || !la.Back.QuotaLimit || la.Back.Payer != "n1/member-1" || la.Back.At != unlockAt {
			t.Fatalf("expected QuotaLimit Back with Payer=node/member-1, got %+v", la.Back)
		}

		// #136.1: When Master lowers a limit (canWake=false), NEITHER "a" nor provider-exhausted "p" wakes.
		g.r.WakeQuotaBacks(func(id, payer, via string) bool { return false })
		synctest.Wait()
		if len(g.ss.given("a")) != 0 || len(g.ss.given("p")) != 0 {
			t.Fatalf("nothing should wake when canWake=false: a=%+v p=%+v", g.ss.given("a"), g.ss.given("p"))
		}

		// #136.1 + #136.2: When Master relaxes the limit (canWake=true), ONLY "a" wakes (never "p"),
		// and "a" receives the original Member payer ("n1/member-1") instead of falling back to owner!
		delete(g.ss.fail, "a")
		var checkedPayer string
		g.r.WakeQuotaBacks(func(id, payer, via string) bool {
			if id == "a" {
				checkedPayer = payer
				return true
			}
			return true
		})
		synctest.Wait()
		if checkedPayer != "n1/member-1" {
			t.Fatalf("WakeQuotaBacks checked payer = %q, want node/member-1", checkedPayer)
		}
		if gotP := g.ss.given("p"); len(gotP) != 0 {
			t.Fatalf("provider-exhausted session p must NEVER be woken by WakeQuotaBacks, got %+v", gotP)
		}
		gotA := g.ss.given("a")
		if len(gotA) != 1 {
			t.Fatalf("expected session a woken once, got %+v", gotA)
		}
		if gotA[0].call.Who != "n1/member-1" {
			t.Fatalf("resumed turn lost original payer: call.Who = %q, want node/member-1", gotA[0].call.Who)
		}
	})
}

func TestHardCutSingleUnifiedNotice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.channel("c1", 0, "a")
		g.withFacts("a")

		unlockAt := time.Now().Add(2 * time.Hour).UnixMilli()
		g.called("a", "t-cut", "c1", 1)
		g.notice("a", "t-cut", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("a", "t-cut", session.Notice{
			Kind:       session.NoticeQuota,
			Resets:     unlockAt,
			QuotaLimit: true,
			From:       "n1/member-1",
			Text:       "已达任务宽限 · 回合已停止",
		})
		g.notice("a", "t-cut", session.Notice{Kind: session.NoticeTurnEnd})

		var notices []string
		for _, ev := range g.ev.since(0) {
			if ev.m.D.Event != nil && ev.m.D.Event.Type == "silent" {
				notices = append(notices, ev.m.Text)
				if ev.m.D.Event.Resets != unlockAt {
					t.Fatalf("event resets = %d, want %d", ev.m.D.Event.Resets, unlockAt)
				}
			}
		}
		if len(notices) != 1 {
			t.Fatalf("expected exactly 1 unified hard-cut notice, got %d: %q", len(notices), notices)
		}
		if !strings.Contains(notices[0], "已达任务宽限 · 回合已停止") || !strings.Contains(notices[0], "恢复") {
			t.Fatalf("unexpected hard-cut notice: %q", notices[0])
		}
		if strings.Contains(notices[0], "额度用完") || strings.Contains(notices[0], "超支") {
			t.Fatalf("hard-cut notice must not say 额度用完 or 超支: %q", notices[0])
		}
		l, ok := g.r.ledger.SessionLedger("a")
		if !ok || l.Back == nil || !l.Back.QuotaLimit || l.Back.Payer != "n1/member-1" {
			t.Fatalf("expected QuotaLimit continuation with original payer, got %+v", l.Back)
		}
	})
}
