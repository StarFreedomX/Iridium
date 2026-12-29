package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

func (s *Server) quota(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	tier := s.tierOfCaller(c)
	switch r.URL.Query().Get("scope") {
	case "", "agents":
		out := s.m.Quota()
		if err := s.annotateQuota(r.Context(), &out, time.Now(), tier, nil, true, ""); err != nil {
			s.error(w, r, err)
			return
		}
		reply(w, http.StatusOK, out)
		return
	case "used":
	default:
		refuse(w, fault.BadRequest, "scope is agents or used")
		return
	}

	_, offset, err := usageClock(r)
	if err != nil {
		refuse(w, fault.BadRequest, err.Error())
		return
	}
	belongs := func(terminal, _ string) bool { return s.ownUsage(terminal) }
	if !s.nonGuest(c) {
		self := s.oneID(c.ID())
		belongs = func(terminal, _ string) bool { return s.oneID(terminal) == self }
	}
	out := s.m.Quota()
	err = s.annotateQuota(r.Context(), &out, time.Now().In(time.FixedZone("", offset)), tier, belongs, true, "")
	if err != nil {
		s.error(w, r, err)
		return
	}
	apps, _ := s.quotaPeers(c)
	got := readPeers(r.Context(), s, apps, func(rm *sessions.Remote) bool { return rm.Has("PeerQuota") }, func(ctx context.Context, rm *sessions.Remote) (api.Quota, error) {
		return rm.PeerQuota(ctx, offset)
	})
	for i, q := range got {
		if q != nil {
			for _, agent := range q.Agents {
				agent.Node = apps[i]
				out.Agents = append(out.Agents, agent)
			}
		}
	}
	reply(w, http.StatusOK, out)
}

// quotaStart is the start of the quota window's active span. When w.ResetsAt is in the future,
// use the exact ResetsAt - span boundary so pre-reset usage from earlier in the same day or hour
// does not bleed into the post-reset window.
func quotaStart(w api.QuotaWindow, now time.Time) (int64, bool) {
	hasReset := w.ResetsAt > now.UnixMilli()
	end := now
	if hasReset {
		end = time.UnixMilli(w.ResetsAt).In(now.Location())
	}
	switch w.Group {
	case "session":
		if hasReset {
			return end.Add(-5 * time.Hour).UnixMilli(), true
		}
		t := end.Add(-5 * time.Hour)
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location()).UnixMilli(), true
	case "daily":
		if hasReset {
			return end.Add(-24 * time.Hour).UnixMilli(), true
		}
		t := end.Add(-24 * time.Hour)
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location()).UnixMilli(), true
	case "weekly":
		if hasReset {
			return end.Add(-7 * 24 * time.Hour).UnixMilli(), true
		}
		return time.Date(now.Year(), now.Month(), now.Day()-6, 0, 0, 0, 0, now.Location()).UnixMilli(), true
	case "monthly":
		u := end.UTC()
		last := time.Date(u.Year(), u.Month(), 0, 0, 0, 0, 0, time.UTC).Day()
		t := time.Date(u.Year(), u.Month()-1, min(u.Day(), last), u.Hour(), u.Minute(), u.Second(), u.Nanosecond(), time.UTC)
		if hasReset {
			return t.UnixMilli(), true
		}
		t = t.In(now.Location())
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()).UnixMilli(), true
	default:
		return 0, false
	}
}

// quotaModel folds model names the same way as the UI's window matcher.
func quotaModel(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(s))
}

func quotaHasDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			return true
		}
	}
	return false
}

func quotaAllowedTail(rest string) bool {
	if rest == "" {
		return true
	}
	switch rest {
	case "low", "medium", "high", "xhigh", "max", "minimal", "off":
		return true
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return false
		}
	}
	return true
}

// quotaModelMatches checks whether folded model matches folded window token name, mapping
// Antigravity's Orchestrator models to Gemini and preventing prefix collisions between versioned
// SKUs (e.g. gpt53codex vs gpt53codexspark).
func quotaModelMatches(model, token string) bool {
	if token == "" || model == "" {
		return false
	}
	if token == "gemini" && strings.Contains(model, "orchestrator") {
		return true
	}
	if !quotaHasDigit(token) {
		return strings.Contains(model, token)
	}
	for off := 0; off <= len(model)-len(token); {
		idx := strings.Index(model[off:], token)
		if idx < 0 {
			return false
		}
		pos := off + idx
		if quotaAllowedTail(model[pos+len(token):]) {
			return true
		}
		off = pos + 1
	}
	return false
}
