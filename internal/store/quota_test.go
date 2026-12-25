package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A reading is a row where it differs from the one before it, a percent gone back down as well; an
// account's apart from another's.
func TestQuotaReadings(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "iridium.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const minute = int64(60_000)
	base := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC).UnixMilli()
	reset := base + 7*24*60*minute
	add := func(login string, at int64, w api.QuotaWindow) {
		t.Helper()
		w.Group, w.Model = "weekly", "Gemini"
		if err := s.AddQuotaReadings(api.AgentQuota{Agent: api.AgentAgy, PlanType: "pro", At: base + at*minute, Windows: []api.QuotaWindow{w}}, login); err != nil {
			t.Fatal(err)
		}
	}
	read := func(at int64, percent float64, resetsAt int64) {
		t.Helper()
		add("a", at, api.QuotaWindow{Percent: percent, ResetsAt: resetsAt, At: base + at*minute})
	}
	read(0, 0, base+60*minute)
	read(30, 0, base+90*minute) // unused: its reset moves with the clock
	read(31, 1.5, reset)
	read(32, 1.5, reset+1000) // the same reset, told a second later
	read(33, 2.5, reset)
	read(34, 1.5, reset) // back down
	read(35, 2.5, reset)
	read(20, 9, reset)                                                                             // older than the last
	add("a", 36, api.QuotaWindow{Percent: 8, ResetsAt: reset, At: base + 36*minute, Cached: true}) // kept from an earlier read
	add("a", 37, api.QuotaWindow{Percent: 8, ResetsAt: reset})                                     // of an unknown time
	add("a", 38, api.QuotaWindow{Percent: 0, ResetsAt: base + 38*minute, At: base + 37*minute})    // its reset passed
	add("b", 39, api.QuotaWindow{Percent: 2.5, ResetsAt: reset, At: base + 39*minute})             // another account
	read(40, 2.5, reset+24*60*minute)                                                              // reset, as much used again
	type row struct {
		login   string
		at      int64
		percent float64
	}
	rows := func() (out []row) {
		t.Helper()
		got, err := s.db.Query(`SELECT login, (at - ?) / ?, percent FROM quota_readings ORDER BY at`, base, minute)
		if err != nil {
			t.Fatal(err)
		}
		defer got.Close()
		for got.Next() {
			var r row
			if err := got.Scan(&r.login, &r.at, &r.percent); err != nil {
				t.Fatal(err)
			}
			out = append(out, r)
		}
		return out
	}
	want := []row{{"a", 0, 0}, {"a", 31, 1.5}, {"a", 33, 2.5}, {"a", 34, 1.5}, {"a", 35, 2.5}, {"b", 39, 2.5}, {"a", 40, 2.5}}
	if got := rows(); !slices.Equal(got, want) {
		t.Fatalf("readings %v, want %v", got, want)
	}
	if err := s.AutoMaintainAt(context.Background(), time.UnixMilli(base+34*minute).Add(quotaReadingsKeep)); err != nil {
		t.Fatal(err)
	}
	if got := rows(); !slices.Equal(got, want[3:]) {
		t.Fatalf("readings kept %v, want %v", got, want[3:])
	}
}
