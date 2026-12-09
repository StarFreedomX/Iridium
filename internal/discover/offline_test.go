package discover

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/hub"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A group at a computer joined here is offline while that computer is not connected (kumo,
// 2026-12-09: the page greys it), from the first list on; its computer connecting or going
// carries the groups again at once, with nothing else changed.
func TestComputerGroupOffline(t *testing.T) {
	t.Parallel()
	st, err := store.Open(filepath.Join(t.TempDir(), "iridium.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := hub.New()
	rh := &remote.Hub{Logf: t.Logf}
	x := New(Options{Store: st, Hub: h, Home: "/home/u", Logf: t.Logf, Settle: 10 * time.Millisecond})
	x.SetRemote(rh)
	// The settling alone (no look at the disk): what tells the groups.
	x.wg.Add(1)
	go x.settle()
	t.Cleanup(x.Close)

	g, err := x.CreateWorkspace("m1:/home/u/app", "")
	if err != nil {
		t.Fatal(err)
	}
	if !g.Offline || g.Computer != "m1" {
		t.Errorf("made with m1 never connected: %+v", g)
	}
	here, err := x.CreateWorkspace(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if here.Offline {
		t.Errorf("a group here offline: %+v", here)
	}
	carried := func() (at, local api.Workspace) {
		var gs api.Guilds
		_ = json.Unmarshal(h.Get("guilds"), &gs)
		for _, w := range gs.Guilds {
			switch w.ID {
			case g.ID:
				at = w
			case here.ID:
				local = w
			}
		}
		return
	}
	waitCarried := func(what string, offline bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			at, local := carried()
			if at.ID == g.ID && at.Offline == offline && local.ID == here.ID && !local.Offline {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("%s: carried %+v, here %+v", what, at, local)
			}
		}
	}
	waitCarried("first", true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { rh.Serve(w, r, "m1", "pc") }))
	t.Cleanup(srv.Close)
	exe, err := executor.New(executor.Options{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/internal/exec", Token: "tok", State: t.TempDir(), Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = exe.Run(ctx); close(done) }()
	stop := func() { cancel(); <-done; exe.Close() }
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			stop()
		}
	})
	waitCarried("connected", false)
	if ws, _ := x.Workspaces(); len(ws) != 2 || ws[0].Offline || ws[1].Offline {
		t.Errorf("listed, connected: %+v", ws)
	}

	stop()
	stopped = true
	waitCarried("gone", true)
	if ws, _ := x.Workspaces(); len(ws) != 2 || !ws[0].Offline || ws[1].Offline {
		t.Errorf("listed, gone: %+v", ws)
	}
}
