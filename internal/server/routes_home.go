package server

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/store"
)

// home is GET /v1/internal/home (api.Home): the home page's numbers for every caller, whatever
// it may see else (kumo, 2026-12-07: 这些东西没什么不能看的): the last 7 days' tokens, the
// quota windows' use, how many computers and logins are online, the version. Sums only, as the
// usage, quota, apps and update routes have them.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	out := api.Home{Days: []api.HomeDay{}, Quota: []api.HomeWindow{}, Version: s.updateState().Current}
	u, err := s.usageOf(7, "", store.UsageOf{})
	if err != nil {
		s.fault(w, err)
		return
	}
	sum := map[string]int64{}
	for _, x := range u.Rows {
		sum[x.Day] += x.Input + x.Output + x.CacheRead + x.CacheWrite
	}
	for _, d := range u.Days {
		out.Days = append(out.Days, api.HomeDay{Day: d, Tokens: sum[d]})
	}
	q := s.m.Quota().Agents
	slices.SortStableFunc(q, func(a, b api.AgentQuota) int { return cmp.Compare(b.At, a.At) })
	for _, a := range q {
		for _, x := range a.Windows {
			out.Quota = append(out.Quota, api.HomeWindow{Agent: a.Agent, Group: x.Group, Model: x.Model, Percent: x.Percent})
		}
	}
	all, err := s.allApps()
	if err != nil {
		s.fault(w, err)
		return
	}
	for _, a := range all.Apps {
		if a.Computer != nil {
			out.Computers++
			if a.Online || a.Host {
				out.ComputersOnline++
			}
		}
	}
	for _, l := range all.Logins {
		if l.Online && (l.ApprovedAt != 0 || l.App == gate.WebApp) {
			out.LoginsOnline++
		}
	}
	reply(w, http.StatusOK, out)
}
