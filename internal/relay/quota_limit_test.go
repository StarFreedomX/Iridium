package relay

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kumoSleeping/iridium/internal/ctx/ledger"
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
		g.r.WakeQuotaBacks(func(id, payer, via string, continuation bool) bool { return false })
		synctest.Wait()
		if len(g.ss.given("a")) != 0 || len(g.ss.given("p")) != 0 {
			t.Fatalf("nothing should wake when canWake=false: a=%+v p=%+v", g.ss.given("a"), g.ss.given("p"))
		}

		// #136.1 + #136.2: When Master relaxes the limit (canWake=true), ONLY "a" wakes (never "p"),
		// and "a" receives the original Member payer ("n1/member-1") instead of falling back to owner!
		delete(g.ss.fail, "a")
		var checkedPayer string
		g.r.WakeQuotaBacks(func(id, payer, via string, continuation bool) bool {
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
		g.channel("c1", 0, "a", "b")
		g.withFacts("a")
		g.withFacts("b")

		// Case 1: grace > 0% emits fixed reason "quota_grace" with reset timestamp.
		unlockAt := time.Now().Add(2 * time.Hour).UnixMilli()
		g.called("a", "t-cut", "c1", 1)
		g.notice("a", "t-cut", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("a", "t-cut", session.Notice{
			Kind:       session.NoticeQuota,
			Resets:     unlockAt,
			QuotaLimit: true,
			QuotaGrace: true,
			From:       "n1/member-1",
		})
		g.notice("a", "t-cut", session.Notice{Kind: session.NoticeTurnEnd})

		var notices []string
		for _, ev := range g.ev.since(0) {
			if ev.m.D.Event != nil && ev.m.D.Event.Type == "silent" && ev.m.D.Event.Member == "n1/agent:a" {
				notices = append(notices, ev.m.Text)
				if ev.m.D.Event.Reason != "quota_grace" || ev.m.D.Event.Resets != unlockAt {
					t.Fatalf("grace event = %+v, want reason=quota_grace resets=%d", ev.m.D.Event, unlockAt)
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

		// Case 2 (#150.2 + #150.3): grace == 0% emits fixed reason "quota_limit" with tier/cap and never mentions 任务宽限.
		cap5 := 5
		g.called("b", "t-nograce", "c1", 2)
		g.notice("b", "t-nograce", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("b", "t-nograce", session.Notice{
			Kind:       session.NoticeQuota,
			Resets:     unlockAt,
			QuotaLimit: true,
			QuotaGrace: false,
			QuotaTier:  "all",
			QuotaCap:   &cap5,
			From:       "n1/master-1",
		})
		g.notice("b", "t-nograce", session.Notice{Kind: session.NoticeTurnEnd})

		var noGrace []string
		for _, ev := range g.ev.since(0) {
			if ev.m.D.Event != nil && ev.m.D.Event.Type == "silent" && ev.m.D.Event.Member == "n1/agent:b" {
				noGrace = append(noGrace, ev.m.Text)
				if ev.m.D.Event.Reason != "quota_limit" || ev.m.D.Event.Tier != "all" || ev.m.D.Event.Limit == nil || *ev.m.D.Event.Limit != 5 || ev.m.D.Event.Resets != unlockAt {
					t.Fatalf("no-grace event = %+v, want reason=quota_limit tier=all limit=5 resets=%d", ev.m.D.Event, unlockAt)
				}
			}
		}
		if len(noGrace) != 1 || !strings.Contains(noGrace[0], "已达全部上限 5% · 回合已停止") || strings.Contains(noGrace[0], "任务宽限") {
			t.Fatalf("unexpected no-grace notice: %q", noGrace)
		}
	})
}

func TestQuotaAndLimitBackDeduplicatedInSameChannel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.channel("c1", 0, "a", "b")
		g.withFacts("a")
		g.withFacts("b")

		// #178 3-step repro:
		// 1. Agent "a" hits real provider quota exhaustion (3 days away).
		providerResets := time.Now().Add(72 * time.Hour).UnixMilli()
		g.called("a", "t-prov", "c1", 1)
		g.notice("a", "t-prov", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("a", "t-prov", session.Notice{Kind: session.NoticeQuota, Resets: providerResets})
		g.notice("a", "t-prov", session.Notice{Kind: session.NoticeTurnEnd, Failed: "You've hit your limit"})

		// 2. Another message arrives in c1 and is refused by a Master quota limit.
		limitResets := time.Now().Add(2 * time.Hour).UnixMilli()
		g.ss.fail["a"] = &session.QuotaLimitError{
			Window: "7 天", Tier: "basic", LimitPercent: 20, UsedPercent: 20,
			UnlockAt: limitResets, Text: "7 天 · 已达成员上限 20%",
		}
		seq := g.say("c1", "n1/member-1", "member-1", "@a 继续")
		if _, err := g.r.Deliver(t.Context(), Delivery{Channel: "c1", To: "a", Seq: seq, Said: "@a 继续", From: "n1/member-1"}); err != nil {
			t.Fatal(err)
		}

		// Must keep ONLY ONE back in c1, and it must remain the provider-exhausted wait (QuotaLimit=false).
		l, ok := g.r.ledger.SessionLedger("a")
		if !ok || l.Back == nil || l.Back.Next != nil {
			t.Fatalf("expected exactly 1 back in c1, got %+v", l.Back)
		}
		if l.Back.QuotaLimit || l.Back.At != providerResets {
			t.Fatalf("provider-exhausted wait must not be overwritten by quota-limit wait: got %+v", l.Back)
		}

		// 3. Master turns off / relaxes limits: "a" must NOT wake 3 days early.
		delete(g.ss.fail, "a")
		g.r.WakeQuotaBacks(func(id, payer, via string, continuation bool) bool { return true })
		synctest.Wait()
		if got := g.ss.given("a"); len(got) != 0 {
			t.Fatalf("provider-exhausted agent must NOT be woken by limit change, got %+v", got)
		}

		// Reverse direction: a quota-limit wait IS replaced cleanly by a real provider-exhausted wait (still only 1 entry).
		g.ss.fail["b"] = &session.QuotaLimitError{
			Window: "7 天", Tier: "basic", LimitPercent: 20, UsedPercent: 20,
			UnlockAt: limitResets, Text: "7 天 · 已达成员上限 20%",
		}
		seq2 := g.say("c1", "n1/member-1", "member-1", "@b 继续")
		if _, err := g.r.Deliver(t.Context(), Delivery{Channel: "c1", To: "b", Seq: seq2, Said: "@b 继续", From: "n1/member-1"}); err != nil {
			t.Fatal(err)
		}
		delete(g.ss.fail, "b")
		g.called("b", "t-prov2", "c1", 2)
		g.notice("b", "t-prov2", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("b", "t-prov2", session.Notice{Kind: session.NoticeQuota, Resets: providerResets})
		g.notice("b", "t-prov2", session.Notice{Kind: session.NoticeTurnEnd, Failed: "You've hit your limit"})
		lb, ok := g.r.ledger.SessionLedger("b")
		if !ok || lb.Back == nil || lb.Back.Next != nil || lb.Back.QuotaLimit || lb.Back.At != providerResets {
			t.Fatalf("expected single provider-exhausted back for b, got %+v", lb.Back)
		}
	})
}

func TestProviderExhaustedDeferredByQuotaLimitWakesWhenLimitCleared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.channel("c1", 0, "a")
		g.withFacts("a")

		// #208.1 3-step repro:
		// 1. Agent's 5h provider quota is genuinely exhausted (1h away).
		providerResets := time.Now().Add(time.Hour).UnixMilli()
		g.called("a", "t-prov5h", "c1", 1)
		g.notice("a", "t-prov5h", session.Notice{Kind: session.NoticeTurnStart})
		g.notice("a", "t-prov5h", session.Notice{Kind: session.NoticeQuota, Resets: providerResets})
		g.notice("a", "t-prov5h", session.Notice{Kind: session.NoticeTurnEnd, Failed: "You've hit your limit"})

		// 2. When 5h quota comes back 1h later, the retry is blocked by a Master weekly limit (~3 days away).
		weeklyUnlock := time.Now().Add(72 * time.Hour).UnixMilli()
		g.ss.fail["a"] = &session.QuotaLimitError{
			Window: "7 天", Tier: "all", LimitPercent: 40, UsedPercent: 45,
			UnlockAt: weeklyUnlock, Text: "7 天 · 已达全部上限 40%",
		}
		time.Sleep(time.Hour + QuotaMargin + time.Second)
		synctest.Wait()

		l, ok := g.r.ledger.SessionLedger("a")
		if !ok || l.Back == nil {
			t.Fatalf("expected deferred back after weekly limit block, got %+v", l)
		}
		if !l.Back.QuotaLimit || l.Back.At != weeklyUnlock {
			t.Fatalf("deferred wait must be marked QuotaLimit=true with At=%d, got %+v", weeklyUnlock, l.Back)
		}

		// 3. Master turns off / relaxes the weekly limit -> agent must wake IMMEDIATELY (not wait 3 days).
		delete(g.ss.fail, "a")
		g.r.WakeQuotaBacks(func(id, payer, via string, continuation bool) bool { return id == "a" })
		synctest.Wait()
		if got := g.ss.given("a"); len(got) != 1 {
			t.Fatalf("expected agent to wake immediately once limit cleared, got %d deliveries: %+v", len(got), got)
		}
	})
}

func runContinuationQuotaLimitCase(
	t *testing.T,
	setup func(g *rig),
	makeBack func(seq int64, resume string) *ledger.Back,
	wantText string,
	assertPreserved func(t *testing.T, b *ledger.Back),
) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.channel("c1", 0, "a")
		g.withFacts("a")
		if setup != nil {
			setup(g)
		}
		seq := g.say("c1", "n1/member-1", "member-1", "@a 继续完成这个任务")

		// Part 1: Within task grace -> SendAs is called with call.Continuation == true and succeeds.
		if err := g.r.ledger.PutSessionLedger("a", ledger.Session{
			Back: makeBack(seq, "resume-ok"),
		}); err != nil {
			t.Fatal(err)
		}
		g.r.WaitBacks()
		synctest.Wait()
		got := g.ss.given("a")
		if len(got) != 1 {
			t.Fatalf("within-grace continuation: expected 1 delivery, got %d", len(got))
		}
		if !got[0].call.Continuation {
			t.Fatalf("within-grace continuation must set call.Continuation=true, got %+v", got[0].call)
		}
		if wantText != "" && !strings.Contains(got[0].text, wantText) {
			t.Fatalf("expected continuation text to contain %q, got %q", wantText, got[0].text)
		}

		// Part 2: Grace exhausted -> 1 channel notice, deferred to UnlockAt, ZERO 2s retry loop over 70h,
		// then immediate delivery when Master relaxes limits via WakeQuotaBacks.
		unlockAt := time.Now().Add(71 * time.Hour).UnixMilli()
		noticeText := "7 天 · 已达任务宽限，23:09 UTC 恢复"
		var attempts atomic.Int32
		var blocked atomic.Bool
		blocked.Store(true)
		g.ss.sendHook = func(_ context.Context, id string) error {
			if id != "a" {
				return nil
			}
			attempts.Add(1)
			if blocked.Load() {
				return &session.QuotaLimitError{
					Window:           "7 天",
					Tier:             "all",
					LimitPercent:     40,
					UsedPercent:      45,
					OverdraftPercent: 5,
					GraceExhausted:   true,
					UnlockAt:         unlockAt,
					Text:             noticeText,
				}
			}
			return nil
		}

		beforeEv := len(g.ev.since(0))
		if err := g.r.ledger.PutSessionLedger("a", ledger.Session{
			Back: makeBack(seq, "resume-blocked"),
		}); err != nil {
			t.Fatal(err)
		}
		g.r.WaitBacks()
		synctest.Wait()

		if n := attempts.Load(); n != 1 {
			t.Fatalf("expected exactly 1 attempt on initial refusal, got %d", n)
		}
		countNotices := func() int {
			n := 0
			for _, ev := range g.ev.since(beforeEv) {
				if ev.what == "failed" && ev.m.Text == noticeText {
					n++
				}
			}
			return n
		}
		if n := countNotices(); n != 1 {
			t.Fatalf("expected 1 channel notice on grace-exhausted refusal, got %d (events=%+v)", n, g.ev.since(beforeEv))
		}
		l, ok := g.r.ledger.SessionLedger("a")
		if !ok || l.Back == nil {
			t.Fatalf("expected deferred back in ledger, got %+v", l.Back)
		}
		if !l.Back.QuotaLimit || l.Back.At != unlockAt {
			t.Fatalf("expected QuotaLimit=true and At=%d, got %+v", unlockAt, l.Back)
		}
		assertPreserved(t, l.Back)

		// Advance 70 hours: must NOT spin in a 2-second retry loop.
		time.Sleep(70 * time.Hour)
		synctest.Wait()
		if n := attempts.Load(); n != 1 {
			t.Fatalf("deferred continuation must NOT retry every 2s over 70h: got %d attempts", n)
		}
		if n := countNotices(); n != 1 {
			t.Fatalf("deferred continuation must not repeat notices over 70h: got %d notices", n)
		}

		// Master relaxes/disables limits -> WakeQuotaBacks wakes the continuation immediately.
		blocked.Store(false)
		sawContinuationFlag := false
		g.r.WakeQuotaBacks(func(id, payer, via string, continuation bool) bool {
			if id == "a" {
				sawContinuationFlag = continuation
				return true
			}
			return false
		})
		synctest.Wait()

		if !sawContinuationFlag {
			t.Fatalf("WakeQuotaBacks must pass continuation=true for deferred task continuations")
		}
		if n := attempts.Load(); n != 2 {
			t.Fatalf("expected immediate retry on WakeQuotaBacks (attempts=2), got %d", n)
		}
		got = g.ss.given("a")
		if len(got) != 2 || !got[1].call.Continuation {
			t.Fatalf("expected second delivery with Continuation=true, got %+v", got)
		}
		if l, ok := g.r.ledger.SessionLedger("a"); ok && l.Back != nil {
			t.Fatalf("expected back cleared after resumed delivery, got %+v", l.Back)
		}
	})
}

func TestQuotaLimitRestartContinuation(t *testing.T) {
	runContinuationQuotaLimitCase(
		t,
		nil,
		func(seq int64, resume string) *ledger.Back {
			return &ledger.Back{
				Channel:     "c1",
				Seq:         seq,
				Input:       "in-restart",
				Turn:        "t-restart",
				Restart:     true,
				ResumeInput: resume,
			}
		},
		"",
		func(t *testing.T, b *ledger.Back) {
			if !b.Restart {
				t.Fatalf("expected Restart=true preserved on deferred back, got %+v", b)
			}
		},
	)
}

func TestQuotaLimitApprovalContinuation(t *testing.T) {
	runContinuationQuotaLimitCase(
		t,
		func(g *rig) {
			g.r.GrantEvent = func(string, string, string) string { return "approval-granted-event" }
			g.r.MayResumeGrant = func(string, ledger.Back) (bool, bool) { return true, false }
			g.r.GrantCanResume = func(string, string, string, string) bool { return true }
		},
		func(seq int64, resume string) *ledger.Back {
			return &ledger.Back{
				Channel:      "c1",
				Seq:          seq,
				Input:        "in-grant",
				Turn:         "t-grant",
				Grant:        "grant-1",
				GrantOutcome: "allowed",
				ResumeInput:  resume,
			}
		},
		"approval-granted-event",
		func(t *testing.T, b *ledger.Back) {
			if b.Grant != "grant-1" || b.GrantOutcome != "allowed" {
				t.Fatalf("expected Grant fields preserved on deferred back, got %+v", b)
			}
		},
	)
}

func TestQuotaLimitTerminalContinuation(t *testing.T) {
	runContinuationQuotaLimitCase(
		t,
		func(g *rig) {
			g.r.TermEvent = func([]string, string, bool) string { return "terminal-exited-event" }
			g.r.CheckTerminal = func(string, ledger.Back) TerminalState { return TerminalExited }
		},
		func(seq int64, resume string) *ledger.Back {
			return &ledger.Back{
				Channel:      "c1",
				Seq:          seq,
				Input:        "in-term",
				Turn:         "t-term",
				Terminal:     "term-1234",
				GrantOutcome: "exited",
				ResumeInput:  resume,
			}
		},
		"terminal-exited-event",
		func(t *testing.T, b *ledger.Back) {
			if b.Terminal != "term-1234" || b.GrantOutcome != "exited" {
				t.Fatalf("expected Terminal fields preserved on deferred back, got %+v", b)
			}
		},
	)
}
