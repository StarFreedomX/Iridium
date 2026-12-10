package server

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

const peerUsageDays = 30

// usageOwners resolves one consumer per row. A driven session's peer takes precedence;
// otherwise a shared channel is qualified by its peer. Both use this node's namespace.
type usageOwners struct {
	sessions map[string]string
	nodes    map[string]bool
}

func (s *Server) usageOwners(nodes []api.UsageNode) (usageOwners, error) {
	o := usageOwners{sessions: map[string]string{}, nodes: map[string]bool{}}
	for _, node := range nodes {
		o.nodes[node.ID] = true
	}
	for _, prefix := range []string{droveKey(""), session.DrivenKey} {
		rows, err := s.st.KeptUnder(prefix)
		if err != nil {
			return o, err
		}
		for k, value := range rows {
			if prefix == session.DrivenKey {
				peer, _, ok := strings.Cut(value, "/")
				if !ok {
					continue
				}
				value = peer
			}
			if value != "" {
				o.sessions[strings.TrimPrefix(k, prefix)] = value
			}
		}
	}
	return o, nil
}

func (o usageOwners) forTurn(id, channel string) string {
	if peer := o.sessions[id]; peer != "" {
		return peer
	}
	if peer, _, ok := strings.Cut(channel, "/"); ok && o.nodes[peer] {
		return peer
	}
	return ""
}

func (p linkPeer) PeerUsage(ctx context.Context, days int) (sessions.PeerUsage, error) {
	if days < 1 || days > maxUsageDays {
		return sessions.PeerUsage{}, fmt.Errorf("%w: days is 1 to %d", session.ErrBadRequest, maxUsageDays)
	}
	// The authenticated link supplies the peer; the request cannot choose one.
	whose := p.whose()
	owners, err := p.s.usageOwners([]api.UsageNode{{ID: whose}})
	if err != nil {
		return sessions.PeerUsage{}, err
	}
	of := store.UsageOf{Include: func(id, channel string) bool { return owners.forTurn(id, channel) == whose }}
	hour := func(t time.Time) string { return t.UTC().Format(usageHour) }
	since := time.Now().UTC().Truncate(time.Hour).AddDate(0, 0, -(days + 1))
	got, err := p.s.st.UsageBy(since.UnixMilli(), hour, p.s.usagePrice(), of)
	if err != nil {
		return sessions.PeerUsage{}, err
	}
	rows := make([]sessions.PeerUsageRow, 0, len(got))
	for _, u := range got {
		r := sessions.PeerUsageRow{UsageRow: usageRow(u)}
		r.Via = ""
		switch caller, there := strings.CutPrefix(r.Terminal, whose+"/"); {
		case there:
			r.Terminal = caller
			if app, _, ok := strings.Cut(caller, "/"); ok {
				r.Via = app
			}
		case r.Terminal == whose:
			r.Terminal = ""
		default:
			r.FromPeer = true
		}
		rows = append(rows, r)
	}
	out := sessions.PeerUsage{Rows: rows}
	for _, q := range p.s.m.Quota().Agents {
		if slices.ContainsFunc(p.l.Offered, func(o serverlink.Offer) bool { return o.Agent == q.Agent }) {
			out.Quotas = append(out.Quotas, q)
		}
	}
	return out, nil
}

type peerUsageSnapshot struct {
	At int64 `json:"at"`
	sessions.PeerUsage
}

type peerUsageCache struct {
	load     sync.Once
	snapshot atomic.Pointer[peerUsageSnapshot]
	refresh  sync.Mutex
	next     time.Time
	ok       bool
}

func (s *Server) usageCache(id string) *peerUsageCache {
	v, _ := s.usagePeers.LoadOrStore(id, new(peerUsageCache))
	c := v.(*peerUsageCache)
	c.load.Do(func() {
		var snap peerUsageSnapshot
		if raw := s.st.Kept("far-usage:" + id); raw != "" && json.Unmarshal([]byte(raw), &snap) == nil {
			c.snapshot.Store(&snap)
		}
	})
	return c
}

// refreshPeerUsage replaces one complete snapshot. Concurrent readers share an attempt;
// an offline or older peer, a timeout or a failed write leaves the last good snapshot in place.
func (s *Server) refreshPeerUsage(ctx context.Context, rm *sessions.Remote, connect bool) bool {
	if !rm.Supports("PeerUsage") {
		return false
	}
	c := s.usageCache(rm.App)
	c.refresh.Lock()
	defer c.refresh.Unlock()
	if !connect && time.Now().Before(c.next) {
		return c.ok
	}
	if ctx.Err() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	u, err := rm.PeerUsage(ctx, peerUsageDays)
	if err == nil {
		snap := peerUsageSnapshot{At: time.Now().UnixMilli(), PeerUsage: u}
		var b []byte
		if b, err = json.Marshal(snap); err == nil {
			err = s.st.Keep("far-usage:"+rm.App, string(b))
		}
		if err == nil {
			c.snapshot.Store(&snap)
		}
	}
	c.next, c.ok = time.Now().Add(30*time.Second), err == nil
	return c.ok
}

func (s *Server) scopedUsage(ctx context.Context, days int, by string, used bool, only []string) (api.Usage, error) {
	var nodes []api.UsageNode
	for _, e := range s.gate().Access().Endpoints {
		if isNode(e) {
			nodes = append(nodes, api.UsageNode{ID: e.ID, Name: e.Name})
		}
	}
	owners, err := s.usageOwners(nodes)
	if err != nil {
		return api.Usage{}, err
	}
	window := usagePeriod(time.Now(), days, by)
	cross := len(nodes) > 0 || len(owners.sessions) > 0 || (s.links != nil && len(s.links.List()) > 0)
	var of store.UsageOf
	if used {
		of.Include = func(id, channel string) bool { return owners.forTurn(id, channel) == "" }
	}
	out, err := s.usageIn(window, of, only)
	if err != nil {
		return api.Usage{}, err
	}
	out.HasCrossNode = cross
	if !used {
		return out, nil
	}
	fresh := make([]bool, len(nodes))
	var wg sync.WaitGroup
	for i, node := range nodes {
		wg.Go(func() { fresh[i] = s.refreshPeerUsage(ctx, s.far.Remote(node.ID), false) })
	}
	wg.Wait()
	idx := make(map[usageGroup]int, len(out.Rows))
	for i, r := range out.Rows {
		idx[groupOfUsage(r)] = i
	}
	for i, node := range nodes {
		snap := s.usageCache(node.ID).snapshot.Load()
		if snap == nil && !s.far.Remote(node.ID).Online() && len(s.sharesOf(node.ID)) == 0 {
			continue
		}
		visible := false
		if snap != nil {
			node.At = snap.At
			// Like GET internal/quota, account information is only for a manager's whole-server view.
			if len(only) == 0 && len(snap.Quotas) > 0 {
				out.PeerQuotas = append(out.PeerQuotas, api.PeerQuota{ID: node.ID, Name: node.Name, At: snap.At, Agents: snap.Quotas})
			}
			for _, raw := range snap.Rows {
				r := raw.UsageRow
				if raw.FromPeer {
					r.Via = node.ID
					if r.Terminal != "" {
						r.Terminal = node.ID + "/" + r.Terminal
					}
				}
				if len(only) > 0 && !slices.Contains(only, r.Terminal) && !slices.Contains(only, r.Via) {
					continue
				}
				visible = true
				if r.Node == "" {
					r.Node = node.ID
				} else {
					r.Node = node.ID + "/" + r.Node
				}
				if window.rebucket(&r) {
					mergeUsage(&out, idx, r)
					s.nameUsage(&out, r.Terminal)
					s.nameUsage(&out, r.Via)
					s.nameUsage(&out, r.Node)
				}
			}
		}
		if !fresh[i] && (visible || len(only) == 0) {
			out.StaleNodes = append(out.StaleNodes, node)
		}
	}
	return out, nil
}

// rebucket maps an absolute UTC hour into this server's requested local range and grouping.
func (w usageWindow) rebucket(r *api.UsageRow) bool {
	at, err := time.Parse(usageHour, r.Day)
	if err != nil || at.Before(w.since) || !at.Before(w.until) {
		return false
	}
	r.Day = w.bucket(at.In(w.since.Location()))
	return true
}

type usageGroup struct {
	day, terminal, via, node, model string
	agent                           api.Agent
	cli                             bool
}

func groupOfUsage(r api.UsageRow) usageGroup {
	return usageGroup{r.Day, r.Terminal, r.Via, r.Node, r.Model, r.Agent, r.CLI}
}

func mergeUsage(out *api.Usage, index map[usageGroup]int, r api.UsageRow) {
	key := groupOfUsage(r)
	if i, ok := index[key]; ok {
		a := &out.Rows[i]
		a.Input += r.Input
		a.Output += r.Output
		a.CacheRead += r.CacheRead
		a.CacheWrite += r.CacheWrite
		a.CostUSD += r.CostUSD
		a.Turns += r.Turns
		return
	}
	index[key] = len(out.Rows)
	out.Rows = append(out.Rows, r)
}
