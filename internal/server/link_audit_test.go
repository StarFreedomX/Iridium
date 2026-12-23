//go:build linux || darwin

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/term"
)

func TestAuditNestedAndRevoke(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice, bob := b.addPanel("alice"), b.addPanel("bob")
	who := b.s.personID(bob)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, who), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	waitLinkGrant(t, b, bob, c.s.self)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(alice, ch, sid, "alice BUSY")
	wantRunningHolders(t, states, b.s.personID(alice))
	b.speakTo(bob, ch, sid, "join")
	wantRunningHolders(t, states, b.s.personID(alice), who)
	target := place.At("host", b.s.nodeName(c.s.self))
	run := func(line string, wait int) api.TermScreen {
		var sc api.TermScreen
		b.want(200, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: line, Wait: wait}, &sc)
		return sc
	}
	// Ask only for the local identity on the isolated test server, without printing it.
	line := fmt.Sprintf("unset IRIDIUM_URL DSH_IRIDIUM_URL IRIDIUM_TOKEN; HOME=%q %q -test.run='^TestNestedTurnCommand$' -- nested-ir api GET internal/me --json >/dev/null && echo nested-ok", c.work, os.Args[0])
	nested := run(line, 30)
	if nested.Exit == nil || *nested.Exit != 0 || !strings.Contains(nested.Text, "nested-ok") {
		t.Errorf("authorized host operation accepted but its nested ir failed: %.180s", nested.Text)
	}
	held := run("read answer", 1)
	_, tid, ok := strings.Cut(held.Term, "/")
	if !ok || !held.Running {
		t.Fatal("test requires a running terminal")
	}
	x := c.s.terms.Get(tid)
	if x == nil || x.LinkCommand == nil {
		t.Fatal("terminal was not registered")
	}
	defer x.Stop()
	t.Logf("terminal recorded Alice as opener = %v, Bob as opener = %v", x.LinkCommand.For == b.s.personID(alice), x.LinkCommand.For == who)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, who), api.MachineGrant{All: true, Harness: []string{"*"}}, nil)
	b.want(403, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: "echo denied"}, nil)
	if c.s.terms.Get(tid) != nil {
		t.Errorf("new operations denied but terminal retained after sole host grant removed")
	}
}

func TestAuditUnboundSocket(t *testing.T) {
	t.Parallel()
	b := start(t)
	pc := startBoxNamed(t, "desk")
	pc.computer()
	c := pc.l
	pairNamed(t, c, b, "caller", "target")
	user := b.addPanel("viewer")
	who := b.s.personID(user)
	c.want(200, "socket", "PUT", grantPath(pc.id, who), api.MachineGrant{Bash: true}, nil)
	viewer := caller{Identity: c.s.identity(b.s.self, user, "viewer")}
	if !c.s.usesWhole(viewer, pc.id) {
		t.Fatal("fixture grant missing")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release, err := c.s.admit(viewer, pc.id, access.NeedBash, cancel)
	if err != nil {
		t.Fatalf("admit failed: %v", err)
	}
	defer release()
	c.want(200, "socket", "DELETE", grantPath(pc.id, who), nil, nil)
	if c.s.usesWhole(viewer, pc.id) {
		t.Fatal("device grant was not removed")
	}
	if ctx.Err() == nil {
		t.Errorf("device ACL withdrawn, admitted terminal socket context not cancelled")
	}
}

// Genta #1199: open a remote terminal on C, self-revoke the sole initiator on
// B, and verify C drops the terminal and refuses nested ir immediately.
func TestAuditSelfRevokeStopsRemoteTerminal(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice := b.addPanel("alice")
	who := b.s.personID(alice)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, who), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	waitLinkGrant(t, b, alice, c.s.self)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(alice, ch, sid, "alice BUSY")
	wantRunningHolders(t, states, who)
	target := place.At("host", b.s.nodeName(c.s.self))
	var held api.TermScreen
	b.want(200, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: "read answer", Wait: 1}, &held)
	_, tid, ok := strings.Cut(held.Term, "/")
	if !ok || !held.Running {
		t.Fatal("test requires a running remote terminal")
	}
	x := c.s.terms.Get(tid)
	if x == nil || x.LinkCommand == nil {
		t.Fatal("remote terminal was not registered")
	}
	defer x.Stop()
	// Initiator self-revokes on B; B pushes empty holders to C and C stops the terminal.
	b.withdraw(alice, sid, true, true)
	if c.s.terms.Get(tid) != nil {
		t.Fatalf("remote terminal %s still running after initiator self-revoked", tid)
	}
	nested := caller{Identity: c.s.identity(b.s.self, alice, "alice"), agent: true, session: sid, via: b.s.self, linkFor: who, linkCommand: x.LinkCommand}
	if err := c.s.checkMachine(nested, ""); err == nil {
		t.Fatalf("nested ir checkMachine still passed after initiator self-revoked")
	}
}

type offlineLinkClient struct {
	serverlink.Client
}

func (offlineLinkClient) Online(string) bool { return false }

func (offlineLinkClient) Call(context.Context, string, serverlink.Login, string, []byte) (json.RawMessage, error) {
	return nil, serverlink.ErrOffline
}

func (offlineLinkClient) Fetch(context.Context, string, string, http.Header, *serverlink.Login) (*http.Response, error) {
	return nil, serverlink.ErrOffline
}

func (offlineLinkClient) Send(context.Context, string, *serverlink.Login, *http.Request) (*http.Response, error) {
	return nil, serverlink.ErrOffline
}

// Genta #1229: if the peer running a remote terminal is offline when the
// initiator self-revokes, the revoke stays dirty and stops the terminal on reconnect.
func TestAuditOfflineRevokeStopsOnReconnect(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice := b.addPanel("alice")
	who := b.s.personID(alice)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, who), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	waitLinkGrant(t, b, alice, c.s.self)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(alice, ch, sid, "alice BUSY")
	wantRunningHolders(t, states, who)
	target := place.At("host", b.s.nodeName(c.s.self))
	var held api.TermScreen
	b.want(200, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: "read answer", Wait: 1}, &held)
	_, tid, ok := strings.Cut(held.Term, "/")
	if !ok || !held.Running {
		t.Fatal("test requires a running remote terminal")
	}
	x := c.s.terms.Get(tid)
	if x == nil || x.LinkCommand == nil {
		t.Fatal("remote terminal was not registered")
	}
	defer x.Stop()

	// Simulate C offline while Alice self-revokes on B.
	orig := b.s.linkc
	b.s.linkc = offlineLinkClient{Client: orig}
	b.withdraw(alice, sid, true, true)
	if c.s.terms.Get(tid) == nil {
		t.Fatal("terminal unexpectedly dropped while peer was offline")
	}
	// Restore connectivity and fire the Link OnChange reconnect hook.
	b.s.linkc = orig
	b.s.links.OnChange()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(15 * time.Millisecond) {
		if c.s.terms.Get(tid) == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("remote terminal %s still running after reconnect", tid)
		}
	}
	nested := caller{Identity: c.s.identity(b.s.self, alice, "alice"), agent: true, session: sid, via: b.s.self, linkFor: who, linkCommand: x.LinkCommand}
	if err := c.s.checkMachine(nested, ""); err == nil {
		t.Fatalf("nested ir checkMachine still passed after reconnect")
	}
}

// Keita #1231 A: a Link agent request without the Holders header clears any
// previous farTurns entry instead of reusing an earlier turn's holder list.
func TestAuditAbsentHoldersClearsFarTurn(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice, bob := b.addPanel("alice"), b.addPanel("bob")
	aliceID, bobID := b.s.personID(alice), b.s.personID(bob)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, aliceID), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	agentID := "agent:s-absent-clear"
	withAlice := caller{
		Identity:       c.s.identity(b.s.self, agentID, "agent"),
		linkFor:        aliceID,
		linkHolders:    aliceID,
		linkHoldersSet: true,
	}
	if err := c.s.checkMachine(withAlice, ""); err != nil {
		t.Fatalf("initial alice request refused: %v", err)
	}
	// A subsequent request without Holders (e.g., all holders filtered or legacy peer)
	// must drop Alice's cached entry and evaluate only [For] (Bob, who lacks host Bash).
	withoutHolders := caller{
		Identity: c.s.identity(b.s.self, agentID, "agent"),
		linkFor:  bobID,
	}
	if err := c.s.checkMachine(withoutHolders, ""); err == nil {
		t.Fatal("absent Holders reused previous turn's cached Alice grant")
	}
}

// Genta #1257: a delayed request without Holders whose HoldersSeq is older than
// a pushed empty-Holders revoke must not delete the revoked entry and fall back to [For].
func TestAuditStaleAbsentHoldersKeepsRevoke(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice := b.addPanel("alice")
	aliceID := b.s.personID(alice)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, aliceID), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	agentID := "agent:s-stale-absent"
	c.s.setFarTurn(b.s.self, agentID, "", true, 200)
	staleAbsent := caller{
		Identity:       c.s.identity(b.s.self, agentID, "agent"),
		linkFor:        aliceID,
		linkHoldersSeq: 100,
	}
	if err := c.s.checkMachine(staleAbsent, ""); err == nil {
		t.Fatal("stale absent Holders deleted the revoked farTurns entry")
	}
	// A newer absent-Holders request from the sender still clears the entry.
	newerAbsent := staleAbsent
	newerAbsent.linkHoldersSeq = 300
	if err := c.s.checkMachine(newerAbsent, ""); err != nil {
		t.Fatalf("newer absent Holders did not clear entry: %v", err)
	}
}

// What runs here for another Iridium's agent goes by the people of its turn: once its session has
// ended or is archived, here or there, they are its people no more, and it is stopped.
func TestAuditEndedSessionStopsItsWork(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice, bob := b.s.personID(b.addPanel("alice")), b.s.personID(b.addPanel("bob"))
	c.want(200, "socket", "PUT", grantPath("link:"+lc, bob), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	sid := c.agentOf(c.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(c.work)}))
	for _, x := range []struct {
		how  string
		over func() error
	}{
		{"ended", func() error {
			c.s.originNotice(session.Notice{Kind: session.NoticeEnded, Session: sid, Turn: "t1"})
			return nil
		}},
		{"archived there", func() error {
			c.s.farState(api.SessionState{Session: api.Session{ID: sid, Archived: true}})
			return nil
		}},
		{"archived here", func() error { return c.s.ss.Archive(t.Context(), sid, true) }},
	} {
		stopped := false
		release, err := c.s.admit(caller{
			Identity:       c.s.identity(b.s.self, "agent:"+sid, "agent"),
			linkFor:        alice,
			linkHolders:    bob,
			linkHoldersSet: true,
		}, store.Host, access.NeedBash, func() { stopped = true })
		if err != nil {
			t.Fatalf("%s: let in by bob: %v", x.how, err)
		}
		if err := x.over(); err != nil {
			t.Fatalf("%s: %v", x.how, err)
		}
		if !stopped {
			t.Errorf("%s: goes on with a grant of a turn that is over", x.how)
		}
		release()
	}
}

// Genta #1344: a remote terminal opened under an interjector's grant keeps
// working after NoticeTurnEnd instead of falling back to the ungranted initiator.
func TestAuditInterjectorTerminalSurvivesTurnEnd(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	alice, bob := b.addPanel("alice"), b.addPanel("bob")
	aliceID, bobID := b.s.personID(alice), b.s.personID(bob)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, bobID), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	sid := "s-interject-term"
	agentID := "agent:" + sid
	peerAgent := caller{
		Identity:       c.s.identity(b.s.self, agentID, "agent"),
		linkFor:        aliceID,
		linkHolders:    bobID,
		linkHoldersSet: true,
		linkHoldersSeq: 10,
	}
	stopped := false
	release, err := c.s.admit(peerAgent, store.Host, access.NeedBash, func() { stopped = true })
	if err != nil {
		t.Fatalf("admit via interjector failed: %v", err)
	}
	defer release()
	c.s.originNotice(session.Notice{Kind: session.NoticeTurnEnd, Session: sid, Turn: "t1"})
	if stopped {
		t.Fatal("interjector terminal stopped on NoticeTurnEnd")
	}
	nested := caller{
		Identity:    peerAgent.Identity,
		linkFor:     aliceID,
		linkCommand: &term.LinkCommand{App: b.s.self, Agent: agentID, For: aliceID},
	}
	if err := c.s.checkMachine(nested, ""); err != nil {
		t.Fatalf("interjector terminal lost access after NoticeTurnEnd: %v", err)
	}
}

// Keita #1231 B: a user who is Restricted on B (no local host Bash) but Member
// on C still gets a link callback token so nested ir can reach B for channel
// work while remaining unable to use B's host.
func TestAuditRestrictedCallbackRoundTrip(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	lc, _ := c.s.links.Of(b.s.self)
	group, err := b.s.st.AddWorkspace("shared", b.work)
	if err != nil {
		t.Fatal(err)
	}
	guest := b.addGuest("guest")
	if err := b.s.setHostAccess(guest, store.Access{Guilds: []int64{group}}); err != nil {
		t.Fatal(err)
	}
	guestID := b.s.personID(guest)
	c.want(200, "socket", "PUT", grantPath("link:"+lc, guestID), api.MachineGrant{Admin: true, All: true, Harness: []string{"*"}}, nil)
	waitLinkGrant(t, b, guest, c.s.self)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	if err := b.s.st.Assign(ch, group, true); err != nil {
		t.Fatal(err)
	}
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(guest, ch, sid, "guest BUSY")
	wantRunningHolders(t, states, guestID)
	target := place.At("host", b.s.nodeName(c.s.self))
	line := fmt.Sprintf("unset IRIDIUM_URL DSH_IRIDIUM_URL IRIDIUM_TOKEN; HOME=%q %q -test.run='^TestNestedTurnCommand$' -- nested-ir api GET internal/me --json >/dev/null && echo nested-ok", c.work, os.Args[0])
	var sc api.TermScreen
	b.want(200, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: target, Line: line, Wait: 30}, &sc)
	if sc.Exit == nil || *sc.Exit != 0 || !strings.Contains(sc.Text, "nested-ok") {
		t.Fatalf("restricted initiator callback failed: %.180s", sc.Text)
	}
	// The same session still cannot use B's own host.
	b.want(403, "agent-in:"+sid, "POST", "/v1/internal/terms/run", api.TermRun{Computer: place.At("host", b.s.ownName()), Line: "echo no"}, nil)
}

func TestAuditForAttribution(t *testing.T) {
	t.Parallel()
	b, c := start(t), start(t)
	pairNamed(t, c, b, "caller", "target")
	alice, bob := b.addPanel("alice"), b.addPanel("bob")
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(b.work)})
	sid := b.agentOf(ch)
	states := b.watchTurn(sid)
	b.speakTo(alice, ch, sid, "alice BUSY")
	wantRunningHolders(t, states, b.s.personID(alice))
	b.speakTo(bob, ch, sid, "join")
	wantRunningHolders(t, states, b.s.personID(alice), b.s.personID(bob))
	b.withdraw(alice, sid, true, false)
	wantRunningHolders(t, states, b.s.personID(bob))
	o, ok := b.s.originOf(sid)
	if !ok || o.ID() != b.s.personID(alice) {
		t.Fatal("turn attribution lost locally")
	}
	next := b.s.linkLogin(caller{Identity: o, agent: true, session: sid}, c.s.self)
	if len(next.Holders) != 1 || next.Holders[0] != b.s.personID(bob) {
		t.Fatal("holder set should contain Bob only")
	}
	if next.For != o.ID() {
		t.Errorf("turn belongs to Alice but For moved to Bob = %t", next.For == b.s.personID(bob))
	}
}
