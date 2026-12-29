package server

import (
	"context"
	"encoding/json"

	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/agentcolor"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/route"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

func (s *Server) colorPreviewGet(w http.ResponseWriter, r *http.Request) {
	if s.nodeAsk(w, r, "/v1/internal/color-preview") {
		return
	}
	q := r.URL.Query()
	used := map[api.Color]bool{}
	for part := range strings.SplitSeq(q.Get("used"), ",") {
		if color, ok := api.ParseColor(part); ok && color != "" {
			used[color] = true
		}
	}
	scope := q.Get("channel")
	if link, _, ok := s.turnLink(callerOf(r)); ok {
		scope = agentcolor.LinkScope(link.App, scope, "")
	}
	color, err := s.agentColors.Preview(scope, used)
	if err != nil {
		s.error(w, r, err)
		return
	}
	reply(w, http.StatusOK, api.ColorPreview{Color: color})
}

// Only the tags, not the members' identities, travel to a linked node.
func (s *Server) usedChannelAgentColors(ch string) map[api.Color]bool {
	ids := s.ch.Agents(ch)
	used := make(map[api.Color]bool, len(ids))
	for _, id := range ids {
		if c := s.agentColor(id, nil); c != "" {
			used[c] = true
		}
	}
	return used
}

// agentColor is an agent session's colour tag: its last state when run by another Iridium, else
// its tag stored here.
func (s *Server) agentColor(id string, over map[string]store.Overlay) api.Color {
	if s.far != nil {
		if st, ok := s.far.FarLast(id); ok {
			if st != nil {
				return st.Color
			}
			s.warmFarState(s.far.Far(id), id)
			return ""
		}
	}
	if over != nil {
		return api.Color(over[id].Color)
	}
	return s.agentColors.Get(id)
}

// A tag follows the agent across its channels. Hold those channels until
// PatchAgent publishes the change so competing edits see the new colour.
func (s *Server) prepareRecolor(ctx context.Context, c caller, id string, raw api.Color, patch *sessions.AgentPatch) (func(), error) {
	channels := s.ch.Of(id)
	scopes := channels
	var call route.Call
	if c.session == id {
		call, _ = s.route.WorkChannel(id)
		if call.Ir != "" && call.Channel != "" {
			scopes = append(slices.Clip(scopes), agentcolor.LinkScope(call.Ir, call.Channel, ""))
		}
	}
	unlock := s.agentColors.Lock(scopes...)
	current := s.agentColor(id, nil)
	if raw != "" && raw != current {
		patch.UsedColors = s.usedPeerAgentColors(ctx, id, channels, call)
	}
	color, err := agentcolor.CheckChoice(raw, patch.UsedColors)
	if err != nil {
		unlock()
		return nil, err
	}
	if color != current {
		patch.Color = &color
	}
	return unlock, nil
}

func (s *Server) usedPeerAgentColors(ctx context.Context, id string, channels []string, call route.Call) map[api.Color]bool {
	used := map[api.Color]bool{}
	for _, ch := range channels {
		for _, other := range s.ch.Agents(ch) {
			if other != id {
				if color := s.agentColor(other, nil); color != "" {
					used[color] = true
				}
			}
		}
	}
	// A remote turn reads its channel as the agent over the existing turn link.
	if call.Ir == "" || call.Channel == "" {
		return used
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	data, err := s.callerDo(ctx, id, call.Ir, http.MethodGet, "/v1/internal/channels/"+url.PathEscape(call.Channel)+"/members", nil)
	var members api.ChannelMembers
	if err != nil || json.Unmarshal(data, &members) != nil {
		return used
	}
	for _, m := range members.Members {
		if m.Session != id && m.Color != "" {
			used[m.Color] = true
		}
	}
	return used
}
