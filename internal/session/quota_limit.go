package session

import (
	"cmp"
	"fmt"
	"math"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
)

// QuotaLimitError reports that starting a new turn would exceed a Master-configured
// subscription quota limit on this node.
type QuotaLimitError struct {
	Window           string
	Group            string
	Model            string
	Tier             string  // "basic" | "admin" | "all"
	LimitPercent     float64 // real effective cap
	UsedPercent      float64 // real used percent compared against LimitPercent
	OverdraftPercent int
	UnlockAt         int64  // Unix ms (0 if unknown)
	Text             string // localized notice text formatted by the server
}

func (e *QuotaLimitError) Error() string {
	if e.Text != "" {
		return e.Text
	}
	return e.Notice("en", time.Now())
}

func (e *QuotaLimitError) Unwrap() error {
	return fault.New(fault.QuotaLimit, e.Error())
}

// Notice formats a concise written-register notice for a blocked new turn using an absolute
// recovery clock time (matching relay.formatResetTime so stored channel notices never rot).
func (e *QuotaLimitError) Notice(lang string, now time.Time) string {
	lim := int(math.Round(e.LimitPercent))
	at := FormatQuotaClock(e.UnlockAt, now)
	if lang == "en" {
		tier := tierLabelEn(e.Tier)
		head := fmt.Sprintf("%s limit %d%% reached", tier, lim)
		if e.Window != "" {
			head = fmt.Sprintf("%s · %s", e.Window, head)
		}
		if at != "" {
			return fmt.Sprintf("%s, resumes at %s", head, at)
		}
		return head
	}
	tier := tierLabelZh(e.Tier)
	head := fmt.Sprintf("已达%s上限 %d%%", tier, lim)
	if e.Window != "" {
		head = fmt.Sprintf("%s · %s", e.Window, head)
	}
	if at != "" {
		return fmt.Sprintf("%s，%s 恢复", head, at)
	}
	return head
}


func tierLabelZh(tier string) string {
	switch tier {
	case "basic":
		return "成员"
	case "admin":
		return "管理员"
	default:
		return "全部"
	}
}

func tierLabelEn(tier string) string {
	switch tier {
	case "basic":
		return "Member"
	case "admin":
		return "Admin"
	default:
		return "Total"
	}
}

// FormatQuotaClock formats ms in the same absolute clock style as relay.formatResetTime
// ("15:04 UTC+8" today, "01-02 15:04 UTC+8" on another day).
func FormatQuotaClock(ms int64, now time.Time) string {
	if ms <= 0 {
		return ""
	}
	t := time.UnixMilli(ms).In(now.Location())
	_, offset := t.Zone()
	zone := "UTC"
	if offset != 0 {
		sign := "+"
		if offset < 0 {
			sign = "-"
			offset = -offset
		}
		h, m := offset/3600, (offset%3600)/60
		if m != 0 {
			zone = fmt.Sprintf("UTC%s%d:%02d", sign, h, m)
		} else {
			zone = fmt.Sprintf("UTC%s%d", sign, h)
		}
	}
	if t.Year() == now.Year() && t.Month() == now.Month() && t.Day() == now.Day() {
		return fmt.Sprintf("%s %s", t.Format("15:04"), zone)
	}
	return fmt.Sprintf("%s %s", t.Format("01-02 15:04"), zone)
}

// QuotaStopReason returns the fixed machine-readable channel event reason code for a turn stopped
// by a local Master quota limit: "quota_grace" when grace > 0%, or "quota_limit" when grace == 0%.
func QuotaStopReason(grace bool) string {
	if grace {
		return "quota_grace"
	}
	return "quota_limit"
}

// FormatQuotaStopText returns the fallback plain-text stop description (used in stored message text
// for CLI/Satori/agents; the web UI localizes directly from the structured event fields).
func FormatQuotaStopText(grace bool, tier string, capPct *int, lang string) string {
	if grace {
		if lang == "en" {
			return "reached task grace · turn stopped"
		}
		return "已达任务宽限 · 回合已停止"
	}
	if tier != "" && capPct != nil {
		if lang == "en" {
			return fmt.Sprintf("reached %s limit %d%% · turn stopped", tierLabelEn(tier), *capPct)
		}
		return fmt.Sprintf("已达%s上限 %d%% · 回合已停止", tierLabelZh(tier), *capPct)
	}
	if lang == "en" {
		return "reached quota limit · turn stopped"
	}
	return "已达额度上限 · 回合已停止"
}

// RunningTurn describes a locally hosted session currently executing a turn.
type RunningTurn struct {
	Session string
	Agent   api.Agent
	Model   string
	Account string
	Who     string
	Via     string
	Input   string
	Turn    string
}

// SetOnQuota registers a callback invoked asynchronously whenever a quota snapshot updates.
func (m *Manager) SetOnQuota(fn func(api.AgentQuota)) {
	m.onQuota.Store(&fn)
}

// EmitQuotaLimitNotice broadcasts a NoticeQuota for a turn stopped by a local Master quota limit,
// carrying the original payer and structured stop metadata so Relay emits one unified notice with
// a fixed reason code and schedules auto-resume tagged as QuotaLimit.
func (m *Manager) EmitQuotaLimitNotice(id, turn string, resets int64, payer, via string, grace bool, tier string, capPct *int) {
	var capCopy *int
	if capPct != nil {
		v := *capPct
		capCopy = &v
	}
	m.notify(Notice{
		Session:    id,
		Kind:       NoticeQuota,
		Turn:       turn,
		Resets:     resets,
		QuotaLimit: true,
		QuotaGrace: grace,
		QuotaTier:  tier,
		QuotaCap:   capCopy,
		From:       payer,
		Via:        via,
	})
}

// IsRunning reports whether a locally hosted session currently has an active turn (so steer messages join it).
func (m *Manager) IsRunning(id string) bool {
	h, err := m.get(id)
	if err != nil || h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.live && !h.starting && h.turn != agent.Idle
}

// ActiveModel returns the model currently configured or last used by a locally hosted session.
func (m *Manager) ActiveModel(id string) string {
	h, err := m.get(id)
	if err != nil || h == nil {
		return ""
	}
	h.mu.Lock()
	model := cmp.Or(h.model, h.pick, h.ran)
	h.mu.Unlock()
	if model == "" && m.o.Store != nil {
		model = m.o.Store.LastModel(id)
	}
	return model
}

// RunningTurns returns all locally hosted sessions (Machine == "") currently executing a turn.
func (m *Manager) RunningTurns() []RunningTurn {
	hs := m.all()
	var out []RunningTurn
	for _, h := range hs {
		h.mu.Lock()
		running := h.live && !h.starting && h.turn != agent.Idle && h.meta.Machine == ""
		if !running {
			h.mu.Unlock()
			continue
		}
		ag := h.meta.Agent
		model := cmp.Or(h.model, h.pick, h.ran)
		account := h.account
		from, login, input := h.turnFrom, h.turnLogin, h.turnInput
		if from == "" {
			h.restoreLastLocked()
			from, login = h.lastFrom, h.lastLogin
		}
		h.mu.Unlock()
		if model == "" && m.o.Store != nil {
			model = m.o.Store.LastModel(h.id)
		}
		who, via := m.payer(h.id, from, login, input)
		m.wmu.Lock()
		turn := m.turns.now[h.id]
		m.wmu.Unlock()
		out = append(out, RunningTurn{
			Session: h.id,
			Agent:   ag,
			Model:   model,
			Account: account,
			Who:     who,
			Via:     via,
			Input:   input,
			Turn:    turn,
		})
	}
	return out
}
