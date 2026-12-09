package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"
)

// A far agent (another Iridium's, A's, a member of a channel here at B) uses the computers here
// of the person here whose turn it runs, as an agent run here does (kumo, 2026-12-09: 谁叫的给谁,
// 远端和本地一样): its ir sh at a computer and a file there linked go to B (A sends them on) and
// act as that person. The owner's turn reaches the owner's computer, a path outside its folders a
// card for the owner alone; another's turn and a guest's are refused as theirs, no card; a turn
// of no one here's is the link's app's, as before.
func TestFarAgentCallersComputer(t *testing.T) {
	t.Parallel()
	g, a := startBox(t), start(t)
	b := g.l
	g.computer()
	on := true
	b.want(200, "socket", "POST", "/v1/internal/computers/box/grant", api.ComputerGrant{Shell: &on}, nil)
	if err := os.WriteFile(filepath.Join(g.root, "note.txt"), []byte("hello from box"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(g.other, "secret.txt")
	if err := os.WriteFile(secret, []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	rm := pairLink(t, a, b)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: rm.App, Agent: "claude", Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	far, nick := ms.Members[i].Session, ms.Members[i].Shown
	kumo, other, guest := b.addPanel("kumo"), b.addPanel("other"), b.addGuest("visitor")
	if err := b.s.st.SetLoginChannels(guest, []string{ch}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.gate().SetOwner(g.id, kumo); err != nil {
		t.Fatal(err)
	}
	seen := func(want bool) bool {
		b.s.turns.mu.Lock()
		defer b.s.turns.mu.Unlock()
		return (b.s.turns.turn[far] != nil) == want
	}
	// call: login calls the agent (HOLD: its turn goes on till the next word joins it), seen at A
	// (its ir sent here) and here (the turn begun).
	call := func(login string) {
		t.Helper()
		if code := b.satAs(login, "message.create", map[string]any{"channel_id": ch, "content": "@" + nick + " HOLD"}, nil); code != 200 {
			t.Fatalf("%s calls it: %d", login, code)
		}
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if c, ok := a.s.route.WorkChannel(far); ok && c.Ir != "" && seen(true) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s's turn not seen", login)
			}
		}
	}
	// done: login's word joins it and its turn ends.
	done := func(login string) {
		t.Helper()
		if code := b.satAs(login, "message.create", map[string]any{"channel_id": ch, "content": "@" + nick + " done"}, nil); code != 200 {
			t.Fatalf("%s ends it: %d", login, code)
		}
		for deadline := time.Now().Add(10 * time.Second); !seen(false); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s's turn never ended", login)
			}
		}
	}
	sh := func(line string) (int, string) {
		var raw string
		code := a.do("agent-in:"+far, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: line, Cwd: g.root}, &raw)
		return code, raw
	}
	link := func(p string) (int, string) {
		var raw string
		code := a.do("agent-in:"+far, "POST", "/v1/internal/links", api.AttachPath{Path: "box:" + p}, &raw)
		return code, raw
	}
	grants := func() []api.Need {
		return slices.DeleteFunc(b.s.asks.everything().Pending, func(n api.Need) bool { return n.Kind != api.NeedComputerGrant })
	}

	// A's TOKEN for B, as A sends an agent's ir on (link.Forward).
	tok := ""
	for _, x := range a.s.links.Tokens() {
		tok = x
	}
	hdr := http.Header{HeaderSession: {far}}

	// The owner's turn: ir sh at its computer runs there, a file there is linked here; one outside
	// its folders is refused with a card, the owner's alone to see.
	call(kumo)
	if code, raw := sh("cat note.txt"); code != 200 || !strings.Contains(raw, "hello from box") {
		t.Fatalf("the owner's turn, ir sh box: %d %s", code, raw)
	}
	// Here, as it comes from A: the owner's, as an agent run here in the owner's turn is.
	var raw string
	if code := b.doWith(tok, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: "true"}, &raw, hdr); code != 200 {
		t.Fatalf("the owner's turn, sent on from A: %d %s", code, raw)
	}
	// One still running: read and typed into by its ID, there.
	var sc api.TermScreen
	if code := a.do("agent-in:"+far, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: `printf 'go on? '; read x; echo "got $x"`, Cwd: g.root}, &sc); code != 200 || !sc.Running || sc.Term == "" {
		t.Fatalf("the owner's turn, a shell waiting: %d %+v", code, sc)
	}
	id := sc.Term
	sc = api.TermScreen{}
	if code := a.do("agent-in:"+far, "POST", "/v1/internal/terms/"+id+"/input", api.TermType{Text: "yes", Wait: 2}, &sc); code != 200 || !strings.Contains(sc.Text, "got yes") {
		t.Fatalf("typed into it there: %d %+v", code, sc)
	}
	var fl api.FileLink
	if code, raw := link(filepath.Join(g.root, "note.txt")); code != 200 || !strings.Contains(raw, "ir:") {
		t.Fatalf("the owner's turn, a file at box: %d %s", code, raw)
	} else if err := json.Unmarshal([]byte(raw), &fl); err != nil || fl.Link == "" {
		t.Fatalf("its link: %+v %v", fl, err)
	}
	if code, raw := link(secret); code != http.StatusForbidden || strings.Contains(raw, "only its owner") {
		t.Fatalf("the owner's turn, outside: %d %s", code, raw)
	}
	ns := grants()
	if len(ns) != 1 || ns[0].Session != far || ns[0].Computer != g.id || ns[0].Path != g.other {
		t.Fatalf("cards: %+v", ns)
	}
	var mine api.Needs
	if code := b.asLogin(b.s.webToken, kumo, "GET", "/v1/internal/needs", nil, &mine); code != 200 || !slices.ContainsFunc(mine.Pending, func(n api.Need) bool { return n.ID == ns[0].ID }) {
		t.Fatalf("the owner's needs: %d %+v", code, mine.Pending)
	}
	var theirs api.Needs
	if code := b.asLogin(b.s.webToken, other, "GET", "/v1/internal/needs", nil, &theirs); code != 200 || slices.ContainsFunc(theirs.Pending, func(n api.Need) bool { return n.ID == ns[0].ID }) {
		t.Fatalf("another's needs: %d %+v", code, theirs.Pending)
	}
	if code := b.asLogin(b.s.webToken, kumo, "POST", "/v1/internal/needs/"+ns[0].ID, api.NeedAnswer{}, nil); code != 200 {
		t.Fatalf("the owner lets it go: %d", code)
	}
	done(kumo)
	if len(grants()) != 0 {
		t.Fatalf("cards left: %+v", grants())
	}

	// Another's turn, and a guest's: refused as for an agent run here in theirs, no card.
	for _, who := range []string{other, guest} {
		call(who)
		code, raw := sh("cat note.txt")
		if code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
			t.Fatalf("%s's turn, ir sh box: %d %s", who, code, raw)
		}
		code, raw = link(secret)
		if code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
			t.Fatalf("%s's turn, outside: %d %s", who, code, raw)
		}
		if ns := grants(); len(ns) != 0 {
			t.Fatalf("%s's turn made cards: %+v", who, ns)
		}
		done(who)
	}

	// No turn of a person here's (out of a turn, or one A began itself): the link's app, as
	// before: no computer, no card.
	if code := b.doWith(tok, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: "true"}, nil, hdr); code != http.StatusForbidden {
		t.Fatalf("no turn here, ir sh box: %d", code)
	}
	b.s.originNotice(session.Notice{Kind: session.NoticeTurnStart, Session: far})
	if code := b.doWith(tok, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: "true"}, nil, hdr); code != http.StatusForbidden {
		t.Fatalf("a turn A began, ir sh box: %d", code)
	}
	b.s.originNotice(session.Notice{Kind: session.NoticeTurnEnd, Session: far})
	if ns := grants(); len(ns) != 0 {
		t.Fatalf("cards: %+v", ns)
	}
}
