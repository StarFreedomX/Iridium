package session

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
)

// One step asked of a person (kumo, 2026-12-01; docs/app.md "审批"): Claude, a step its auto mode
// denied, runs one command (POST internal/sessions/<id>/confirm) and the process goes to manual
// mode at once, no ask for that first: manual mode asks more of a person, never less. It runs the
// step again; that step is the one approval asked, its card carrying the reason. Answered either
// way (approved: the step runs; refused: it does not), or the turn over first: back to the mode
// it was in.

// AskApproval puts session id's process in manual mode for its next step asked, reason the one
// line the person sees with that step. Claude's alone, live, not in manual mode already.
func (m *Manager) AskApproval(ctx context.Context, id, reason string) (api.ApprovalState, error) {
	h, err := m.get(id)
	if err != nil {
		return api.ApprovalState{}, err
	}
	if h.meta.Agent != api.AgentClaude {
		return api.ApprovalState{}, fmt.Errorf("%w: only Claude has auto mode to step out of", ErrBadRequest)
	}
	reason = oneLine(reason, 300)
	if reason == "" {
		return api.ApprovalState{}, fmt.Errorf("%w: say why: reason", ErrBadRequest)
	}
	h.mu.Lock()
	if !h.live {
		h.mu.Unlock()
		return api.ApprovalState{}, ErrNotLive
	}
	if r := h.rel; r != nil && r.left == 1 && r.reason != "" {
		// Asked already, its step not asked yet: the reason as now.
		r.reason = reason
		h.mu.Unlock()
		return api.ApprovalState{State: "manual", Prev: r.prev}, nil
	}
	if isManual(h.mode) {
		mode := h.mode
		h.mu.Unlock()
		return api.ApprovalState{}, fmt.Errorf("%w: in %s mode already: run the step, it is asked of a person", ErrBadRequest, mode)
	}
	prev := h.mode
	h.mu.Unlock()
	if err := h.drv.SetMode(ctx, releaseMode); err != nil {
		return api.ApprovalState{}, err
	}
	h.mu.Lock()
	busy := h.turn != "" && h.turn != agent.Idle
	h.mode = releaseMode
	h.setRelLocked(&released{prev: prev, at: time.Now(), during: busy, left: 1, reason: reason})
	h.mu.Unlock()
	h.logf("manual mode for one step (from %s mode): %s", prev, reason)
	h.publish()
	m.publishList()
	return api.ApprovalState{State: "manual", Prev: prev}, nil
}

// reasonLocked is the reason a step asked now is shown with: the approval's, for its first step
// (taken: the next is no longer its).
func (h *Hosted) reasonLocked(a *api.Ask) {
	if r := h.rel; r != nil && r.reason != "" && a.Kind == "permission" {
		if a.Description == "" {
			a.Description = r.reason
		}
		r.reason = ""
	}
}

// AskKind is the kind of session id's open ask request, "" if there is none.
func (m *Manager) AskKind(id, request string) string {
	h, err := m.get(id)
	if err != nil {
		return ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if i := slices.IndexFunc(h.asks, func(a api.Ask) bool { return a.RequestID == request }); i >= 0 {
		return h.asks[i].Kind
	}
	return ""
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
