package server

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

// The same turns are hosted at one Iridium and used at another. A cached read, even after
// disconnect, must respect the receiving Iridium's app/login filters just as a local read does.
func TestLinkedUsageScopes(t *testing.T) {
	t.Parallel()
	server, cfg, work := setupWith(t, func(o *session.Options) {
		quotas := `[{"agent":"claude","windows":[{"group":"session","percent":10}]},{"agent":"codex","windows":[{"group":"weekly","percent":75}]}]`
		if err := os.WriteFile(filepath.Join(o.Config.StatePath(), "quota.json"), []byte(quotas), 0600); err != nil {
			t.Fatal(err)
		}
	})
	a, b := serveLive(t, server, cfg, work, nil), start(t)
	bot := b.newApp("usage reader")
	rm, _ := pairBoth(t, a, b)
	link := a.s.links.List()[0]
	peer := link.App
	if peer == "" {
		t.Fatal("missing reverse app")
	}
	add := func(s *Server, sessionID, channel, terminal, model string, n int) {
		t.Helper()
		err := s.st.AddUsage(store.Usage{Session: sessionID, Channel: channel, Terminal: terminal, Agent: "claude", Model: model, Input: n})
		if err != nil {
			t.Fatal(err)
		}
	}
	for key, value := range map[string]string{session.DrivenKey + "running": peer + "/running", droveKey("closed"): peer, session.DrivenKey + "other": "another/other"} {
		if err := a.s.st.Keep(key, value); err != nil {
			t.Fatal(err)
		}
	}

	// The active session matches both markers. The last row is a different peer's session
	// visiting the shared channel; a single turn can only be exported once.
	add(a.s, "running", peer+"/room", peer+"/"+bot.App.ID+"/login", "active", 2)
	add(a.s, "closed", "", peer, "closed", 3)
	add(a.s, "own", peer+"/room", "alice", "shared", 5)
	add(a.s, "own", "local-room", peer+"/visitor", "local", 7)
	add(a.s, "other", peer+"/room", "another/someone", "other", 11)
	add(b.s, "local", "room", bot.App.ID, "here", 13)

	if !b.s.refreshPeerUsage(t.Context(), rm, true) {
		t.Fatal("could not read the peer snapshot over the link")
	}
	read := func(l *live, who, query string) api.Usage {
		t.Helper()
		var u api.Usage
		l.want(200, who, "GET", "/v1/internal/usage?"+query, nil, &u)
		return u
	}
	check := func(u api.Usage, want map[string]int64) {
		t.Helper()
		got := map[string]int64{}
		for _, r := range u.Rows {
			got[r.Model] += r.Input
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("usage by model: got %v, want %v", got, want)
		}
	}

	check(read(a, "web", ""), map[string]int64{"active": 2, "closed": 3, "shared": 5, "local": 7, "other": 11})
	check(read(a, "web", "scope=used"), map[string]int64{"local": 7})
	check(read(b, "web", "scope=agents"), map[string]int64{"here": 13})
	want := map[string]int64{"active": 2, "closed": 3, "shared": 5, "here": 13}
	for _, query := range []string{"scope=used", "scope=used&days=1&by=hour", "scope=used&days=30&by=weekhour"} {
		u := read(b, "web", query)
		check(u, want)
		if !u.HasCrossNode || len(u.StaleNodes) != 0 {
			t.Fatalf("online scope: cross=%t stale=%+v", u.HasCrossNode, u.StaleNodes)
		}
		if len(u.PeerQuotas) != 1 || u.PeerQuotas[0].ID != rm.App || len(u.PeerQuotas[0].Agents) != 1 || u.PeerQuotas[0].Agents[0].Agent != api.AgentClaude {
			t.Fatalf("quota should include only the offered kind: %+v", u.PeerQuotas)
		}
		for _, row := range u.Rows {
			switch row.Model {
			case "active":
				if row.Terminal != bot.App.ID+"/login" || row.Via != bot.App.ID || row.Node != rm.App {
					t.Fatalf("local app login: %+v", row)
				}
			case "shared":
				if row.Terminal != rm.App+"/alice" || row.Via != rm.App {
					t.Fatalf("other node's login: %+v", row)
				}
			}
		}
	}
	if u := read(b, bot.Token, "scope=used"); len(u.PeerQuotas) != 0 {
		t.Fatalf("app received account quotas: %+v", u.PeerQuotas)
	}
	only := map[string]int64{"active": 2, "here": 13}
	check(read(b, bot.Token, "scope=used"), only)
	check(read(b, "web", "scope=used&app="+bot.App.ID), only)
	for _, q := range []string{"days=31", "by=channel", "channel=room"} {
		b.want(400, "web", "GET", "/v1/internal/usage?scope=used&"+q, nil, nil)
	}

	a.s.links.Close()
	// Forget the in-memory copy: the disconnected server must render from the persisted snapshot.
	b.s.usagePeers.Delete(rm.App)
	u := read(b, "web", "scope=used")
	check(u, want)
	if len(u.PeerQuotas) != 1 || len(u.PeerQuotas[0].Agents) != 1 || u.PeerQuotas[0].Agents[0].Agent != api.AgentClaude {
		t.Fatalf("offline quota: %+v", u.PeerQuotas)
	}
	if len(u.StaleNodes) != 1 || u.StaleNodes[0].ID != rm.App || u.StaleNodes[0].At <= 0 {
		t.Fatalf("offline snapshot: %+v", u.StaleNodes)
	}
	check(read(b, bot.Token, "scope=used"), only)
}

// A peer's UTC hour near midnight belongs to different local days at the consuming servers.
func TestPeerUsageLocalBuckets(t *testing.T) {
	for _, tt := range []struct {
		zone, day, hour, week string
		offset                int
	}{
		{"LA", "2026-12-06", "2026-12-06T08", "7T08", -8},
		{"Taipei", "2026-12-07", "2026-12-07T00", "1T00", 8},
	} {
		t.Run(tt.zone, func(t *testing.T) {
			loc := time.FixedZone(tt.zone, tt.offset*3600)
			now := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC).In(loc)
			for by, expected := range map[string]string{"": tt.day, "hour": tt.hour, "weekhour": tt.week} {
				w := usagePeriod(now, 7, by)
				r := api.UsageRow{Day: "2026-12-06T16"}
				if !w.rebucket(&r) || r.Day != expected {
					t.Errorf("%q bucket: got %q, want %q", by, r.Day, expected)
				}
				r.Day = w.since.UTC().Add(-time.Hour).Format(usageHour)
				if w.rebucket(&r) {
					t.Errorf("%q included a bucket before the range", by)
				}
			}
		})
	}
}

// A configured link enables the switch before any turns. A peer that offers nothing and has
// never connected supplies no snapshot and should not be listed as an offline source.
func TestUsageScopeWithUnusedLink(t *testing.T) {
	t.Parallel()
	b := start(t)
	read := func() api.Usage {
		var u api.Usage
		b.want(200, "web", "GET", "/v1/internal/usage?scope=used&by=hour&days=1", nil, &u)
		return u
	}
	if read().HasCrossNode {
		t.Fatal("scope switch on a standalone server")
	}
	info, _, err := b.s.gate().CreateApp("unused peer", gate.TypeIridium)
	if err != nil {
		t.Fatal(err)
	}
	if u := read(); !u.HasCrossNode || len(u.StaleNodes) != 0 {
		t.Fatalf("unused link: %+v", u)
	}
	b.s.shared(info.ID, []string{"claude"})
	if u := read(); !slices.ContainsFunc(u.StaleNodes, func(n api.UsageNode) bool { return n.ID == info.ID && n.At == 0 }) {
		t.Fatalf("missing uncached peer: %+v", u.StaleNodes)
	}
}
