package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
	"github.com/kumoSleeping/iridium/internal/session"
)

func TestComputerConnectCardAndAutoComplete(t *testing.T) {
	t.Parallel()
	hub := &remote.Hub{}
	s, cfg, work := setupWith(t, func(o *session.Options) { o.Remote = hub })
	l := serveLive(t, s, cfg, work, func(s *Server, _ config.Config, _ string) {
		s.Remote = hub
		s.WatchMachines()
	})
	l.want(200, "socket", "PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil)
	l.want(200, "socket", "PUT", "/v1/internal/name", api.OwnName{Name: "Kumo-2"}, nil)

	var inv api.Invite
	l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{Name: "kumo", Admin: true, Bash: true, All: true}, &inv)
	kumo := enter(l, inv.URL)
	var kumoMe api.Me
	kumo.do("GET", "/v1/internal/me", nil, &kumoMe)

	// Create a channel with agent session s1 and invite chat-only guest ICHIRYU into that channel.
	room := l.create(200, "socket", api.NewSession{Agent: "claude", Cwd: atHost(l.work)})
	var members api.ChannelMembers
	l.want(200, "socket", "GET", "/v1/internal/channels/"+room+"/members", nil, &members)
	var agentSession string
	for _, m := range members.Members {
		if after, ok := strings.CutPrefix(m.Member, l.s.self+"/agent:"); ok {
			agentSession = after
			break
		}
	}
	if agentSession == "" {
		t.Fatalf("no agent session in channel %s: %+v", room, members.Members)
	}

	l.want(200, "socket", "POST", "/v1/internal/invites", api.NewInvite{
		Name:    "ICHIRYU",
		Harness: []string{},
		All:     true,
	}, &inv)
	ichiryu := enter(l, inv.URL)
	var ichiryuMe api.Me
	ichiryu.do("GET", "/v1/internal/me", nil, &ichiryuMe)

	// Start a turn on agentSession initiated by kumo.
	in := session.NewInputID()
	l.s.noteInput(agentSession, in, l.s.webWho(kumoMe.Login, "kumo"))
	l.s.originNotice(session.Notice{Kind: session.NoticeTurnStart, Session: agentSession, Turn: "t1", Input: in})

	// Non-agent callers cannot create computer_connect cards.
	if st := kumo.do("POST", "/v1/internal/computers/connect", api.NewComputerConnect{Who: "ICHIRYU"}, nil); st != http.StatusForbidden {
		t.Fatalf("person calling computers/connect: got %d, want 403", st)
	}

	projRoot := t.TempDir()
	var pending, pendingDup api.Pending
	if st := l.do("agent-in:"+agentSession, "POST", "/v1/internal/computers/connect", api.NewComputerConnect{
		Who:     "ICHIRYU",
		Path:    projRoot,
		Note:    "审计无线电工具箱代码",
		Channel: room,
	}, &pending); st != http.StatusAccepted {
		t.Fatalf("agent computers/connect: got %d", st)
	}
	// Duplicate call in the same session returns the existing pending card.
	if st := l.do("agent-in:"+agentSession, "POST", "/v1/internal/computers/connect", api.NewComputerConnect{
		Who:     "ICHIRYU",
		Path:    projRoot,
		Note:    "审计无线电工具箱代码",
		Channel: room,
	}, &pendingDup); st != http.StatusAccepted || pendingDup.Need.ID != pending.Need.ID {
		t.Fatalf("dedup computers/connect: st=%d id=%s want %s", st, pendingDup.Need.ID, pending.Need.ID)
	}

	nd := pending.Need
	if nd.Kind != api.NeedComputerConnect || nd.ComputerConnect == nil {
		t.Fatalf("unexpected need: %+v", nd)
	}
	if nd.ComputerConnect.TargetName != "ICHIRYU" || nd.ComputerConnect.Server != "Kumo-2" || nd.ComputerConnect.Origin != kumoMe.ID || nd.ComputerConnect.OriginName != "kumo" || !nd.ComputerConnect.Shell || nd.ComputerConnect.Path != projRoot {
		t.Fatalf("unexpected computerConnect payload: %+v", nd.ComputerConnect)
	}

	// Only ICHIRYU sees and can answer the card; kumo (even as Admin) cannot answer someone else's personal computer card.
	var kumoNeeds, ichiryuNeeds api.Needs
	kumo.do("GET", "/v1/internal/needs", nil, &kumoNeeds)
	for _, x := range kumoNeeds.Pending {
		if x.ID == nd.ID {
			t.Fatalf("computer_connect card leaked to kumo: %+v", x)
		}
	}
	ichiryu.do("GET", "/v1/internal/needs", nil, &ichiryuNeeds)
	found := false
	for _, x := range ichiryuNeeds.Pending {
		if x.ID == nd.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("ICHIRYU did not see computer_connect card in needs: %+v", ichiryuNeeds.Pending)
	}
	if st := kumo.do("POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: true}, nil); st != http.StatusForbidden {
		t.Fatalf("kumo answering ICHIRYU's card: got %d, want 403", st)
	}
	if st := kumo.do("POST", "/v1/internal/computers/code", api.JoinCodeAsk{Need: nd.ID}, nil); st != http.StatusForbidden {
		t.Fatalf("kumo minting join code for ICHIRYU's card: got %d, want 403", st)
	}

	// Pre-pair an unrelated computer "OldMac" owned by ICHIRYU (offline at first).
	var oldCode api.JoinCode
	if st := ichiryu.do("POST", "/v1/internal/computers/code", nil, &oldCode); st != http.StatusOK || oldCode.Code == "" {
		t.Fatalf("OldMac joinCode: st=%d", st)
	}
	oldSt, oldPairing, oldErr := l.pairFrom("", api.PairRequest{
		Name:      "OldMac",
		OS:        "darwin",
		MachineID: "oldmac-machine-1",
		JoinCode:  oldCode.Code,
	})
	if oldSt != http.StatusOK || oldPairing.Request == "" {
		t.Fatalf("OldMac pair: %d %+v %+v", oldSt, oldPairing, oldErr)
	}
	oldResp, err := http.Get(l.base + "/v1/internal/pair/" + oldPairing.Request)
	if err != nil {
		t.Fatal(err)
	}
	oldRaw, _ := io.ReadAll(oldResp.Body)
	oldResp.Body.Close()
	var oldPS api.PairState
	if err := json.Unmarshal(oldRaw, &oldPS); err != nil || oldPS.Token == "" {
		t.Fatalf("OldMac pair state: %v %s", err, oldRaw)
	}
	oldEP, ok := l.s.gate().ByToken(oldPS.Token)
	if !ok {
		t.Fatal("OldMac token not recognized")
	}

	// ICHIRYU mints a join code bound to the card with shareOrigin=true.
	var jc api.JoinCode
	if st := ichiryu.do("POST", "/v1/internal/computers/code", api.JoinCodeAsk{
		Need:        nd.ID,
		ShareOrigin: true,
	}, &jc); st != http.StatusOK || jc.Code == "" {
		t.Fatalf("ICHIRYU joinCode for need: st=%d jc=%+v", st, jc)
	}

	// OldMac comes online while the card is waiting: it MUST NOT hijack the card or grant kumo access to OldMac!
	oldExe, err := executor.New(executor.Options{
		URL:   "ws" + strings.TrimPrefix(l.base, "http") + "/v1/internal/exec",
		Token: oldPS.Token,
		State: filepath.Join(t.TempDir(), "oldmac-state"),
		Shell: true,
		Logf:  t.Logf,
	})
	if err != nil {
		t.Fatal(err)
	}
	oldCtx, oldCancel := context.WithCancel(context.Background())
	oldDone := make(chan struct{})
	go func() { _ = oldExe.Run(oldCtx); close(oldDone) }()
	t.Cleanup(func() { oldCancel(); <-oldDone; oldExe.Close() })
	l.joined(hub, oldEP.ID)

	var midState api.NeedState
	if st := ichiryu.do("GET", "/v1/internal/needs/"+nd.ID, nil, &midState); st != http.StatusOK || midState.State != "pending" {
		t.Fatalf("OldMac online must not complete pending card: st=%d state=%+v", st, midState)
	}
	if oldList, err := l.s.st.AccessList(oldEP.ID); err != nil || oldList.Users[kumoMe.ID].Bash {
		t.Fatalf("OldMac must not grant kumo Bash: %+v (err=%v)", oldList, err)
	}

	// Pair and connect ICHIRYU's computer "JasonYiL" with that code.
	pst, pairing, perr := l.pairFrom("", api.PairRequest{
		Name:      "JasonYiL",
		OS:        "windows",
		MachineID: "jason-machine-1",
		JoinCode:  jc.Code,
	})
	if pst != http.StatusOK || pairing.Request == "" {
		t.Fatalf("pairByCode: %d %+v %+v", pst, pairing, perr)
	}
	resp, err := http.Get(l.base + "/v1/internal/pair/" + pairing.Request)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var ps api.PairState
	if err := json.Unmarshal(raw, &ps); err != nil || ps.Token == "" {
		t.Fatalf("pair state: %v %s", err, raw)
	}
	ep, ok := l.s.gate().ByToken(ps.Token)
	if !ok {
		t.Fatal("paired token not recognized")
	}

	exe, err := executor.New(executor.Options{
		URL:   "ws" + strings.TrimPrefix(l.base, "http") + "/v1/internal/exec",
		Token: ps.Token,
		State: filepath.Join(t.TempDir(), "exec-state"),
		Roots: []string{projRoot},
		Shell: true,
		Logf:  t.Logf,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = exe.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; exe.Close() })
	l.joined(hub, ep.ID)

	// Wait for onComputerConnected to auto-complete the card and grant kumo access.
	var resolved api.NeedState
	if st := ichiryu.do("GET", "/v1/internal/needs/"+nd.ID+"?wait=5", nil, &resolved); st != http.StatusOK || resolved.State != "allowed" || resolved.Name != "JasonYiL" {
		t.Fatalf("wait need state: st=%d resolved=%+v", st, resolved)
	}

	// Idempotent POST /v1/internal/needs/{id} after auto-completion still returns allowed.
	var idemp api.NeedReply
	if st := ichiryu.do("POST", "/v1/internal/needs/"+nd.ID, api.NeedAnswer{Allow: true, Computer: ep.ID, ShareOrigin: true}, &idemp); st != http.StatusOK || idemp.State != "allowed" {
		t.Fatalf("idempotent answerNeed: st=%d reply=%+v", st, idemp)
	}

	// Verify kumo (the turn initiator) now has Bash=true on ICHIRYU's computer so the turn can use it immediately.
	deadline := time.Now().Add(3 * time.Second)
	for {
		list, err := l.s.st.AccessList(ep.ID)
		if err == nil && list.Users[kumoMe.ID].Bash {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected %s to have Bash grant on computer %s, got %+v (err=%v)", kumoMe.ID, ep.ID, list, err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Agent in kumo's active turn STILL cannot execute commands on ICHIRYU's unrelated OldMac.
	var deniedRaw string
	if st := l.do("agent-in:"+agentSession, "POST", "/v1/internal/terms/run", api.TermRun{
		Computer: "OldMac@Kumo-2",
		Line:     "echo should-not-run",
		Wait:     5,
	}, &deniedRaw); st != http.StatusForbidden {
		t.Fatalf("agent running on unshared OldMac: got %d (%s), want 403", st, deniedRaw)
	}

	// Agent in kumo's active turn executes a real shell command on the newly authorized JasonYiL computer and succeeds.
	var screen api.TermScreen
	if st := l.do("agent-in:"+agentSession, "POST", "/v1/internal/terms/run", api.TermRun{
		Computer: "JasonYiL@Kumo-2",
		Cwd:      projRoot,
		Line:     "echo connected-audit-ok",
		Wait:     5,
	}, &screen); st != http.StatusOK {
		t.Fatalf("agent running command on authorized JasonYiL: got %d, want 200", st)
	}
	if screen.Running || screen.Exit == nil || *screen.Exit != 0 || !strings.Contains(screen.Text, "connected-audit-ok") {
		t.Fatalf("unexpected command output on JasonYiL: running=%v exit=%v text=%q", screen.Running, screen.Exit, screen.Text)
	}
}
