package server

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

func intPtr(v int) *int { return &v }

func TestQuotaLimitLinearPreReleaseAndUnlock(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	end := now.Add(7 * 24 * time.Hour)
	w := api.QuotaWindow{Group: "weekly", Percent: 0, ResetsAt: end.UnixMilli()}
	rule := config.QuotaLimit{
		Agent: "claude",
		Group: "weekly",
		Mode:  "linear",
		Caps:  config.QuotaCaps{All: intPtr(40)},
	}

	// Right after weekly reset (0% elapsed): 1-day pre-release gives ~5.7% cap, so Master at 0% is NOT blocked.
	res := evalWindowLimit(rule, w, now, "master", 0, 0, nil)
	if res.state == nil || res.breached || res.state.Phase != "ok" {
		t.Fatalf("at reset with 0%% used, expected ok, got breached=%v state=%+v", res.breached, res.state)
	}
	wantStartCap := math.Round((40.0/7.0)*10) / 10
	if res.state.LimitPercent == nil || *res.state.LimitPercent != wantStartCap {
		t.Fatalf("at reset limit = %v, want %v", res.state.LimitPercent, wantStartCap)
	}

	// At day 6 of 7: progress reaches 100%, full 40% cap available.
	day6 := now.Add(6 * 24 * time.Hour)
	res6 := evalWindowLimit(rule, w, day6, "master", 0, 0, nil)
	if res6.state == nil || res6.state.LimitPercent == nil || *res6.state.LimitPercent != 40 {
		t.Fatalf("at day 6 limit = %+v, want 40", res6.state)
	}

	// At reset with 6% used (above 5.71%): blocked briefly until linear curve crosses 6%.
	w6 := w
	w6.Percent = 6
	resB := evalWindowLimit(rule, w6, now, "master", 0, 0, nil)
	if !resB.breached || resB.unlockAt <= now.UnixMilli() || resB.unlockAt >= end.UnixMilli() {
		t.Fatalf("expected early linear unlock before reset, got breached=%v unlockAt=%d now=%d end=%d",
			resB.breached, resB.unlockAt, now.UnixMilli(), end.UnixMilli())
	}

	// Dual breach: basic unlocks earlier (linear 10% used / 40% cap), all unlocks at reset (exceeded full cap).
	// Latest unlockAt must win.
	ruleDual := config.QuotaLimit{
		Agent: "claude",
		Group: "weekly",
		Mode:  "linear",
		Caps:  config.QuotaCaps{Basic: intPtr(40), All: intPtr(50)},
	}
	wDual := api.QuotaWindow{Group: "weekly", Percent: 55, ResetsAt: end.UnixMilli()}
	resDual := evalWindowLimit(ruleDual, wDual, now, "basic", 10, 0, nil)
	if !resDual.breached || resDual.unlockAt != end.UnixMilli() {
		t.Fatalf("dual breach must report latest unlock (%d), got %d (state=%+v)", end.UnixMilli(), resDual.unlockAt, resDual.state)
	}
	if resDual.state.ReasonTier != "all" {
		t.Fatalf("dual breach reason tier = %q, want all", resDual.state.ReasonTier)
	}
}

func TestQuotaLimitVeilAndRealLimit(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	end := now.Add(3 * 24 * time.Hour)
	rule := config.QuotaLimit{
		Agent:            "claude",
		Group:            "weekly",
		Mode:             "step",
		OverdraftPercent: 5,
		Caps:             config.QuotaCaps{Basic: intPtr(20)},
	}
	// Master used 40%, Member used 0%: bar is at 40%, Member still has 20% headroom -> veil starts at 60%,
	// while real LimitPercent stays 20% (never 60%).
	w := api.QuotaWindow{Group: "weekly", Percent: 40, ResetsAt: end.UnixMilli()}
	res := evalWindowLimit(rule, w, now, "basic", 0, 0, nil)
	if res.breached || res.state == nil {
		t.Fatalf("expected ok state, got breached=%v state=%+v", res.breached, res.state)
	}
	if res.state.VeilPercent != 60 {
		t.Fatalf("VeilPercent = %v, want 60", res.state.VeilPercent)
	}
	if res.state.LimitPercent == nil || *res.state.LimitPercent != 20 {
		t.Fatalf("LimitPercent = %v, want real cap 20 (not veil 60)", res.state.LimitPercent)
	}
	if res.state.UsedPercent != 0 {
		t.Fatalf("UsedPercent = %v, want 0", res.state.UsedPercent)
	}

	// Master has no cap when only Basic is set -> Limit is nil.
	resM := evalWindowLimit(rule, w, now, "master", 0, 0, nil)
	if resM.state != nil {
		t.Fatalf("master should have nil limit when caps.all is unset, got %+v", resM.state)
	}

	// Member uses 22% (2% over 20% cap) with total 62% during running turn -> overdraft phase!
	wOver := api.QuotaWindow{Group: "weekly", Percent: 62, ResetsAt: end.UnixMilli()}
	resOver := evalWindowLimit(rule, wOver, now, "basic", 22, 0, &sessionOverdraft{overPercent: 2})
	if !resOver.breached || resOver.hardCut || resOver.state.Phase != "overdraft" || resOver.state.OverPercent != 2 {
		t.Fatalf("expected overdraft +2%%, got hardCut=%v state=%+v", resOver.hardCut, resOver.state)
	}
	if resOver.state.VeilPercent != 60 {
		t.Fatalf("overdraft VeilPercent = %v, want 60 (bar 62%% visibly 2%% into veil)", resOver.state.VeilPercent)
	}

	// Member reaches 25% (limit 20% + grace 5%) -> hardCut!
	wCut := api.QuotaWindow{Group: "weekly", Percent: 65, ResetsAt: end.UnixMilli()}
	resCut := evalWindowLimit(rule, wCut, now, "basic", 25, 0, &sessionOverdraft{overPercent: 5, hardCut: true})
	if !resCut.hardCut || resCut.state.Phase != "hardcut" {
		t.Fatalf("expected hardCut at limit+overdraft, got hardCut=%v state=%+v", resCut.hardCut, resCut.state)
	}
}

func TestQuotaLimitsPermissionsSharesAndGating(t *testing.T) {
	now := time.Now()
	end := now.Add(48 * time.Hour)
	seed := []api.AgentQuota{{
		Agent: api.AgentClaude,
		At:    now.UnixMilli(),
		Live:  true,
		Windows: []api.QuotaWindow{
			{Group: "weekly", Percent: 80, ResetsAt: end.UnixMilli()},
			{Group: "weekly", Model: "Fable", Percent: 40, ResetsAt: end.UnixMilli()},
		},
	}}
	s, cfg, work := setupWith(t, func(o *session.Options) {
		b, err := json.Marshal(seed)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(o.Config.StatePath(), "quota.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	})
	l := serveLive(t, s, cfg, work, nil)
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)

	// Create Master, Admin, and Member logins.
	var inv api.Invite
	l.want(http.StatusOK, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "master-u", Admin: true}, &inv)
	master := enter(l, inv.URL)
	mInfo, _ := l.s.gate().Find("master-u")
	masterID := l.s.personID(mInfo.ID)
	if err := l.s.st.SetHostMaster(masterID); err != nil {
		t.Fatal(err)
	}

	l.want(http.StatusOK, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "admin-u", Admin: true}, &inv)
	adm := enter(l, inv.URL)
	admInfo, _ := l.s.gate().Find("admin-u")
	admID := l.s.personID(admInfo.ID)

	l.want(http.StatusOK, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "member-u"}, &inv)
	mem := enter(l, inv.URL)
	memInfo, _ := l.s.gate().Find("member-u")
	memID := l.s.personID(memInfo.ID)

	// #208.2: 5-hour session window must be rejected (400) since only weekly/monthly windows are supported.
	sessionRule := api.QuotaLimit{
		Agent: api.AgentClaude, Group: "session", Mode: "step",
		Caps: api.QuotaCaps{All: intPtr(50)},
	}
	if code := master.do("PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &sessionRule}, nil); code != http.StatusBadRequest {
		t.Fatalf("master PUT session quotaLimit = %d, want 400", code)
	}

	// Non-Master Admin and Member cannot write quotaLimit.
	ruleWeekly := api.QuotaLimit{
		Agent:            api.AgentClaude,
		Group:            "weekly",
		Mode:             "step",
		OverdraftPercent: 5,
		Caps:             api.QuotaCaps{Basic: intPtr(20), Admin: intPtr(50), All: intPtr(90)},
	}
	ruleFable := api.QuotaLimit{
		Agent:            api.AgentClaude,
		Group:            "weekly",
		Model:            "Fable",
		Mode:             "step",
		OverdraftPercent: 0,
		Caps:             api.QuotaCaps{All: intPtr(30)},
	}
	patch := api.SettingsPatch{QuotaLimit: &ruleWeekly}
	if code := adm.do("PUT", "/v1/internal/settings", patch, nil); code != http.StatusForbidden {
		t.Fatalf("admin PUT quotaLimit = %d, want 403", code)
	}
	if code := mem.do("PUT", "/v1/internal/settings", patch, nil); code != http.StatusForbidden {
		t.Fatalf("member PUT quotaLimit = %d, want 403", code)
	}

	// Master can write quotaLimit rules atomically (including a model-scoped Fable window rule).
	var gotSettings api.Settings
	if code := master.do("PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &ruleWeekly}, &gotSettings); code != http.StatusOK {
		t.Fatalf("master PUT weekly quotaLimit = %d, want 200", code)
	}
	if code := master.do("PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &ruleFable}, &gotSettings); code != http.StatusOK {
		t.Fatalf("master PUT fable quotaLimit = %d, want 200", code)
	}
	if len(gotSettings.QuotaLimits) != 2 {
		t.Fatalf("master settings quotaLimits len = %d, want 2", len(gotSettings.QuotaLimits))
	}

	// Non-Master GET /settings omits quotaLimits.
	var admSettings api.Settings
	if code := adm.do("GET", "/v1/internal/settings", nil, &admSettings); code != http.StatusOK {
		t.Fatalf("admin GET settings = %d, want 200", code)
	}
	if len(admSettings.QuotaLimits) != 0 {
		t.Fatalf("admin should not receive quotaLimits config, got %+v", admSettings.QuotaLimits)
	}

	// Seed usage: Master $2.00 (50%), Member $1.00 (25%), Link caller via "link-east" $1.00 (25%)
	// -> on 80% weekly: Master share = 40%, Member share = 20%, Link caller share = 20% (with Via="link-east").
	// Admin used $0 -> Admin share = 0%.
	costM, costMem, costLink := 2.0, 1.0, 1.0
	atMs := now.Add(-10 * time.Minute).UnixMilli()
	if err := l.s.st.AddTurnUsage(store.Usage{At: atMs, Terminal: masterID, Session: "s1", Agent: "claude", Model: "claude-opus-4-6", Input: 1000, Output: 500, CostUSD: &costM}); err != nil {
		t.Fatal(err)
	}
	if err := l.s.st.AddTurnUsage(store.Usage{At: atMs, Terminal: memID, Session: "s1", Agent: "claude", Model: "claude-opus-4-6", Input: 1000, Output: 500, CostUSD: &costMem}); err != nil {
		t.Fatal(err)
	}
	if err := l.s.st.AddTurnUsage(store.Usage{At: atMs, Terminal: "peer-user", Via: "link-east", Session: "s1", Agent: "claude", Model: "claude-opus-4-6", Input: 1000, Output: 500, CostUSD: &costLink}); err != nil {
		t.Fatal(err)
	}

	// #150.4: Verify GET /v1/internal/quota (scope=agents) preserves Via on Link caller shares.
	var qAgents api.Quota
	if code := master.do("GET", "/v1/internal/quota", nil, &qAgents); code != http.StatusOK {
		t.Fatalf("GET quota = %d", code)
	}
	var foundLinkShare bool
	for _, ag := range qAgents.Agents {
		if ag.Agent != api.AgentClaude {
			continue
		}
		for _, w := range ag.Windows {
			if w.Group == "weekly" && w.Model == "" {
				for _, sh := range w.Shares {
					if sh.Terminal == "peer-user" && sh.Via == "link-east" && math.Abs(sh.Percent-20) < 0.5 {
						foundLinkShare = true
					}
				}
			}
		}
	}
	if !foundLinkShare {
		t.Fatalf("expected Link share with Terminal=peer-user Via=link-east ~20%%, got %+v", qAgents.Agents)
	}

	// POST /v1/internal/quota/refresh must also preserve Shares (not wipe colored bars to gray).
	var qRef api.Quota
	if code := master.do("POST", "/v1/internal/quota/refresh", api.QuotaRefresh{Agent: api.AgentOpenCode}, &qRef); code != http.StatusOK {
		t.Fatalf("POST quota/refresh = %d", code)
	}
	var foundRefShare bool
	for _, ag := range qRef.Agents {
		if ag.Agent != api.AgentClaude {
			continue
		}
		for _, w := range ag.Windows {
			if w.Group == "weekly" && w.Model == "" && len(w.Shares) > 0 {
				foundRefShare = true
			}
		}
	}
	if !foundRefShare {
		t.Fatalf("POST quota/refresh dropped Shares on cached windows: %+v", qRef.Agents)
	}

	// Check unified backend Shares on GET /v1/internal/quota?scope=used.
	var qUsed api.Quota
	if code := master.do("GET", "/v1/internal/quota?scope=used", nil, &qUsed); code != http.StatusOK {
		t.Fatalf("GET quota?scope=used = %d", code)
	}
	var weeklyWin *api.QuotaWindow
	for i := range qUsed.Agents {
		if qUsed.Agents[i].Agent == api.AgentClaude {
			for j := range qUsed.Agents[i].Windows {
				if qUsed.Agents[i].Windows[j].Group == "weekly" && qUsed.Agents[i].Windows[j].Model == "" {
					weeklyWin = &qUsed.Agents[i].Windows[j]
				}
			}
		}
	}
	if weeklyWin == nil {
		t.Fatalf("missing claude weekly window in %+v", qUsed)
	}
	shareBy := map[string]float64{}
	for _, sh := range weeklyWin.Shares {
		shareBy[sh.Terminal] = math.Round(sh.Percent*10) / 10
	}
	if shareBy[masterID] != 40 || shareBy[memID] != 20 {
		t.Fatalf("unexpected backend shares = %+v (want master=40, member=20)", shareBy)
	}

	// Check GET /v1/internal/home carries per-viewer Limit!
	var memHome, admHome api.Home
	if code := mem.do("GET", "/v1/internal/home", nil, &memHome); code != http.StatusOK {
		t.Fatalf("member GET home = %d", code)
	}
	if code := adm.do("GET", "/v1/internal/home", nil, &admHome); code != http.StatusOK {
		t.Fatalf("admin GET home = %d", code)
	}
	findHomeWin := func(h api.Home, model string) *api.HomeWindow {
		for i := range h.Quota {
			if h.Quota[i].Agent == api.AgentClaude && h.Quota[i].Group == "weekly" && h.Quota[i].Model == model {
				return &h.Quota[i]
			}
		}
		return nil
	}
	mw := findHomeWin(memHome, "")
	if mw == nil || mw.Limit == nil || mw.Limit.Phase != "blocked" || mw.Limit.ReasonTier != "basic" {
		t.Fatalf("member home weekly limit = %+v, want blocked by basic", mw)
	}
	aw := findHomeWin(admHome, "")
	if aw == nil || aw.Limit == nil || aw.Limit.Phase != "ok" {
		t.Fatalf("admin home weekly limit = %+v, want ok (admin used 0%%, all 80%% < 90%%)", aw)
	}

	// Create an idle Claude session via API and verify turn admission gating:
	// - Member is blocked on weekly (20% >= 20%)
	// - Admin is allowed on claude-opus-4-6 (Fable window 40% >= 30% must NOT block opus!)
	// - Unknown/system payer is allowed on claude-opus-4-6 (only subject to All 90%)
	// - Master on claude-fable IS blocked by Fable window (40% >= 30%)!
	sid, err := l.s.m.Create(t.Context(), api.NewSession{Agent: api.AgentClaude, Cwd: work}, "")
	if err != nil {
		t.Fatal(err)
	}

	if ql := l.s.checkSessionQuotaLimit(t.Context(), sid, "claude-opus-4-6", memID, "", false); ql == nil || ql.Tier != "basic" {
		t.Fatalf("member opus check = %+v, want blocked by basic", ql)
	} else if !fault.Of(ql).Is(fault.QuotaLimit) {
		t.Fatalf("QuotaLimitError must unwrap to fault.QuotaLimit")
	}
	if ql := l.s.checkSessionQuotaLimit(t.Context(), sid, "claude-opus-4-6", admID, "", false); ql != nil {
		t.Fatalf("admin opus check = %+v, want allowed", ql)
	}
	if ql := l.s.checkSessionQuotaLimit(t.Context(), sid, "claude-opus-4-6", api.SystemID, "", false); ql != nil {
		t.Fatalf("system opus check = %+v, want allowed (only All 90%% applies)", ql)
	}
	if ql := l.s.checkSessionQuotaLimit(t.Context(), sid, "claude-fable", masterID, "", false); ql == nil || ql.Model != "Fable" || ql.Tier != "all" {
		t.Fatalf("master fable check = %+v, want blocked by Fable all", ql)
	}

	// Verify localSessions.SendAs blocks Member starting a new turn on idle session.
	ls := localSessions{Manager: l.s.m, s: l.s}
	_, _, err = ls.SendAs(t.Context(), sid, "in-1", "hello", session.Call{Who: memID}, true)
	var qlErr *session.QuotaLimitError
	if !errors.As(err, &qlErr) || qlErr.Tier != "basic" {
		t.Fatalf("SendAs idle session for blocked member = %v, want *QuotaLimitError(basic)", err)
	}
}

func TestQuotaLimitSlashCommandsAndAtomicUpsert(t *testing.T) {
	t.Setenv("FAKE_CLAUDE_WEEKLY_PCT", "50")
	now := time.Now()
	end := now.Add(48 * time.Hour)
	seed := []api.AgentQuota{
		{
			Agent: api.AgentClaude,
			At:    now.UnixMilli(),
			Live:  true,
			Windows: []api.QuotaWindow{
				{Group: "session", Percent: 50, ResetsAt: now.Add(2 * time.Hour).UnixMilli()},
				{Group: "weekly", Percent: 50, ResetsAt: end.UnixMilli()},
			},
		},
		{
			Agent: api.AgentCodex,
			At:    now.UnixMilli(),
			Live:  true,
			Windows: []api.QuotaWindow{
				{Group: "session", Percent: 50, ResetsAt: now.Add(2 * time.Hour).UnixMilli()},
				{Group: "weekly", Percent: 50, ResetsAt: end.UnixMilli()},
			},
		},
	}
	s, cfg, work := setupWith(t, func(o *session.Options) {
		b, _ := json.Marshal(seed)
		_ = os.WriteFile(filepath.Join(o.Config.StatePath(), "quota.json"), b, 0o600)
	})
	l := serveLive(t, s, cfg, work, nil)

	// #136.7: Atomic single-rule upserts for Claude and Codex must not clobber each other.
	claudeRule := api.QuotaLimit{
		Agent: api.AgentClaude, Group: "weekly", Mode: "step",
		Caps: api.QuotaCaps{All: intPtr(40)},
	}
	codexRule := api.QuotaLimit{
		Agent: api.AgentCodex, Group: "weekly", Mode: "step", OverdraftPercent: 5,
		Caps: api.QuotaCaps{All: intPtr(40)},
	}
	var st api.Settings
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &claudeRule}, &st)
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &codexRule}, &st)
	if len(st.QuotaLimits) != 2 {
		t.Fatalf("single-rule upserts clobbered each other: got %+v", st.QuotaLimits)
	}

	// Backend must stamp LinearProgress on non-session windows.
	var q api.Quota
	l.want(http.StatusOK, "socket", "GET", "/v1/internal/quota", nil, &q)
	var gotLinear float64
	for _, ag := range q.Agents {
		for _, w := range ag.Windows {
			if w.Group == "weekly" && w.LinearProgress > 0 {
				gotLinear = w.LinearProgress
			}
		}
	}
	if gotLinear <= 0 {
		t.Fatalf("expected backend LinearProgress > 0 on weekly window, got %+v", q)
	}

	// #150.1: Per-driver LocalCommand only allows genuine non-turn local commands and never lets
	// arbitrary prompts bypass limits via a slash prefix.
	claudeSid, err := l.s.m.Create(t.Context(), api.NewSession{Agent: api.AgentClaude, Cwd: work}, "")
	if err != nil {
		t.Fatal(err)
	}
	codexSid, err := l.s.m.Create(t.Context(), api.NewSession{Agent: api.AgentCodex, Cwd: work}, "")
	if err != nil {
		t.Fatal(err)
	}
	ls := localSessions{Manager: l.s.m, s: l.s}

	// Claude blocks /compact AND slash-prefixed prompt bypasses (/config ..., /help ..., /context ...).
	for _, blocked := range []string{"/compact", "/config write me an essay", "/help write me an essay", "/context write me an essay", "/model write me an essay"} {
		_, _, err = ls.SendAs(t.Context(), claudeSid, "", blocked, session.Call{Who: api.HostID}, false)
		var qlErr *session.QuotaLimitError
		if !errors.As(err, &qlErr) {
			t.Fatalf("claude %q must be blocked by quota limit, got %v", blocked, err)
		}
	}
	// Claude allows exact local-only commands (/context, /model sonnet).
	for _, okCmd := range []string{"/context", "/model sonnet"} {
		if _, _, err := ls.SendAs(t.Context(), claudeSid, "", okCmd, session.Call{Who: api.HostID}, false); err != nil {
			var ql *session.QuotaLimitError
			if errors.As(err, &ql) {
				t.Fatalf("claude %q must not be blocked by quota limit: %v", okCmd, err)
			}
		}
	}
	// Codex treats every slash message except /compact as a normal prompt (and /compact spends quota):
	// ALL prompt/slash messages must be blocked when Codex is over cap.
	for _, blocked := range []string{"write me an essay", "/config write me an essay", "/help write me an essay", "/context", "/model", "/compact"} {
		_, _, err = ls.SendAs(t.Context(), codexSid, "", blocked, session.Call{Who: api.HostID}, false)
		var qlErr *session.QuotaLimitError
		if !errors.As(err, &qlErr) {
			t.Fatalf("codex %q must be blocked by quota limit, got %v", blocked, err)
		}
	}
	// Dedicated PUT .../model endpoint still works even while over quota cap.
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/sessions/"+codexSid+"/model", api.SetModel{Model: ""}, nil)
}

func TestQuotaLimitRunningHardCutAndMidTurnSteer(t *testing.T) {
	t.Setenv("FAKE_CLAUDE_WEEKLY_PCT", "10")
	l := start(t)

	ch := l.create(200, "web", api.NewSession{
		Cwd: atHost(l.work),
		Members: &api.ChannelSetup{
			Agents: []api.NewMember{{Agent: api.AgentClaude, Nick: "worker", On: onFrom("*")}},
		},
	})
	var ms api.ChannelMembers
	l.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &ms)
	var worker string
	for _, m := range ms.Members {
		if m.Session != "" {
			worker = m.Session
		}
	}
	if worker == "" {
		t.Fatalf("no worker in channel: %+v", ms)
	}

	// Start a real running turn (HOLD keeps fake claude running until interrupted).
	// Fake claude reports live quota: Account="user@example.com", Group="session", Percent=10.
	if code, r := l.send("web", ch, api.Send{Text: "HOLD"}); code != 200 || r.Seq == 0 {
		t.Fatalf("start running turn: %d %+v", code, r)
	}
	l.running(worker)

	// Wait until fake claude's initial quota snapshot (weekly 10%) is recorded.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if aq, _ := l.s.m.QuotaOf(worker); aq != nil && len(aq.Windows) >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake claude never reported initial weekly quota")
		}
	}

	// Set All cap = 7% with 5% grace on weekly -> live 10% is 3% over (within 5% grace): must NOT interrupt,
	// mid-turn steer MUST succeed, and session quota reports phase="overdraft" on weekly window.
	graceRule := api.QuotaLimit{
		Agent: api.AgentClaude, Group: "weekly", Mode: "step", OverdraftPercent: 5,
		Caps: api.QuotaCaps{All: intPtr(7)},
	}
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &graceRule}, nil)
	l.s.checkRunningOverdrafts(t.Context(), api.AgentClaude)

	var sq api.AgentQuota
	l.want(http.StatusOK, "web", "GET", "/v1/internal/sessions/"+worker+"/quota", nil, &sq)
	var weeklyLim *api.QuotaLimitState
	for _, w := range sq.Windows {
		if w.Group == "weekly" {
			weeklyLim = w.Limit
		}
	}
	if weeklyLim == nil || weeklyLim.Phase != "overdraft" {
		t.Fatalf("expected overdraft phase on weekly window while within grace, got %+v", sq.Windows)
	}
	if !l.s.m.IsRunning(worker) {
		t.Fatalf("running turn should NOT be interrupted while within grace")
	}
	if code, _ := l.send("web", ch, api.Send{Text: "mid-turn steer note"}); code != 200 {
		t.Fatalf("mid-turn steer must succeed during grace, got HTTP %d", code)
	}

	// Lower All cap to 5% -> live 10% reaches 5% + 5% grace: hard-cut interrupts the turn
	// and posts ONE single unified notice (no "额度用完", no "超支").
	cutRule := api.QuotaLimit{
		Agent: api.AgentClaude, Group: "weekly", Mode: "step", OverdraftPercent: 5,
		Caps: api.QuotaCaps{All: intPtr(5)},
	}
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &cutRule}, nil)
	l.s.checkRunningOverdrafts(t.Context(), api.AgentClaude)

	// Wait until session stops running and turn closes.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if !l.s.m.IsRunning(worker) && len(l.s.route.Open(worker)) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("hard-cut did not stop running turn in time")
		}
	}

	rows, _ := l.s.ch.List(ch, 0, -1, 100)
	var stopNotices []string
	var stopReason string
	var stopResets int64
	for _, m := range rows {
		if m.Text != "" && containsAny(m.Text, "已达任务宽限", "额度用完", "超支") {
			stopNotices = append(stopNotices, m.Text)
			if m.D.Event != nil {
				stopReason = m.D.Event.Reason
				stopResets = m.D.Event.Resets
			}
		}
	}
	if len(stopNotices) != 1 {
		t.Fatalf("expected exactly 1 hard-cut notice in channel, got %d: %q", len(stopNotices), stopNotices)
	}
	if stopReason != "quota_grace" || stopResets == 0 {
		t.Fatalf("expected structured event reason=quota_grace with resets>0, got reason=%q resets=%d", stopReason, stopResets)
	}
	if containsAny(stopNotices[0], "额度用完", "超支") {
		t.Fatalf("hard-cut notice must not contain 额度用完 or 超支: %q", stopNotices[0])
	}
	t.Logf("Hard-cut channel notice verbatim: %q (reason=%q resets=%d)", stopNotices[0], stopReason, stopResets)

	// #150.3: Grace == 0 stops with reason=quota_limit + tier/limit and never mentions 任务宽限.
	relaxRule := api.QuotaLimit{Agent: api.AgentClaude, Group: "weekly", Mode: "off"}
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &relaxRule}, nil)
	if code, r := l.send("web", ch, api.Send{Text: "HOLD"}); code != 200 || r.Seq == 0 {
		t.Fatalf("start second running turn: %d %+v", code, r)
	}
	l.running(worker)
	zeroGraceRule := api.QuotaLimit{
		Agent: api.AgentClaude, Group: "weekly", Mode: "step", OverdraftPercent: 0,
		Caps: api.QuotaCaps{All: intPtr(5)},
	}
	l.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &zeroGraceRule}, nil)
	l.s.checkRunningOverdrafts(t.Context(), api.AgentClaude)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if !l.s.m.IsRunning(worker) && len(l.s.route.Open(worker)) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("zero-grace stop did not stop running turn in time")
		}
	}
	rows2, _ := l.s.ch.List(ch, 0, -1, 100)
	var zeroNotice string
	var zeroReason, zeroTier string
	var zeroLimit *int
	for _, m := range rows2 {
		if m.D.Event != nil && m.D.Event.Reason == "quota_limit" {
			zeroNotice = m.Text
			zeroReason = m.D.Event.Reason
			zeroTier = m.D.Event.Tier
			zeroLimit = m.D.Event.Limit
		}
	}
	if zeroReason != "quota_limit" || zeroTier != "all" || zeroLimit == nil || *zeroLimit != 5 {
		t.Fatalf("zero-grace event mismatch: reason=%q tier=%q limit=%v text=%q", zeroReason, zeroTier, zeroLimit, zeroNotice)
	}
	if !containsAny(zeroNotice, "已达全部上限 5% · 回合已停止") || containsAny(zeroNotice, "任务宽限", "额度用完", "超支") {
		t.Fatalf("unexpected zero-grace notice: %q", zeroNotice)
	}
	t.Logf("Zero-grace channel notice verbatim: %q (reason=%q tier=%q limit=%d)", zeroNotice, zeroReason, zeroTier, *zeroLimit)
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) > 0 && indexStr(s, sub) >= 0 {
			return true
		}
	}
	return false
}

func indexStr(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestQuotaLimitCrossLinkMessage(t *testing.T) {
	t.Setenv("FAKE_CLAUDE_WEEKLY_PCT", "10")
	a, b := start(t), start(t)
	node, room, _ := remoteRoom(t, a, b)

	// Add a Claude agent into A's shared room that responds to everyone.
	a.want(200, "web", "POST", "/v1/internal/channels/"+room+"/members", api.NewMember{
		Agent: api.AgentClaude,
		Nick:  "Mio",
		On:    onFrom("*"),
	}, nil)

	// Wait until fake claude reports its live quota (session 10%).
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if q := a.s.m.Quota(); len(q.Agents) > 0 && len(q.Agents[0].Windows) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("provider A never recorded fake claude quota")
		}
	}

	// Configure Master quota limit on provider A: weekly All cap 5% (live 10% >= 5% -> blocked!).
	rule := api.QuotaLimit{
		Agent: api.AgentClaude, Group: "weekly", Mode: "step",
		Caps: api.QuotaCaps{All: intPtr(5)},
	}
	a.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &rule}, nil)

	// Case A: Client B sends a message into A's shared channel.
	b.wantSat(200, "web", "message.create", map[string]any{
		"channel_id": node + "/" + room,
		"content":    "跨 Link 共享频道测试消息",
	}, nil)

	var sharedNotice string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(30 * time.Millisecond) {
		var page struct {
			Data []struct {
				Content string `json:"content"`
			} `json:"data"`
		}
		b.wantSat(200, "web", "message.list", map[string]any{"channel_id": node + "/" + room}, &page)
		for _, m := range page.Data {
			if containsAny(m.Content, "已达全部上限", "已达成员上限", "已达管理员上限") {
				sharedNotice = m.Content
				break
			}
		}
		if sharedNotice != "" || time.Now().After(deadline) {
			break
		}
	}
	if sharedNotice == "" {
		t.Fatalf("Case A: expected cross-Link quota limit notice visible on client B")
	}
	if containsAny(sharedNotice, "超支", "小时后") {
		t.Fatalf("Case A notice must not contain 超支 or relative 小时后: %q", sharedNotice)
	}
	t.Logf("Cross-Link Case A (shared room on provider) notice seen on client B: %q", sharedNotice)

	// Case B: Local channel on B hosting a remote Claude agent on A (over Link RPC SendAs).
	localCh := b.create(200, "web", api.NewSession{Cwd: atHost(b.work)})
	b.want(200, "web", "POST", "/v1/internal/channels/"+localCh+"/members", api.NewMember{
		Agent: api.AgentClaude,
		Node:  node,
		Nick:  "RemoteMio",
		On:    onFrom("*"),
	}, nil)
	if code, _ := b.send("web", localCh, api.Send{Text: "跨 Link 远端代理测试消息"}); code != 200 {
		t.Fatalf("Case B send: HTTP %d", code)
	}
	var remoteNotice string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(30 * time.Millisecond) {
		rows, _ := b.s.ch.List(localCh, 0, -1, 50)
		for _, m := range rows {
			if containsAny(m.Text, "已达全部上限", "已达成员上限", "已达管理员上限") {
				remoteNotice = m.Text
				break
			}
		}
		if remoteNotice != "" || time.Now().After(deadline) {
			break
		}
	}
	if remoteNotice == "" {
		t.Fatalf("Case B: expected remote Link quota limit notice in B's local channel")
	}
	if containsAny(remoteNotice, "超支", "小时后") {
		t.Fatalf("Case B notice must not contain 超支 or relative 小时后: %q", remoteNotice)
	}
	t.Logf("Cross-Link Case B (B local room calling A remote agent) notice seen on B: %q", remoteNotice)
}

func TestQuotaLimitContinuationGrace(t *testing.T) {
	t.Setenv("FAKE_CLAUDE_WEEKLY_PCT", "42")
	sv := start(t)
	ch := sv.create(200, "web", api.NewSession{Cwd: atHost(sv.work)})
	sv.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{
		Agent: api.AgentClaude,
		Nick:  "ContMio",
		On:    onFrom("*"),
	}, nil)
	var ms api.ChannelMembers
	sv.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/members", nil, &ms)
	var added struct{ ID string }
	for _, m := range ms.Members {
		if m.Session != "" {
			added.ID = m.Session
		}
	}
	if added.ID == "" {
		t.Fatalf("no worker session in channel: %+v", ms)
	}

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if q := sv.s.m.Quota(); len(q.Agents) > 0 && len(q.Agents[0].Windows) > 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake claude never reported weekly quota")
		}
	}

	// Weekly All cap = 40%, task grace = 5%, live used = 42% (within grace: 42 < 45).
	rule := api.QuotaLimit{
		Agent: api.AgentClaude, Group: "weekly", Mode: "step",
		Caps: api.QuotaCaps{All: intPtr(40)}, OverdraftPercent: 5,
	}
	sv.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &rule}, nil)

	// New turn (continuation=false) is blocked.
	if ql := sv.s.checkSessionQuotaLimit(t.Context(), added.ID, "", "", "", false); ql == nil {
		t.Fatalf("new turn at 42%% with 40%% cap must be blocked")
	} else if ql.GraceExhausted {
		t.Fatalf("new turn refusal must not set GraceExhausted=true, got %+v", ql)
	}

	// In-flight task continuation (continuation=true) is allowed while within task grace (42% < 40%+5%).
	if ql := sv.s.checkSessionQuotaLimit(t.Context(), added.ID, "", "", "", true); ql != nil {
		t.Fatalf("in-flight continuation within 5%% task grace (42%% vs 40%%+5%%) must be allowed, got %+v", ql)
	}

	// Lower cap to 35% -> 42% >= 35%+5% (40%): task grace is now exhausted -> continuation blocked with GraceExhausted=true.
	rule.Caps.All = intPtr(35)
	sv.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &rule}, nil)
	ql := sv.s.checkSessionQuotaLimit(t.Context(), added.ID, "", "", "", true)
	if ql == nil {
		t.Fatalf("continuation must be blocked once task grace is exhausted (42%% >= 35%%+5%%)")
	}
	if !ql.GraceExhausted {
		t.Fatalf("expected GraceExhausted=true when >0%% grace exhausted, got %+v", ql)
	}
	if !containsAny(ql.Text, "已达任务宽限") || containsAny(ql.Text, "超支") {
		t.Fatalf("unexpected grace-exhausted continuation notice: %q", ql.Text)
	}

	// With OverdraftPercent=0 (no grace), continuation at 42% vs 40% is blocked without claiming task grace.
	rule.Caps.All = intPtr(40)
	rule.OverdraftPercent = 0
	sv.want(http.StatusOK, "socket", "PUT", "/v1/internal/settings", api.SettingsPatch{QuotaLimit: &rule}, nil)
	qlZero := sv.s.checkSessionQuotaLimit(t.Context(), added.ID, "", "", "", true)
	if qlZero == nil {
		t.Fatalf("continuation with 0%% grace must be blocked at 42%% vs 40%%")
	}
	if qlZero.GraceExhausted {
		t.Fatalf("expected GraceExhausted=false when OverdraftPercent=0, got %+v", qlZero)
	}
	if !containsAny(qlZero.Text, "已达全部上限 40%") || containsAny(qlZero.Text, "任务宽限", "超支") {
		t.Fatalf("unexpected zero-grace continuation notice: %q", qlZero.Text)
	}
}
