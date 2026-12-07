package server

import (
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

// The home page's numbers are every caller's, a guest's too: everyone's tokens by day, though
// the usage it may read is its own; sums only, no login named.
func TestHomeSums(t *testing.T) {
	t.Parallel()
	w := newAccessWorld(t)
	if err := w.l.s.st.AddUsage(store.Usage{Terminal: w.kumo, Session: "s1", Agent: "claude", Model: "m", Input: 5, Output: 3, CacheRead: 11, CacheWrite: 2}); err != nil {
		t.Fatal(err)
	}
	var all api.Usage
	w.l.want(200, "socket", "GET", "/v1/internal/usage?days=7", nil, &all)
	var want int64
	for _, r := range all.Rows {
		if r.Day == all.Days[6] {
			want += r.Input + r.Output + r.CacheRead + r.CacheWrite
		}
	}
	if want < 21 {
		t.Fatalf("usage: %+v", all)
	}
	var own api.Usage
	if code := w.get('B', "/v1/internal/usage?days=7", &own); code != 200 || len(own.Rows) != 0 {
		t.Fatalf("the guest's own usage: %d %+v", code, own)
	}
	code, raw := w.do('B', "GET", "/v1/internal/home", nil, "")
	if code != 200 {
		t.Fatalf("home: %d %s", code, raw)
	}
	var h api.Home
	w.get('B', "/v1/internal/home", &h)
	if len(h.Days) != 7 || h.Days[6].Day != all.Days[6] || h.Days[6].Tokens != want {
		t.Fatalf("days: %+v, want today %d", h.Days, want)
	}
	if h.Computers < 1 || h.ComputersOnline < 1 || h.Version == "" || h.Quota == nil {
		t.Fatalf("home: %+v", h)
	}
	if strings.Contains(raw, w.kumo) || strings.Contains(raw, w.guest) || strings.Contains(raw, w.l.work) {
		t.Fatalf("names a login or a path: %s", raw)
	}
}
