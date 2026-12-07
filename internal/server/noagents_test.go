package server

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
)

// A computer pairs: the agents it says it has are not taken (kumo, 2026-12-04: an agent is its
// own Iridium's to drive), in its card, in its hello, and none is started there; what an older
// one wants (2026-11-30: no permissions) is read and dropped. A bot allowed is a guest, as every app is.
func TestComputerCarriesNoAgents(t *testing.T) {
	t.Parallel()
	l := startWith(t, func(s *Server, _ config.Config, _ string) {
		s.Remote = &remote.Hub{}
		s.WatchMachines()
	})
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	ask := func(req api.PairRequest) (api.Pairing, api.Need) {
		t.Helper()
		code, p, e := l.pairFrom("", req)
		if code != 200 {
			t.Fatalf("pair: %d %+v", code, e)
		}
		return p, l.pending()
	}
	dsh := []api.ExecAgent{{Agent: "dsh", Version: "0.2.2"}}
	_, nd := ask(api.PairRequest{Name: "lab", OS: "linux", Home: "/home/lab", MachineID: "other", Agents: dsh, Wants: json.RawMessage(`{"agents":["*"],"scope":["lab:/home/lab"]}`)})
	if nd.Pair == nil || nd.Pair.Wants != nil {
		t.Fatalf("what it wants dropped: %+v", nd.Pair)
	}
	if len(nd.Pair.Agents) != 0 {
		t.Fatalf("the agents it says it has, taken: %+v", nd.Pair.Agents)
	}
	l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: true}, nil)
	var as api.Apps
	l.want(200, "socket", "GET", "/v1/internal/apps", nil, &as)
	if i := slices.IndexFunc(as.Apps, func(a api.App) bool { return a.Name == "lab" }); i < 0 {
		t.Fatalf("the computer listed: %+v", as.Apps)
	}
	// Said to be on Iridium's machine: no same-machine detection (docs/node.md "名字"): a
	// computer as any other, its machine not kept.
	_, nd = ask(api.PairRequest{Name: "here", OS: "linux", Home: "/nonexistent/other", MachineID: "host-hash", Agents: dsh})
	if len(nd.Pair.Agents) != 0 || nd.Pair.MachineID != "" {
		t.Fatalf("an app said to be on the host: %+v", nd.Pair)
	}
	l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: false}, nil)
	// A bot: a guest though it is allowed (kumo, 2026-12-04: every app limited).
	p, nd := ask(api.PairRequest{Name: "bot", Type: "bot"})
	l.want(200, "socket", "POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: true}, nil)
	var pst api.PairState
	l.public("GET", "/v1/internal/pair/"+p.Request, "", nil, &pst)
	var bot api.Me
	if code := l.public("GET", "/v1/internal/me", pst.Token, nil, &bot); code != 200 || !bot.Guest {
		t.Fatalf("the bot a guest: %d %+v", code, bot)
	}

	// An executor connects: no agents listed at it.
	app := l.newApp("box")
	exe, err := executor.New(executor.Options{URL: "ws" + strings.TrimPrefix(l.base, "http") + "/v1/internal/exec", Token: app.Token, State: t.TempDir(), Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = exe.Run(ctx); close(done) }()
	defer func() { cancel(); <-done; exe.Close() }()
	box := func() *api.Computer {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			var as api.Apps
			l.want(200, "socket", "GET", "/v1/internal/apps", nil, &as)
			for _, a := range as.Apps {
				if a.ID == app.App.ID && a.Computer != nil && a.Online {
					return a.Computer
				}
			}
			if time.Now().After(deadline) {
				t.Fatalf("box not online: %+v", as.Apps)
			}
		}
	}
	if c := box(); len(c.Agents) != 0 {
		t.Fatalf("another computer's agents taken: %+v", c.Agents)
	}
	// None is started there.
	var e api.Error
	if code := l.sat("socket", "channel.create", createBody(api.NewSession{Agent: api.AgentDsh, Cwd: "box:/"}), &e); code == 200 || !strings.Contains(e.Message, "own computer") {
		t.Fatalf("started at another computer: %d %+v", code, e)
	}
}
