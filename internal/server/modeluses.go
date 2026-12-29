package server

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
)

func (s *Server) modelUses(w http.ResponseWriter, r *http.Request) {
	if _, _, far := s.remoteID(r.URL.Query().Get("channel")); far && s.nodeAsk(w, r, "/v1/internal/model-uses") {
		return
	}
	entries := s.recentKindUses(r.Context(), s.memberOf(callerOf(r)))
	if r.URL.Query().Get("used") == "kinds" {
		out := map[string]int64{}
		for _, u := range entries {
			if u.Node != "" && !u.Hidden {
				key := u.Node + "/" + string(u.Agent)
				out[key] = max(out[key], u.Used)
			}
		}
		reply(w, 200, out)
		return
	}
	reply(w, 200, entries)
}

const (
	kindUsePrefix  = "kinduse:"
	kindHidePrefix = "kindhide:"
)

func kindUseKey(who, node string, agent api.Agent, model string) string {
	scope := cmp.Or(node, "local")
	slot := cmp.Or(model, "default")
	return kindUsePrefix + who + ":" + scope + ":" + string(agent) + ":" + slot
}

func kindHideKey(who, node string, agent api.Agent, model string) string {
	scope := cmp.Or(node, "local")
	slot := cmp.Or(model, "default")
	return kindHidePrefix + who + ":" + scope + ":" + string(agent) + ":" + slot
}

func (s *Server) noteKindUse(who string, u api.KindUse) bool {
	if who == "" || u.Agent == "" {
		return false
	}
	if u.Model == "default" {
		u.Model = ""
	}
	if u.Used == 0 {
		u.Used = time.Now().UnixMilli()
	}
	if u.Avatar == "" && u.Node == "" && u.Model != "" {
		u.Avatar = s.modelFaceURL(u.Agent, u.Model)
	}
	_ = s.st.ForgetKept(kindHideKey(who, u.Node, u.Agent, u.Model))
	key := kindUseKey(who, u.Node, u.Agent, u.Model)
	b, err := json.Marshal(u)
	if err != nil {
		return false
	}
	if err := s.st.Keep(key, string(b)); err != nil {
		s.logf("server: kind use %s: %v", key, err)
		return false
	}
	return true
}

func (s *Server) modelUseDelete(w http.ResponseWriter, r *http.Request) {
	who := s.memberOf(callerOf(r))
	if who == "" {
		refuse(w, fault.BadRequest, "no caller")
		return
	}
	q := r.URL.Query()
	node := strings.TrimSpace(q.Get("node"))
	agent := api.Agent(strings.TrimSpace(q.Get("agent")))
	model := strings.TrimSpace(q.Get("model"))
	if model == "default" {
		model = ""
	}
	now := time.Now().UnixMilli()
	if agent == "" {
		refuse(w, fault.BadRequest, "agent required")
		return
	}
	if err := s.st.ForgetKept(kindUseKey(who, node, agent, model)); err != nil {
		s.error(w, r, err)
		return
	}
	hideKey := kindHideKey(who, node, agent, model)
	marker := api.KindUse{Node: node, Agent: agent, Model: model, Hidden: true, Used: now}
	b, err := json.Marshal(marker)
	if err != nil {
		s.error(w, r, err)
		return
	}
	if err := s.st.Keep(hideKey, string(b)); err != nil {
		s.error(w, r, err)
		return
	}
	s.hub.Set("modeluses", s.modelUsesSeq.Add(1))
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// recentKindUses returns a person's recent agent launch configurations, combining
// explicitly saved snapshots with a backfill from existing local and linked-node sessions opened
// by that person (so models, efforts and avatars used before this snapshot existed are restored),
// followed by Hidden tombstones for cards explicitly removed from the recommended hand.
func (s *Server) recentKindUses(ctx context.Context, who string) []api.KindUse {
	if who == "" {
		return []api.KindUse{}
	}
	hiddenKinds := map[string]bool{}
	var hiddenList []api.KindUse
	if kept, err := s.st.KeptUnder(kindHidePrefix + who + ":"); err == nil {
		for _, raw := range kept {
			var u api.KindUse
			if json.Unmarshal([]byte(raw), &u) != nil || !u.Hidden {
				continue
			}
			if u.Model == "default" {
				u.Model = ""
			}
			if u.Agent != "" {
				hiddenKinds[kindUseKey(who, u.Node, u.Agent, u.Model)] = true
			}
			hiddenList = append(hiddenList, u)
		}
	}

	byKey := map[string]api.KindUse{}
	merge := func(u api.KindUse) {
		if u.Agent == "" {
			return
		}
		if u.Model == "default" {
			u.Model = ""
		}
		k := kindUseKey(who, u.Node, u.Agent, u.Model)
		if hiddenKinds[k] {
			return
		}
		if cur, ok := byKey[k]; ok {
			if u.Used > cur.Used {
				if u.Avatar == "" {
					u.Avatar = cur.Avatar
				}
				if u.Effort == "" {
					u.Effort = cur.Effort
				}
				if u.Preset == "" {
					u.Preset = cur.Preset
				}
				if u.Attach == "" {
					u.Attach = cur.Attach
				}
				byKey[k] = u
			} else {
				if cur.Avatar == "" && u.Avatar != "" {
					cur.Avatar = u.Avatar
					byKey[k] = cur
				}
			}
			return
		}
		byKey[k] = u
	}

	faces := s.knownFaces()
	if kept, err := s.st.KeptUnder(kindUsePrefix + who + ":"); err == nil {
		for _, raw := range kept {
			var u api.KindUse
			if json.Unmarshal([]byte(raw), &u) == nil && u.Agent != "" {
				u.Avatar = ""
				if u.Node == "" {
					u.Avatar = modelFaceURLIn(faces, u.Agent, u.Model)
				}
				merge(u)
			}
		}
	}

	// Include sessions opened before recent model snapshots were recorded.
	owned := func(id string) bool {
		op, ok := s.openerOf(id)
		return ok && s.memberOf(caller{Identity: op}) == who
	}

	if list, err := s.m.List(ctx); err == nil {

		for _, x := range list {
			if x.Channel || x.Subagent || x.Node != "" || x.Agent == "" || !owned(x.ID) {
				continue
			}
			st, err := s.ss.State(x.ID)
			if err != nil || st == nil {
				continue
			}
			model := cmp.Or(st.Pick, st.Model)
			if !api.KnownModel(model) {
				model = ""
			}
			avatar := modelFaceURLIn(faces, x.Agent, model)
			merge(api.KindUse{
				Agent:  x.Agent,
				Model:  model,
				Effort: cmp.Or(st.Effort, st.EffortNow),
				Preset: st.Preset,
				Avatar: avatar,
				Used:   max(x.CreatedAt, x.UpdatedAt),
			})
		}
	}

	// Backfill from existing linked-node (far) sessions opened by this person.
	if farRows, err := s.st.KeptUnder(farPrefix); err == nil {
		for k, raw := range farRows {
			id, ok := strings.CutPrefix(k, farPrefix)
			if !ok || id == "" || !owned(id) {
				continue
			}
			var row farRow
			if json.Unmarshal([]byte(raw), &row) != nil || row.App == "" || row.Login == "" {
				continue
			}
			var st *api.SessionState
			if live, ok := s.far.FarLast(id); ok && live != nil {
				st = live
			} else if saved := s.st.Kept(farStatePrefix + id); saved != "" {
				var cp api.SessionState
				if json.Unmarshal([]byte(saved), &cp) == nil {
					st = &cp
				}
			}
			if st == nil || st.Channel || st.Subagent {
				continue
			}
			model := cmp.Or(st.Pick, st.Model)
			if !api.KnownModel(model) {
				model = ""
			}
			merge(api.KindUse{
				Node:   row.App,
				Agent:  api.Agent(row.Login),
				Model:  model,
				Effort: cmp.Or(st.Effort, st.EffortNow),
				Preset: st.Preset,

				Used: max(st.CreatedAt, st.UpdatedAt),
			})
		}
	}

	out := make([]api.KindUse, 0, len(byKey)+len(hiddenList))
	for _, u := range byKey {
		out = append(out, u)
	}
	slices.SortFunc(out, func(a, b api.KindUse) int {
		if b.Used != a.Used {
			return cmp.Compare(b.Used, a.Used)
		}
		if a.Node != b.Node {
			return cmp.Compare(a.Node, b.Node)
		}
		if a.Agent != b.Agent {
			return cmp.Compare(a.Agent, b.Agent)
		}
		return cmp.Compare(a.Model, b.Model)
	})
	slices.SortFunc(hiddenList, func(a, b api.KindUse) int {
		if a.Node != b.Node {
			return cmp.Compare(a.Node, b.Node)
		}
		if a.Agent != b.Agent {
			return cmp.Compare(a.Agent, b.Agent)
		}
		return cmp.Compare(a.Model, b.Model)
	})
	return append(out, hiddenList...)
}
