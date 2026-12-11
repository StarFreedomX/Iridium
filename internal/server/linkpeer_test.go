package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// Two Iridiums linked both ways keep one connection, both dialing (docs/link.md "连接"); either
// side's request on it, with no TOKEN, is the other's app there; its end is told at once, and it
// is made again.
func TestLinkPeer(t *testing.T) {
	t.Parallel()
	a, b := start(t), start(t)
	pairBoth(t, a, b)
	up := func(want bool) {
		t.Helper()
		for end := time.Now().Add(15 * time.Second); a.s.links.PeerUp(b.s.self) != want || b.s.links.PeerUp(a.s.self) != want; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("up %v: at A %v, at B %v", want, a.s.links.PeerUp(b.s.self), b.s.links.PeerUp(a.s.self))
			}
		}
	}
	up(true)
	me := func(from, to *live) api.Me {
		t.Helper()
		hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return from.s.links.PeerDial(ctx, to.s.self)
		}}}
		resp, err := hc.Get("http://peer/v1/internal/me")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m api.Me
		if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&m) != nil {
			t.Fatalf("me at %s: %d", to.s.self, resp.StatusCode)
		}
		return m
	}
	if m := me(a, b); m.App != a.s.self {
		t.Fatalf("A's request at B: %+v", m)
	}
	if m := me(b, a); m.App != b.s.self {
		t.Fatalf("B's request at A: %+v", m)
	}
	// One connection, the same on both sides.
	a.s.links.Peers(func(app, dialer string) {
		b.s.links.Peers(func(_, d string) {
			if d != dialer {
				t.Fatalf("A keeps %s's, B %s's", dialer, d)
			}
		})
	})
	b.stop()
	b.s.links.Close() // as B's process ends
	up(false)
}
