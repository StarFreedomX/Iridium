package server

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/agents"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

// linearPreRelease releases one day's worth of a linear quota cap right at window reset so a
// freshly reset window never blocks everyone (including Master) at 0% elapsed.
const linearPreRelease = 24 * time.Hour

var errMasterOnly = fault.New(fault.Forbidden, "only Master may change quota limits")

type quotaRuleKey struct {
	agent, provider, account, group, model string
}

type sessionOverdraft struct {
	windowKey   string
	overPercent float64
	hardCut     bool
	turn        string
}

func quotaLimitsFromConfig(in []config.QuotaLimit) []api.QuotaLimit {
	if len(in) == 0 {
		return nil
	}
	out := make([]api.QuotaLimit, 0, len(in))
	for _, r := range in {
		out = append(out, api.QuotaLimit{
			Agent:            api.Agent(r.Agent),
			Provider:         r.Provider,
			Account:          r.Account,
			Group:            r.Group,
			Model:            r.Model,
			Mode:             r.Mode,
			OverdraftPercent: r.OverdraftPercent,
			Caps: api.QuotaCaps{
				Basic: cloneIntPtr(r.Caps.Basic),
				Admin: cloneIntPtr(r.Caps.Admin),
				All:   cloneIntPtr(r.Caps.All),
			},
		})
	}
	return out
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cleanQuotaLimits(in []api.QuotaLimit) ([]config.QuotaLimit, error) {
	seen := make(map[quotaRuleKey]int, len(in))
	out := make([]config.QuotaLimit, 0, len(in))
	for _, r := range in {
		if _, ok := agents.Get(r.Agent); !ok {
			return nil, fmt.Errorf("quotaLimits: unknown agent %q", r.Agent)
		}
		group := strings.TrimSpace(r.Group)
		switch group {
		case "":
			return nil, fmt.Errorf("quotaLimits: group is required")
		case "session":
			return nil, fmt.Errorf("quotaLimits: 5-hour session window is not supported")
		}
		mode := strings.TrimSpace(r.Mode)
		switch mode {
		case "", "off":
			mode = "off"
		case "step", "linear":
		default:
			return nil, fmt.Errorf("quotaLimits: invalid mode %q", r.Mode)
		}
		if r.OverdraftPercent < 0 || r.OverdraftPercent > 100 {
			return nil, fmt.Errorf("quotaLimits: overdraftPercent must be 0..100")
		}
		for name, p := range map[string]*int{"basic": r.Caps.Basic, "admin": r.Caps.Admin, "all": r.Caps.All} {
			if p != nil && (*p < 0 || *p > 99) {
				return nil, fmt.Errorf("quotaLimits: caps.%s must be 0..99 or omitted", name)
			}
		}
		norm := config.QuotaLimit{
			Agent:            string(r.Agent),
			Provider:         strings.TrimSpace(r.Provider),
			Account:          strings.TrimSpace(r.Account),
			Group:            group,
			Model:            strings.TrimSpace(r.Model),
			Mode:             mode,
			OverdraftPercent: r.OverdraftPercent,
			Caps: config.QuotaCaps{
				Basic: cloneIntPtr(r.Caps.Basic),
				Admin: cloneIntPtr(r.Caps.Admin),
				All:   cloneIntPtr(r.Caps.All),
			},
		}
		key := quotaRuleKey{norm.Agent, norm.Provider, norm.Account, norm.Group, norm.Model}
		empty := norm.Mode == "off" && norm.Caps.Basic == nil && norm.Caps.Admin == nil && norm.Caps.All == nil && norm.OverdraftPercent == 0
		if idx, ok := seen[key]; ok {
			if empty {
				out[idx] = config.QuotaLimit{}
			} else {
				out[idx] = norm
			}
			continue
		}
		if empty {
			continue
		}
		seen[key] = len(out)
		out = append(out, norm)
	}
	return slices.DeleteFunc(out, func(r config.QuotaLimit) bool { return r.Agent == "" }), nil
}

func (s *Server) quotaLimitRules() []config.QuotaLimit {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	if len(s.cfg.QuotaLimits) == 0 {
		return nil
	}
	out := make([]config.QuotaLimit, len(s.cfg.QuotaLimits))
	for i, r := range s.cfg.QuotaLimits {
		out[i] = r
		out[i].Caps = config.QuotaCaps{
			Basic: cloneIntPtr(r.Caps.Basic),
			Admin: cloneIntPtr(r.Caps.Admin),
			All:   cloneIntPtr(r.Caps.All),
		}
	}
	return out
}

// upsertQuotaLimit atomically merges one validated rule into existing rules (replacing the same
// window key, and dropping a wildcard account rule when replaced by an account-scoped rule).
func upsertQuotaLimit(existing []config.QuotaLimit, single api.QuotaLimit) ([]config.QuotaLimit, error) {
	cleaned, err := cleanQuotaLimits([]api.QuotaLimit{single})
	if err != nil {
		return nil, err
	}
	key := quotaRuleKey{
		agent:    string(single.Agent),
		provider: strings.TrimSpace(single.Provider),
		account:  strings.TrimSpace(single.Account),
		group:    strings.TrimSpace(single.Group),
		model:    strings.TrimSpace(single.Model),
	}
	out := make([]config.QuotaLimit, 0, len(existing)+1)
	for _, r := range existing {
		rk := quotaRuleKey{r.Agent, r.Provider, r.Account, r.Group, r.Model}
		if rk == key {
			continue
		}
		if key.account != "" && r.Account == "" && r.Agent == key.agent && r.Provider == key.provider && r.Group == key.group && r.Model == key.model {
			continue
		}
		out = append(out, r)
	}
	if len(cleaned) == 1 {
		out = append(out, cleaned[0])
	}
	return out, nil
}

func isRuleActive(r config.QuotaLimit) bool {
	return (r.Mode == "step" || r.Mode == "linear") && (r.Caps.Basic != nil || r.Caps.Admin != nil || r.Caps.All != nil)
}

func matchQuotaRule(rules []config.QuotaLimit, agent api.Agent, provider, account string, w api.QuotaWindow) (config.QuotaLimit, bool) {
	if w.Group == "session" {
		return config.QuotaLimit{}, false
	}
	var fallback *config.QuotaLimit
	for i := range rules {
		r := rules[i]
		if !isRuleActive(r) {
			continue
		}
		if r.Agent != string(agent) || r.Provider != provider || r.Group != w.Group || r.Model != w.Model {
			continue
		}
		if r.Account != "" && r.Account == account {
			return r, true
		}
		if r.Account == "" && fallback == nil {
			cp := r
			fallback = &cp
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return config.QuotaLimit{}, false
}

// tierOfCaller classifies an HTTP caller into "master", "admin", "basic", or "unknown".
func (s *Server) tierOfCaller(c caller) string {
	if s.isMasterCaller(c) {
		return "master"
	}
	if c.Web() {
		if s.canHost(c).Admin {
			return "admin"
		}
		return "basic"
	}
	if c.Node && c.App != "" && c.App != s.self {
		if s.isLinkAdmin(c.App, c.Login, "") {
			return "admin"
		}
		return "basic"
	}
	return s.tierOfPayer(c.ID(), "")
}

// tierOfPayer classifies any usage/turn payer into "master", "admin", "basic", or "unknown".
// Unknown/system callers (empty, system, Iridium) only count toward "all".
func (s *Server) tierOfPayer(who, via string) string {
	who = strings.TrimSpace(who)
	if who == "" || who == api.SystemID || who == api.SourceIridium || who == "Iridium" {
		return "unknown"
	}
	if who == api.HostID || s.hostMaster(who) {
		return "master"
	}
	if b, ok := s.boundOf(who); ok && b.Here != "" {
		if s.hostMaster(b.Here) {
			return "master"
		}
		if s.st != nil {
			if m, err := s.st.AccessList(store.Host); err == nil {
				if a, ok := m.Users[b.Here]; ok && a.Admin {
					return "admin"
				}
			}
		}
	}
	if s.st != nil {
		if m, err := s.st.AccessList(store.Host); err == nil {
			if who == m.Master {
				return "master"
			}
			if a, ok := m.Users[who]; ok && a.Admin {
				return "admin"
			}
		}
	}
	if node, rest, ok := ident.Split(who); ok && node != s.self && ident.ValidNode(node) {
		if s.isLinkAdmin(node, rest, via) {
			return "admin"
		}
		return "basic"
	}
	return "basic"
}

func windowSpanBounds(w api.QuotaWindow, now time.Time) (start, end int64, ok bool) {
	start, ok = quotaStart(w, now)
	if !ok {
		return 0, 0, false
	}
	nowMs := now.UnixMilli()
	if w.ResetsAt > nowMs {
		end = w.ResetsAt
	} else {
		switch w.Group {
		case "session":
			end = start + (5 * time.Hour).Milliseconds()
		case "daily":
			end = start + (24 * time.Hour).Milliseconds()
		case "weekly":
			end = start + (7 * 24 * time.Hour).Milliseconds()
		case "monthly":
			u := time.UnixMilli(start).UTC()
			end = u.AddDate(0, 1, 0).UnixMilli()
		default:
			return 0, 0, false
		}
	}
	if end <= start {
		return 0, 0, false
	}
	return start, end, true
}

func linearProgress(nowMs, startMs, endMs int64) float64 {
	span := float64(endMs - startMs)
	if span <= 0 {
		return 1
	}
	pre := math.Min(float64(linearPreRelease.Milliseconds()), span)
	elapsed := math.Max(0, float64(nowMs-startMs))
	p := (elapsed + pre) / span
	return clampFloat(p, 0, 1)
}

func linearUnlockAt(nowMs, startMs, endMs int64, capPct, used float64) int64 {
	if capPct <= 0 || used >= capPct {
		return endMs
	}
	span := float64(endMs - startMs)
	if span <= 0 {
		return endMs
	}
	pre := math.Min(float64(linearPreRelease.Milliseconds()), span)
	t := startMs + int64(math.Ceil((used/capPct)*span-pre))
	if t <= nowMs {
		t = nowMs + time.Minute.Milliseconds()
	}
	if t > endMs {
		t = endMs
	}
	return t
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func quotaWeightedTokens(r store.QuotaUsage) float64 {
	return float64(r.Input) + 4*float64(r.Output) + 0.1*float64(r.CacheRead) + 1.25*float64(r.CacheWrite)
}

func windowKeyOf(a api.Agent, provider, account string, w api.QuotaWindow) string {
	return string(a) + "\x00" + provider + "\x00" + account + "\x00" + w.Group + "\x00" + w.Model
}

type windowEvalResult struct {
	state    *api.QuotaLimitState
	breached bool
	hardCut  bool
	overPct  float64
	unlockAt int64
}

func evalWindowLimit(r config.QuotaLimit, w api.QuotaWindow, now time.Time, viewerTier string, usedBasic, usedAdmin float64, activeOver *sessionOverdraft) windowEvalResult {
	if !isRuleActive(r) {
		return windowEvalResult{}
	}
	startMs, endMs, ok := windowSpanBounds(w, now)
	nowMs := now.UnixMilli()
	progress := 1.0
	if r.Mode == "linear" && ok {
		progress = linearProgress(nowMs, startMs, endMs)
	}
	effCap := func(p *int) *float64 {
		if p == nil {
			return nil
		}
		v := float64(*p) * progress
		return &v
	}

	var selfTier string
	var selfCapRaw *int
	var usedSelf float64
	switch viewerTier {
	case "basic":
		selfTier, selfCapRaw, usedSelf = "basic", r.Caps.Basic, usedBasic
	case "admin":
		selfTier, selfCapRaw, usedSelf = "admin", r.Caps.Admin, usedAdmin
	}

	effSelf := effCap(selfCapRaw)
	effAll := effCap(r.Caps.All)
	if effSelf == nil && effAll == nil {
		return windowEvalResult{}
	}

	totalUsed := clampFloat(w.Percent, 0, 100)
	const eps = 1e-9

	unlockFor := func(capRaw *int, used float64) int64 {
		if !ok {
			return w.ResetsAt
		}
		if r.Mode == "linear" && capRaw != nil {
			return linearUnlockAt(nowMs, startMs, endMs, float64(*capRaw), used)
		}
		return endMs
	}

	type check struct {
		tier     string
		eff      float64
		used     float64
		rem      float64
		breached bool
		over     float64
		hardCut  bool
		unlockAt int64
	}
	var checks []check
	if effSelf != nil {
		rem := *effSelf - usedSelf
		breached := usedSelf >= *effSelf-eps
		over := math.Max(0, usedSelf-*effSelf)
		hardCut := usedSelf >= *effSelf+float64(r.OverdraftPercent)-eps
		u := int64(0)
		if breached {
			u = unlockFor(selfCapRaw, usedSelf)
		}
		checks = append(checks, check{
			tier: selfTier, eff: *effSelf, used: usedSelf, rem: rem,
			breached: breached, over: over, hardCut: hardCut, unlockAt: u,
		})
	}
	if effAll != nil {
		rem := *effAll - totalUsed
		breached := totalUsed >= *effAll-eps
		over := math.Max(0, totalUsed-*effAll)
		hardCut := totalUsed >= *effAll+float64(r.OverdraftPercent)-eps
		u := int64(0)
		if breached {
			u = unlockFor(r.Caps.All, totalUsed)
		}
		checks = append(checks, check{
			tier: "all", eff: *effAll, used: totalUsed, rem: rem,
			breached: breached, over: over, hardCut: hardCut, unlockAt: u,
		})
	}

	// Visual veil boundary: totalUsed + min(remSelf, remAll), clamped to [0, 100].
	minRem := checks[0].rem
	for _, c := range checks[1:] {
		if c.rem < minRem {
			minRem = c.rem
		}
	}
	veil := clampFloat(totalUsed+minRem, 0, 100)

	// Governing check & aggregate latest unlock time across all breached checks.
	var breached, hardCut bool
	var maxUnlock int64
	var maxOver float64
	gov := checks[0]
	for _, c := range checks {
		if c.breached {
			breached = true
			if c.unlockAt > maxUnlock {
				maxUnlock = c.unlockAt
			}
			if c.over > maxOver {
				maxOver = c.over
			}
			if c.hardCut {
				hardCut = true
			}
		}
	}
	if breached {
		picked := false
		for _, c := range checks {
			if !c.breached {
				continue
			}
			if !picked || c.unlockAt > gov.unlockAt || (c.unlockAt == gov.unlockAt && c.rem < gov.rem) {
				gov = c
				picked = true
			}
		}
	} else {
		for _, c := range checks[1:] {
			if c.rem < gov.rem {
				gov = c
			}
		}
	}

	limVal := math.Round(gov.eff*10) / 10
	st := &api.QuotaLimitState{
		Mode:             r.Mode,
		VeilPercent:      math.Round(veil*10) / 10,
		Tier:             gov.tier,
		LimitPercent:     &limVal,
		UsedPercent:      math.Round(gov.used*10) / 10,
		OverdraftPercent: r.OverdraftPercent,
		Phase:            "ok",
	}
	if breached {
		st.Phase = "blocked"
		st.ReasonTier = gov.tier
		st.UnlockAt = maxUnlock
		if maxOver > 0 {
			st.OverPercent = math.Round(maxOver*10) / 10
		}
		if activeOver != nil {
			if activeOver.hardCut {
				st.Phase = "hardcut"
			} else if r.OverdraftPercent > 0 && !hardCut {
				st.Phase = "overdraft"
				st.OverPercent = math.Round(math.Max(maxOver, activeOver.overPercent)*10) / 10
			}
		}
	}
	return windowEvalResult{
		state:    st,
		breached: breached,
		hardCut:  hardCut,
		overPct:  maxOver,
		unlockAt: maxUnlock,
	}
}

// annotateQuota is the single backend path that computes per-window OtherTokens, per-source Shares,
// and viewer-scoped QuotaLimitState from one QuotaUsageBetween query.
func (s *Server) annotateQuota(ctx context.Context, q *api.Quota, now time.Time, viewerTier string, belongs func(terminal, via string) bool, includeShares bool, sessionID string) error {
	// Stamp backend linear progress on every non-session window so Settings never duplicates the formula.
	nowMs := now.UnixMilli()
	for ai := range q.Agents {
		for wi := range q.Agents[ai].Windows {
			w := &q.Agents[ai].Windows[wi]
			if w.Group != "session" {
				if startMs, endMs, ok := windowSpanBounds(*w, now); ok {
					w.LinearProgress = math.Round(linearProgress(nowMs, startMs, endMs)*10000) / 10000
				}
			}
		}
	}
	rules := s.quotaLimitRules()
	needLimits := len(rules) > 0 && viewerTier != ""
	needOther := belongs != nil
	if !needLimits && !needOther && !includeShares {
		return nil
	}
	type winEntry struct {
		agent    api.Agent
		account  string
		provider string
		w        *api.QuotaWindow
		start    int64
		models   []string
		siblings []string
		rule     config.QuotaLimit
		hasRule  bool
		matched  []store.QuotaUsage
	}
	var allEntries []*winEntry
	byAgent := make(map[string][]*winEntry)
	first := now.UnixMilli()
	hasWindow := false

	for ai := range q.Agents {
		ag := &q.Agents[ai]
		var allTokens []string
		for _, w := range ag.Windows {
			for model := range strings.SplitSeq(w.Model, " · ") {
				if m := quotaModel(model); m != "" {
					allTokens = append(allTokens, m)
				}
			}
		}
		for wi := range ag.Windows {
			w := &ag.Windows[wi]
			rule, hasRule := config.QuotaLimit{}, false
			if needLimits {
				rule, hasRule = matchQuotaRule(rules, ag.Agent, ag.Provider, ag.Account, *w)
			}
			if !needOther && !includeShares && !hasRule {
				continue
			}
			start, ok := quotaStart(*w, now)
			if !ok || start > now.UnixMilli() {
				if hasRule {
					res := evalWindowLimit(rule, *w, now, viewerTier, 0, 0, s.sessionOverdraftOf(sessionID, windowKeyOf(ag.Agent, ag.Provider, ag.Account, *w)))
					w.Limit = res.state
				}
				continue
			}
			entry := &winEntry{
				agent:    ag.Agent,
				account:  ag.Account,
				provider: ag.Provider,
				w:        w,
				start:    start,
				siblings: allTokens,
				rule:     rule,
				hasRule:  hasRule,
			}
			for model := range strings.SplitSeq(w.Model, " · ") {
				if m := quotaModel(model); m != "" {
					entry.models = append(entry.models, m)
				}
			}
			allEntries = append(allEntries, entry)
			byAgent[string(ag.Agent)] = append(byAgent[string(ag.Agent)], entry)
			if !hasWindow || start < first {
				first = start
				hasWindow = true
			}
		}
	}
	if !hasWindow {
		return nil
	}
	var rows []store.QuotaUsage
	if s.st != nil {
		var err error
		rows, err = s.st.QuotaUsageBetween(ctx, first, now.UnixMilli())
		if err != nil {
			return err
		}
	}
	for _, r := range rows {
		ws := byAgent[r.Agent]
		if len(ws) == 0 || r.Tokens <= 0 {
			continue
		}
		for _, entry := range ws {
			if r.At < entry.start {
				continue
			}
			model := r.Model
			if entry.provider != "" {
				var ok bool
				model, ok = strings.CutPrefix(model, entry.provider+"/")
				if !ok {
					continue
				}
			}
			model = quotaModel(model)
			matches := entry.w.Model == ""
			for _, name := range entry.models {
				if !quotaModelMatches(model, name) {
					continue
				}
				superseded := false
				for _, sib := range entry.siblings {
					if len(sib) > len(name) && strings.Contains(sib, name) && quotaModelMatches(model, sib) {
						superseded = true
						break
					}
				}
				if !superseded {
					matches = true
					break
				}
			}
			if !matches {
				continue
			}
			if needOther && !belongs(r.Terminal, r.Via) {
				entry.w.OtherTokens += r.Tokens
			}
			entry.matched = append(entry.matched, r)
		}
	}

	// Single share calculation per window (cost_usd when priced else cost-weighted tokens).
	tierCache := map[string]string{}
	tierOf := func(terminal, via string) string {
		k := terminal + "\x00" + via
		if t, ok := tierCache[k]; ok {
			return t
		}
		t := s.tierOfPayer(terminal, via)
		tierCache[k] = t
		return t
	}

	for _, entry := range allEntries {
		pct := clampFloat(entry.w.Percent, 0, 100)
		var pricedCost, pricedWeighted float64
		for _, r := range entry.matched {
			if r.CostUSD > 0 {
				pricedCost += r.CostUSD
				pricedWeighted += quotaWeightedTokens(r)
			}
		}
		priced := pricedCost > 0
		type shareKey struct{ terminal, via string }
		var totalWeight float64
		byViewer := map[shareKey]float64{}
		var wBasic, wAdmin float64
		for _, r := range entry.matched {
			var wt float64
			if priced {
				if r.CostUSD > 0 {
					wt = r.CostUSD
				} else if pricedWeighted > 0 {
					wt = quotaWeightedTokens(r) * (pricedCost / pricedWeighted)
				}
			} else {
				wt = quotaWeightedTokens(r)
			}
			if wt <= 0 {
				continue
			}
			totalWeight += wt
			switch tierOf(r.Terminal, r.Via) {
			case "basic":
				wBasic += wt
			case "admin":
				wAdmin += wt
			}
			if includeShares {
				key := shareKey{terminal: r.Terminal, via: r.Via}
				if belongs != nil && !belongs(r.Terminal, r.Via) {
					key = shareKey{}
				}
				byViewer[key] += wt
			}
		}
		var usedBasic, usedAdmin float64
		if pct > 0 && totalWeight > 0 {
			usedBasic = (wBasic / totalWeight) * pct
			usedAdmin = (wAdmin / totalWeight) * pct
		}
		if includeShares && pct > 0 {
			if totalWeight <= 0 {
				entry.w.Shares = []api.QuotaShare{{Terminal: "", Percent: pct}}
			} else {
				shares := make([]api.QuotaShare, 0, len(byViewer))
				for k, v := range byViewer {
					shares = append(shares, api.QuotaShare{Terminal: k.terminal, Via: k.via, Percent: (v / totalWeight) * pct})
				}
				slices.SortFunc(shares, func(a, b api.QuotaShare) int {
					if a.Terminal == "" && b.Terminal != "" {
						return 1
					}
					if a.Terminal != "" && b.Terminal == "" {
						return -1
					}
					if c := cmp.Compare(b.Percent, a.Percent); c != 0 {
						return c
					}
					if c := strings.Compare(a.Via, b.Via); c != 0 {
						return c
					}
					return strings.Compare(a.Terminal, b.Terminal)
				})
				entry.w.Shares = shares
			}
		}
		if entry.hasRule {
			wKey := windowKeyOf(entry.agent, entry.provider, entry.account, *entry.w)
			res := evalWindowLimit(entry.rule, *entry.w, now, viewerTier, usedBasic, usedAdmin, s.sessionOverdraftOf(sessionID, wKey))
			entry.w.Limit = res.state
		}
	}
	return nil
}

func (s *Server) sessionOverdraftOf(sessionID, wKey string) *sessionOverdraft {
	if sessionID == "" {
		return nil
	}
	s.overdraftMu.Lock()
	defer s.overdraftMu.Unlock()
	if od, ok := s.overdrafts[sessionID]; ok && (wKey == "" || od.windowKey == wKey) {
		cp := od
		return &cp
	}
	return nil
}

func windowAppliesToModel(w api.QuotaWindow, model, provider string, all []api.QuotaWindow) bool {
	if w.Model == "" {
		return true
	}
	if model == "" {
		return false
	}
	if provider != "" {
		var ok bool
		model, ok = strings.CutPrefix(model, provider+"/")
		if !ok {
			return false
		}
	}
	folded := quotaModel(model)
	if folded == "" {
		return false
	}
	var allTokens []string
	for _, x := range all {
		for tok := range strings.SplitSeq(x.Model, " · ") {
			if m := quotaModel(tok); m != "" {
				allTokens = append(allTokens, m)
			}
		}
	}
	for tok := range strings.SplitSeq(w.Model, " · ") {
		name := quotaModel(tok)
		if name == "" || !quotaModelMatches(folded, name) {
			continue
		}
		superseded := false
		for _, sib := range allTokens {
			if len(sib) > len(name) && strings.Contains(sib, name) && quotaModelMatches(folded, sib) {
				superseded = true
				break
			}
		}
		if !superseded {
			return true
		}
	}
	return false
}

func windowLabelFor(w api.QuotaWindow, lang string) string {
	var base string
	switch w.Group {
	case "session":
		if lang == "en" {
			base = "5h"
		} else {
			base = "5 小时"
		}
	case "daily":
		if lang == "en" {
			base = "Daily"
		} else {
			base = "每日"
		}
	case "weekly":
		if lang == "en" {
			base = "7d"
		} else {
			base = "7 天"
		}
	case "monthly":
		if lang == "en" {
			base = "Monthly"
		} else {
			base = "账单月"
		}
	default:
		base = w.Group
	}
	if w.Model != "" {
		return base + " " + w.Model
	}
	return base
}

func (s *Server) lang() string {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	if s.cfg.Lang == "en" {
		return "en"
	}
	return "zh"
}

// checkSessionQuotaLimit evaluates all enabled, model-applicable quota windows for sessionID
// under payerWho/payerVia. Returns nil if allowed, or a *session.QuotaLimitError with the latest
// recovery time across all breached windows/tiers.
func (s *Server) checkSessionQuotaLimit(ctx context.Context, sessionID, model, payerWho, payerVia string, continuation bool) *session.QuotaLimitError {
	if s.m == nil || len(s.quotaLimitRules()) == 0 {
		return nil
	}
	aq, err := s.m.QuotaOf(sessionID)
	if err != nil || aq == nil || len(aq.Windows) == 0 {
		return nil
	}
	if model == "" {
		model = s.m.ActiveModel(sessionID)
	}
	tier := s.tierOfPayer(payerWho, payerVia)
	snap := api.Quota{Agents: []api.AgentQuota{*aq}}
	snap.Agents[0].Windows = slices.Clone(aq.Windows)
	now := time.Now()
	if err := s.annotateQuota(ctx, &snap, now, tier, nil, false, sessionID); err != nil {
		s.logf("server: quota limit check for %s: %v", sessionID, err)
		return nil
	}
	ag := snap.Agents[0]
	var worst *session.QuotaLimitError
	lang := s.lang()
	for _, w := range ag.Windows {
		if w.Limit == nil || w.Limit.Phase == "ok" {
			continue
		}
		if !windowAppliesToModel(w, model, ag.Provider, ag.Windows) {
			continue
		}
		lim := 0.0
		if w.Limit.LimitPercent != nil {
			lim = *w.Limit.LimitPercent
		}
		graceExhausted := false
		if continuation {
			over := math.Max(w.Limit.OverPercent, math.Max(0, w.Limit.UsedPercent-lim))
			if w.Limit.OverdraftPercent > 0 && over < float64(w.Limit.OverdraftPercent)-1e-9 {
				// Second half of an in-flight task (restart, approval, credential, terminal) is allowed
				// while still within task grace (kumo #1.3, Mr_Yaeko #224).
				continue
			}
			graceExhausted = w.Limit.OverdraftPercent > 0
		}
		cand := &session.QuotaLimitError{
			Window:           windowLabelFor(w, lang),
			Group:            w.Group,
			Model:            w.Model,
			Tier:             cmp.Or(w.Limit.ReasonTier, w.Limit.Tier),
			LimitPercent:     lim,
			UsedPercent:      w.Limit.UsedPercent,
			OverdraftPercent: w.Limit.OverdraftPercent,
			GraceExhausted:   graceExhausted,
			UnlockAt:         w.Limit.UnlockAt,
		}
		if worst == nil {
			worst = cand
			continue
		}
		if cand.UnlockAt > worst.UnlockAt {
			worst = cand
		}
	}
	if worst == nil {
		return nil
	}
	worst.Text = worst.Notice(lang, now)
	return worst
}

func (s *Server) onQuotaUpdated(q api.AgentQuota) {
	if s.m == nil || len(s.quotaLimitRules()) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.checkRunningOverdrafts(ctx, q.Agent)
}

func (s *Server) onQuotaLimitsChanged() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.checkRunningOverdrafts(ctx, "")
	if s.relay != nil {
		s.relay.WakeQuotaBacks(func(sessionID, payer, via string, continuation bool) bool {
			return s.checkSessionQuotaLimit(ctx, sessionID, "", payer, via, continuation) == nil
		})
	}
}

// checkRunningOverdrafts inspects every locally running turn (optionally scoped to one agent),
// updates live overdraft state, and gracefully stops any turn that reaches limit + overdraftPercent.
func (s *Server) checkRunningOverdrafts(ctx context.Context, onlyAgent api.Agent) {
	if s.m == nil {
		return
	}
	rules := s.quotaLimitRules()
	running := s.m.RunningTurns()
	active := make(map[string]bool, len(running))
	for _, rt := range running {
		active[rt.Session] = true
	}
	// Prune finished sessions from overdraft map.
	s.overdraftMu.Lock()
	for id := range s.overdrafts {
		if !active[id] {
			delete(s.overdrafts, id)
		}
	}
	s.overdraftMu.Unlock()

	if len(rules) == 0 || len(running) == 0 {
		return
	}
	now := time.Now()
	for _, rt := range running {
		if onlyAgent != "" && rt.Agent != onlyAgent {
			continue
		}
		aq, err := s.m.QuotaOf(rt.Session)
		if err != nil || aq == nil || len(aq.Windows) == 0 {
			continue
		}
		tier := s.tierOfPayer(rt.Who, rt.Via)
		snap := api.Quota{Agents: []api.AgentQuota{*aq}}
		snap.Agents[0].Windows = slices.Clone(aq.Windows)
		if err := s.annotateQuota(ctx, &snap, now, tier, nil, false, ""); err != nil {
			continue
		}
		ag := snap.Agents[0]
		var anyBreach, anyHardCut bool
		var hardCutGrace bool
		var hardCutTier string
		var hardCutCap *int
		var maxUnlock int64
		var bestOver float64
		var bestWinKey string
		for _, w := range ag.Windows {
			if !windowAppliesToModel(w, rt.Model, ag.Provider, ag.Windows) {
				continue
			}
			rule, hasRule := matchQuotaRule(rules, ag.Agent, ag.Provider, ag.Account, w)
			if !hasRule || w.Limit == nil || w.Limit.Phase == "ok" {
				continue
			}
			anyBreach = true
			over := math.Max(w.Limit.OverPercent, math.Max(0, w.Limit.UsedPercent-*w.Limit.LimitPercent))
			if over >= bestOver {
				bestOver = over
				bestWinKey = windowKeyOf(ag.Agent, ag.Provider, ag.Account, w)
			}
			if w.Limit.UnlockAt > maxUnlock {
				maxUnlock = w.Limit.UnlockAt
			}
			if over >= float64(rule.OverdraftPercent)-1e-9 {
				anyHardCut = true
				if rule.OverdraftPercent > 0 {
					hardCutGrace = true
				} else if !hardCutGrace && hardCutCap == nil {
					hardCutTier = cmp.Or(w.Limit.ReasonTier, w.Limit.Tier)
					if w.Limit.LimitPercent != nil {
						c := int(math.Round(*w.Limit.LimitPercent))
						hardCutCap = &c
					}
				}
			}
		}
		if !anyBreach {
			s.overdraftMu.Lock()
			delete(s.overdrafts, rt.Session)
			s.overdraftMu.Unlock()
			continue
		}
		if !anyHardCut {
			s.overdraftMu.Lock()
			if s.overdrafts == nil {
				s.overdrafts = map[string]sessionOverdraft{}
			}
			s.overdrafts[rt.Session] = sessionOverdraft{
				windowKey:   bestWinKey,
				overPercent: bestOver,
				turn:        rt.Turn,
			}
			s.overdraftMu.Unlock()
			continue
		}
		// Hard cut: only interrupt once per turn.
		s.overdraftMu.Lock()
		prev := s.overdrafts[rt.Session]
		alreadyCut := prev.hardCut && prev.turn == rt.Turn && rt.Turn != ""
		if s.overdrafts == nil {
			s.overdrafts = map[string]sessionOverdraft{}
		}
		s.overdrafts[rt.Session] = sessionOverdraft{
			windowKey:   bestWinKey,
			overPercent: bestOver,
			hardCut:     true,
			turn:        rt.Turn,
		}
		s.overdraftMu.Unlock()
		if alreadyCut {
			continue
		}
		s.logf("server: quota hard-cut interrupting %s (turn %s, unlock %d)", rt.Session, rt.Turn, maxUnlock)
		s.m.EmitQuotaLimitNotice(rt.Session, rt.Turn, maxUnlock, rt.Who, rt.Via, hardCutGrace, hardCutTier, hardCutCap)
		if err := s.m.Interrupt(ctx, rt.Session); err != nil {
			s.logf("server: quota hard-cut interrupt %s: %v", rt.Session, err)
		}
	}
}
