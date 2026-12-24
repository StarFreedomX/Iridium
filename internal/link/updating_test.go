package link

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestUpdatingLifecycle(t *testing.T) {
	orig := updatingGrace
	t.Cleanup(func() { updatingGrace = orig })
	updatingGrace = time.Minute

	var changes atomic.Int32
	m, err := New("", fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	m.OnChange = func() { changes.Add(1) }
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	attach := func() *yamux.Session {
		here, there := net.Pipe()
		other, err := yamux.Client(there, yamuxConfig(t.Logf))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { other.Close() })
		go func() { _ = m.AttachPeer("peer", "node1", here, false) }()
		until("peer never came up", func() bool { return m.PeerUp("peer") })
		return other
	}

	// Plain disconnect never marks a peer as updating.
	attach().Close()
	until("peer stayed up after close", func() bool { return !m.PeerUp("peer") })
	if m.PeerUpdating("peer") {
		t.Fatal("ordinary disconnect marked peer as updating")
	}

	// MarkUpdating sets PeerUpdating while offline and tells of it; the peer coming back ends it.
	before := changes.Load()
	m.MarkUpdating("peer")
	if !m.PeerUpdating("peer") {
		t.Fatal("expected PeerUpdating after MarkUpdating")
	}
	if changes.Load() <= before {
		t.Fatal("expected OnChange when marking offline peer updating")
	}
	again := attach()
	if m.PeerUpdating("peer") {
		t.Fatal("PeerUpdating still true after reconnect")
	}
	if got := m.UpdatingDeadlines(); len(got) != 0 {
		t.Fatalf("UpdatingDeadlines still holds peer after reconnect: %v", got)
	}
	again.Close()
	until("peer stayed up after close", func() bool { return !m.PeerUp("peer") })

	// One that does not come back is updating no more, once its time is up.
	updatingGrace = 50 * time.Millisecond
	m.MarkUpdating("peer")
	until("updating did not expire", func() bool { return !m.PeerUpdating("peer") })
}

func TestDrivePeerStartingMarksUpdating(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == PeerPath {
			hits.Add(1)
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"starting"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	m, err := New("", fakeLocal{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	l, err := Check(NewLink{URL: srv.URL, Token: "ir_x"})
	if err != nil {
		t.Fatal(err)
	}
	l.App = "peer"
	v, err := m.Add(l)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go m.drivePeer(ctx, v.ID)

	for end := time.Now().Add(10 * time.Second); !m.PeerUpdating("peer"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("drivePeer did not mark updating after %d hits", hits.Load())
		}
	}
	list := m.List()
	if len(list) != 1 || list[0].Connected || !list[0].Updating {
		t.Fatalf("List() = %+v, want Connected=false Updating=true", list)
	}
}
