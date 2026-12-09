package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/term"
)

// farRig is a far agent (A's, nick in channel ch) at B, B with a computer "box" (command lines on,
// note.txt in the folder it serves, root; secret.txt outside it, in other) owned by kumo, beside
// another login not a guest (other) and a guest of the channel (guest).
type farRig struct {
	t                  *testing.T
	a, b               *live
	g                  *grantBox
	far, nick, ch      string
	kumo, other, guest string
	secret             string
}

func newFarRig(t *testing.T) *farRig { return newFarRigAt(t, start(t), "") }

// newFarRigAt is newFarRig with a as A, its link made by its login by ("" the host's ir).
func newFarRigAt(t *testing.T, a *live, by string) *farRig {
	t.Helper()
	g := startBox(t)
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
	rm := pairLinkBy(t, a, b, by)
	ch := b.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: b.work, Text: "first"})
	b.waitReply("web", ch, "ok: first")
	var ms api.ChannelMembers
	b.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Node: rm.App, Agent: "claude", Nick: "helper"}, &ms)
	i := slices.IndexFunc(ms.Members, func(m api.ChannelMember) bool { return m.Node == rm.App })
	if i < 0 {
		t.Fatalf("members: %+v", ms.Members)
	}
	r := &farRig{t: t, a: a, b: b, g: g, far: ms.Members[i].Session, nick: ms.Members[i].Shown, ch: ch, secret: secret}
	r.kumo, r.other, r.guest = b.addPanel("kumo"), b.addPanel("other"), b.addGuest("visitor")
	if err := b.s.st.SetLoginChannels(r.guest, []string{ch}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.gate().SetOwner(g.id, r.kumo); err != nil {
		t.Fatal(err)
	}
	return r
}

// seen: B sees a turn of the agent going on (want), or none.
func (r *farRig) seen(want bool) bool {
	r.b.s.turns.mu.Lock()
	defer r.b.s.turns.mu.Unlock()
	return (r.b.s.turns.turn[r.far] != nil) == want
}

// call: login calls the agent (HOLD: its turn goes on till the next word joins it), seen at A
// (its ir sent here) and here (the turn begun).
func (r *farRig) call(login string) {
	r.t.Helper()
	if code := r.b.satAs(login, "message.create", map[string]any{"channel_id": r.ch, "content": "@" + r.nick + " HOLD"}, nil); code != 200 {
		r.t.Fatalf("%s calls it: %d", login, code)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if c, ok := r.a.s.route.WorkChannel(r.far); ok && c.Ir != "" && r.seen(true) {
			return
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("%s's turn not seen", login)
		}
	}
}

// done: login's word joins it and its turn ends.
func (r *farRig) done(login string) {
	r.t.Helper()
	if code := r.b.satAs(login, "message.create", map[string]any{"channel_id": r.ch, "content": "@" + r.nick + " done"}, nil); code != 200 {
		r.t.Fatalf("%s ends it: %d", login, code)
	}
	for deadline := time.Now().Add(10 * time.Second); !r.seen(false); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			r.t.Fatalf("%s's turn never ended", login)
		}
	}
}

// ir is the agent's ir at A: its status and answer.
func (r *farRig) ir(method, path string, body any) (int, string) {
	var raw string
	code := r.a.do("agent-in:"+r.far, method, path, body, &raw)
	return code, raw
}

func (r *farRig) sh(line string) (int, string) {
	return r.ir("POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: line, Cwd: r.g.root})
}

func (r *farRig) link(p string) (int, string) {
	return r.ir("POST", "/v1/internal/links", api.AttachPath{Path: "box:" + p})
}

// grants are B's computer_grant needs.
func (r *farRig) grants() []api.Need {
	return slices.DeleteFunc(r.b.s.asks.everything().Pending, func(n api.Need) bool { return n.Kind != api.NeedComputerGrant })
}

// A far agent (another Iridium's, A's, a member of a channel here at B) uses the computers here
// of the person here whose turn it runs, as an agent run here does (kumo, 2026-12-09: 谁叫的给谁,
// 远端和本地一样): its ir sh at a computer and a file there linked go to B (A sends them on) and
// act as that person. The owner's turn reaches the owner's computer, a path outside its folders a
// card for the owner alone; another's turn and a guest's are refused as theirs, no card; a turn
// of no one here's is the link's app's, as before.
func TestFarAgentCallersComputer(t *testing.T) {
	t.Parallel()
	r := newFarRig(t)
	// A's TOKEN for B, as A sends an agent's ir on (link.Forward).
	tok := ""
	for _, x := range r.a.s.links.Tokens() {
		tok = x
	}
	hdr := http.Header{HeaderSession: {r.far}}

	// The owner's turn: ir sh at its computer runs there, a file there is linked here; one outside
	// its folders is refused with a card, the owner's alone to see.
	r.call(r.kumo)
	if code, raw := r.sh("cat note.txt"); code != 200 || !strings.Contains(raw, "hello from box") {
		t.Fatalf("the owner's turn, ir sh box: %d %s", code, raw)
	}
	// Here, as it comes from A: the owner's, as an agent run here in the owner's turn is.
	var raw string
	if code := r.b.doWith(tok, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: "true"}, &raw, hdr); code != 200 {
		t.Fatalf("the owner's turn, sent on from A: %d %s", code, raw)
	}
	// One still running: read and typed into by its ID, there.
	var sc api.TermScreen
	if code := r.a.do("agent-in:"+r.far, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: `printf 'go on? '; read x; echo "got $x"`, Cwd: r.g.root}, &sc); code != 200 || !sc.Running || sc.Term == "" {
		t.Fatalf("the owner's turn, a shell waiting: %d %+v", code, sc)
	}
	id := sc.Term
	sc = api.TermScreen{}
	if code := r.a.do("agent-in:"+r.far, "POST", "/v1/internal/terms/"+id+"/input", api.TermType{Text: "yes", Wait: 2}, &sc); code != 200 || !strings.Contains(sc.Text, "got yes") {
		t.Fatalf("typed into it there: %d %+v", code, sc)
	}
	var fl api.FileLink
	if code, raw := r.link(filepath.Join(r.g.root, "note.txt")); code != 200 || !strings.Contains(raw, "ir:") {
		t.Fatalf("the owner's turn, a file at box: %d %s", code, raw)
	} else if err := json.Unmarshal([]byte(raw), &fl); err != nil || fl.Link == "" {
		t.Fatalf("its link: %+v %v", fl, err)
	}
	if code, raw := r.link(r.secret); code != http.StatusForbidden || strings.Contains(raw, "only its owner") {
		t.Fatalf("the owner's turn, outside: %d %s", code, raw)
	}
	ns := r.grants()
	if len(ns) != 1 || ns[0].Session != r.far || ns[0].Computer != r.g.id || ns[0].Path != r.g.other {
		t.Fatalf("cards: %+v", ns)
	}
	var mine api.Needs
	if code := r.b.asLogin(r.b.s.webToken, r.kumo, "GET", "/v1/internal/needs", nil, &mine); code != 200 || !slices.ContainsFunc(mine.Pending, func(n api.Need) bool { return n.ID == ns[0].ID }) {
		t.Fatalf("the owner's needs: %d %+v", code, mine.Pending)
	}
	var theirs api.Needs
	if code := r.b.asLogin(r.b.s.webToken, r.other, "GET", "/v1/internal/needs", nil, &theirs); code != 200 || slices.ContainsFunc(theirs.Pending, func(n api.Need) bool { return n.ID == ns[0].ID }) {
		t.Fatalf("another's needs: %d %+v", code, theirs.Pending)
	}
	if code := r.b.asLogin(r.b.s.webToken, r.kumo, "POST", "/v1/internal/needs/"+ns[0].ID, api.NeedAnswer{}, nil); code != 200 {
		t.Fatalf("the owner lets it go: %d", code)
	}
	r.done(r.kumo)
	if len(r.grants()) != 0 {
		t.Fatalf("cards left: %+v", r.grants())
	}

	// Another's turn, and a guest's: refused as for an agent run here in theirs, no card.
	for _, who := range []string{r.other, r.guest} {
		r.call(who)
		code, raw := r.sh("cat note.txt")
		if code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
			t.Fatalf("%s's turn, ir sh box: %d %s", who, code, raw)
		}
		code, raw = r.link(r.secret)
		if code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
			t.Fatalf("%s's turn, outside: %d %s", who, code, raw)
		}
		if ns := r.grants(); len(ns) != 0 {
			t.Fatalf("%s's turn made cards: %+v", who, ns)
		}
		r.done(who)
	}

	// No turn of a person here's (out of a turn, or one A began itself): the link's app, as
	// before: no computer, no card.
	if code := r.b.doWith(tok, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: "true"}, nil, hdr); code != http.StatusForbidden {
		t.Fatalf("no turn here, ir sh box: %d", code)
	}
	r.b.s.originNotice(session.Notice{Kind: session.NoticeTurnStart, Session: r.far})
	if code := r.b.doWith(tok, "POST", "/v1/internal/terms/run", api.TermRun{Computer: "box", Line: "true"}, nil, hdr); code != http.StatusForbidden {
		t.Fatalf("a turn A began, ir sh box: %d", code)
	}
	r.b.s.originNotice(session.Notice{Kind: session.NoticeTurnEnd, Session: r.far})
	if ns := r.grants(); len(ns) != 0 {
		t.Fatalf("cards: %+v", ns)
	}
}

// The rest of a computer at B as the far agent's ir reaches it, as an agent run at B does (kumo,
// 2026-12-09: 远端和本地一样): the computers it may use (GET internal/apps: as B gives them to
// the person whose turn it is), the terminals (ir sh's list), a folder listed (GET
// internal/files), and ir cp between it and the agent's own computer (A's), either way, a file
// and a folder. The owner's turn: all of it, a path outside the folders a card for the owner;
// another's turn and a guest's: refused as theirs, no card.
func TestFarAgentCallersFiles(t *testing.T) {
	t.Parallel()
	r := newFarRig(t)
	here := t.TempDir() // at the agent's own computer
	if err := os.WriteFile(filepath.Join(here, "up.txt"), []byte("from A"), 0o644); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(r.g.root, "dir", "sub")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "a.txt"), []byte("deep"), 0o644); err != nil {
		t.Fatal(err)
	}
	// computers: the computers an answer of GET internal/apps lists.
	computers := func(raw string) []string {
		var apps api.Apps
		_ = json.Unmarshal([]byte(raw), &apps)
		var ids []string
		for _, x := range apps.Apps {
			if x.Computer != nil {
				ids = append(ids, x.ID)
			}
		}
		slices.Sort(ids)
		return ids
	}
	// asPerson: GET internal/apps as B gives it to login in person.
	asPerson := func(login string) (int, []string) {
		var apps api.Apps
		code := r.b.asLogin(r.b.s.webToken, login, "GET", "/v1/internal/apps", nil, &apps)
		b, _ := json.Marshal(apps)
		return code, computers(string(b))
	}
	listing := "/v1/internal/files?path=" + url.QueryEscape("box:"+r.g.root)
	read := func(p string) string {
		b, _ := os.ReadFile(p)
		return string(b)
	}
	cp := func(from, to string) (int, string) {
		return r.ir("POST", "/v1/internal/files/copy", api.Copy{From: from, To: to})
	}

	// The owner's turn.
	r.call(r.kumo)
	code, raw := r.ir("GET", "/v1/internal/apps", nil)
	pc, pids := asPerson(r.kumo)
	if ids := computers(raw); code != 200 || !slices.Contains(ids, r.g.id) || pc != 200 || !slices.Equal(ids, pids) {
		t.Fatalf("the owner's turn, its computers: %d %v; the owner's own: %d %v", code, ids, pc, pids)
	}
	if code, raw := r.sh("true"); code != 200 {
		t.Fatalf("ir sh box: %d %s", code, raw)
	}
	var ts []api.Term
	if code, raw := r.ir("GET", "/v1/internal/terms?mine", nil); code != 200 || json.Unmarshal([]byte(raw), &ts) != nil || !slices.ContainsFunc(ts, func(x api.Term) bool { return x.Computer == r.g.id }) {
		t.Fatalf("the owner's turn, its terminals: %d %s", code, raw)
	}
	var l api.DirListing
	if code, raw := r.ir("GET", listing, nil); code != 200 || json.Unmarshal([]byte(raw), &l) != nil || !slices.ContainsFunc(l.Entries, func(e api.DirEntry) bool { return e.Name == "note.txt" }) {
		t.Fatalf("the owner's turn, box listed: %d %s", code, raw)
	}
	if code, raw := cp("box:"+filepath.Join(r.g.root, "note.txt"), here); code != 200 || strings.Contains(raw, `"error"`) || read(filepath.Join(here, "note.txt")) != "hello from box" {
		t.Fatalf("the owner's turn, ir cp from box: %d %s", code, raw)
	}
	if code, raw := cp(filepath.Join(here, "up.txt"), "box:"+r.g.root); code != 200 || strings.Contains(raw, `"error"`) || read(filepath.Join(r.g.root, "up.txt")) != "from A" {
		t.Fatalf("the owner's turn, ir cp to box: %d %s", code, raw)
	}
	r.done(r.kumo)
	r.call(r.kumo)
	if code, raw := cp("box:"+filepath.Join(r.g.root, "dir"), here); code != 200 || strings.Contains(raw, `"error"`) || read(filepath.Join(here, "dir", "sub", "a.txt")) != "deep" {
		t.Fatalf("the owner's turn, a folder from box: %d %s", code, raw)
	}
	if code, raw := cp("box:"+r.secret, here); code != http.StatusForbidden || !strings.Contains(raw, "not under the folders") {
		t.Fatalf("the owner's turn, ir cp from outside: %d %s", code, raw)
	}
	ns := r.grants()
	if len(ns) != 1 || ns[0].Session != r.far || ns[0].Path != r.g.other {
		t.Fatalf("cards: %+v", ns)
	}
	if code := r.b.asLogin(r.b.s.webToken, r.kumo, "POST", "/v1/internal/needs/"+ns[0].ID, api.NeedAnswer{}, nil); code != 200 {
		t.Fatalf("the owner lets it go: %d", code)
	}
	r.done(r.kumo)

	// Another's turn, and a guest's.
	for _, who := range []string{r.other, r.guest} {
		r.call(who)
		code, raw := r.ir("GET", "/v1/internal/apps", nil)
		pc, pids := asPerson(who)
		if ids := computers(raw); code != pc || !slices.Equal(ids, pids) {
			t.Fatalf("%s's turn, its computers: %d %v; theirs: %d %v", who, code, ids, pc, pids)
		}
		ts = nil
		if code, raw := r.ir("GET", "/v1/internal/terms", nil); code != 200 || json.Unmarshal([]byte(raw), &ts) != nil || slices.ContainsFunc(ts, func(x api.Term) bool { return x.Computer == r.g.id }) {
			t.Fatalf("%s's turn, the terminals: %d %s", who, code, raw)
		}
		if code, raw := r.ir("GET", listing, nil); code != http.StatusForbidden {
			t.Fatalf("%s's turn, box listed: %d %s", who, code, raw)
		}
		if code, raw := cp("box:"+filepath.Join(r.g.root, "note.txt"), filepath.Join(here, "theirs.txt")); code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
			t.Fatalf("%s's turn, ir cp from box: %d %s", who, code, raw)
		}
		if code, raw := cp(filepath.Join(here, "up.txt"), "box:"+filepath.Join(r.g.root, "theirs.txt")); code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
			t.Fatalf("%s's turn, ir cp to box: %d %s", who, code, raw)
		}
		if ns := r.grants(); len(ns) != 0 {
			t.Fatalf("%s's turn made cards: %+v", who, ns)
		}
		r.done(who)
	}
	if _, err := os.Stat(filepath.Join(here, "theirs.txt")); err == nil {
		t.Fatal("copied in another's turn")
	}
}

// In a turn B's person called, A's agent uses both the person's computers at B and those its
// owner at A may use (kumo, 2026-12-09: an agent across a Link uses the machines in it); the owner
// is who made the link at A. A name at both is B's, <A>:<name> names A's; a computer at A of
// someone else's stays refused; a card at A goes to the owner.
func TestFarTurnBothSides(t *testing.T) {
	t.Parallel()
	ga := startBoxNamed(t, "pc") // A, with the owner's computer pc
	a := ga.l
	strangerID, strangerRoot := ga.join("stranger")
	boxA, boxARoot := ga.join("box") // the owner's too, named as B's is
	owner, someone := a.addPanel("akumo"), a.addPanel("someone")
	on := true
	for _, id := range []string{ga.id, strangerID, boxA} {
		a.want(200, "socket", "POST", "/v1/internal/computers/"+id+"/grant", api.ComputerGrant{Shell: &on}, nil)
	}
	for id, who := range map[string]string{ga.id: owner, boxA: owner, strangerID: someone} {
		if _, err := a.s.gate().SetOwner(id, who); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, text string) {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string {
		b, _ := os.ReadFile(p)
		return string(b)
	}
	write(filepath.Join(ga.root, "a.txt"), "from pc")
	write(filepath.Join(boxARoot, "a.txt"), "from A's box")
	write(filepath.Join(strangerRoot, "a.txt"), "not yours")
	write(filepath.Join(ga.other, "secret.txt"), "outside")

	r := newFarRigAt(t, a, owner)
	run := func(computer, cwd, line string) (int, string) {
		return r.ir("POST", "/v1/internal/terms/run", api.TermRun{Computer: computer, Cwd: cwd, Line: line})
	}
	cp := func(from, to string) (int, string) {
		return r.ir("POST", "/v1/internal/files/copy", api.Copy{From: from, To: to})
	}
	self := a.s.ownName()
	r.call(r.kumo)
	// Told them as its turn begins: the owner's at A by A's name.
	told := ""
	for deadline := time.Now().Add(10 * time.Second); told == "" && time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		p, _ := a.s.ss.Messages(r.far, 0, 0)
		for _, bl := range p.Blocks {
			if bl.Kind == api.BlockKindUser && strings.Contains(bl.Text, "HOLD") {
				told = bl.Text
			}
		}
	}
	if !strings.Contains(told, a.s.ownName()+":pc") || strings.Contains(told, "stranger") {
		t.Fatalf("told at A:\n%s", told)
	}

	// ir sh at the person's computer at B (box: B's, though A has one so named too), at the
	// owner's at A, and at A's box named by A's name.
	// ranAt: a terminal of the agent's at l's computer id (one file system for all: by where).
	ranAt := func(l *live, id string) bool {
		return slices.ContainsFunc(l.s.terms.List(), func(x *term.Terminal) bool { return x.Session == r.far && x.Computer == id })
	}
	if code, raw := r.sh("cat note.txt"); code != 200 || !strings.Contains(raw, "hello from box") || !ranAt(r.b, r.g.id) || ranAt(a, boxA) {
		t.Fatalf("ir sh box: %d %s", code, raw)
	}
	if code, raw := run("pc", ga.root, "cat a.txt"); code != 200 || !strings.Contains(raw, "from pc") || !ranAt(a, ga.id) {
		t.Fatalf("ir sh pc: %d %s", code, raw)
	}
	if code, raw := run(self, "box:"+boxARoot, "cat a.txt"); code != 200 || !strings.Contains(raw, "from A's box") || !ranAt(a, boxA) {
		t.Fatalf("ir sh %s:box (A's): %d %s", self, code, raw)
	}
	// B's own computer, to one who manages there: Bee:host (B no more refuses a far agent its
	// host: kumo, 2026-12-09, Link is free by default).
	if code, raw := run("Bee", "host:"+r.b.work, "true"); code != 200 || !ranAt(r.b, "") {
		t.Fatalf("ir sh Bee:host: %d %s", code, raw)
	}
	write(filepath.Join(r.b.work, "b.txt"), "from B's host")
	if code, raw := cp("Bee:host:"+filepath.Join(r.b.work, "b.txt"), "pc:"+ga.root); code != 200 || strings.Contains(raw, `"error"`) || read(filepath.Join(ga.root, "b.txt")) != "from B's host" {
		t.Fatalf("ir cp Bee:host to pc: %d %s", code, raw)
	}
	// Someone else's at A: refused, as to the owner's own turn.
	if code, raw := run("stranger", strangerRoot, "cat a.txt"); code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
		t.Fatalf("ir sh stranger: %d %s", code, raw)
	}
	// A name of neither: both lists.
	if code, raw := run("nowhere", "", "true"); code != http.StatusUnprocessableEntity || !strings.Contains(raw, "pc") || !strings.Contains(raw, "box") || strings.Contains(raw, "stranger") {
		t.Fatalf("ir sh nowhere: %d %s", code, raw)
	}

	// ir cp between them, either way; someone else's refused.
	if code, raw := cp("box:"+filepath.Join(r.g.root, "note.txt"), "pc:"+ga.root); code != 200 || strings.Contains(raw, `"error"`) || read(filepath.Join(ga.root, "note.txt")) != "hello from box" {
		t.Fatalf("ir cp B's box to pc: %d %s", code, raw)
	}
	if code, raw := cp("pc:"+filepath.Join(ga.root, "a.txt"), "box:"+r.g.root); code != 200 || strings.Contains(raw, `"error"`) || read(filepath.Join(r.g.root, "a.txt")) != "from pc" {
		t.Fatalf("ir cp pc to B's box: %d %s", code, raw)
	}
	if code, raw := cp("stranger:"+filepath.Join(strangerRoot, "a.txt"), "pc:"+filepath.Join(ga.root, "theirs.txt")); code != http.StatusForbidden || !strings.Contains(raw, "owner only") {
		t.Fatalf("ir cp from stranger: %d %s", code, raw)
	}
	if _, err := os.Stat(filepath.Join(ga.root, "theirs.txt")); err == nil {
		t.Fatal("copied from someone else's computer")
	}

	// Outside pc's folders: a card at A, the owner's.
	if code, raw := cp("pc:"+filepath.Join(ga.other, "secret.txt"), "pc:"+ga.root); code != http.StatusForbidden {
		t.Fatalf("ir cp from outside pc: %d %s", code, raw)
	}
	ns := slices.DeleteFunc(a.s.asks.everything().Pending, func(n api.Need) bool { return n.Kind != api.NeedComputerGrant })
	if len(ns) != 1 || ns[0].Computer != ga.id || ns[0].Session != r.far || ns[0].Path != ga.other {
		t.Fatalf("cards at A: %+v", ns)
	}
	var mine api.Needs
	if code := a.asLogin(a.s.webToken, owner, "GET", "/v1/internal/needs", nil, &mine); code != 200 || !slices.ContainsFunc(mine.Pending, func(n api.Need) bool { return n.ID == ns[0].ID }) {
		t.Fatalf("the owner's needs at A: %d %+v", code, mine.Pending)
	}

	// The computers listed: B's and A's, each by its place.
	code, raw := r.ir("GET", "/v1/internal/apps", nil)
	var apps api.Apps
	if code != 200 || json.Unmarshal([]byte(raw), &apps) != nil {
		t.Fatalf("its computers: %d %s", code, raw)
	}
	names := map[string]bool{}
	for _, x := range apps.Apps {
		names[x.Name] = true
	}
	if !names["Bee:box"] || !names[self+":pc"] || !names[self+":box"] || names[self+":stranger"] {
		t.Fatalf("its computers: %v", names)
	}
	r.done(r.kumo)
}

// A link made by no person at A (the host's ir): A's agent has no owner there, so in a turn B
// called no computer at A is for it, and it is told why (kumo, 2026-12-09: a server has no owner;
// the host is no person). B's person's computers it uses all the same.
func TestFarTurnNoOwner(t *testing.T) {
	t.Parallel()
	ga := startBoxNamed(t, "pc")
	a := ga.l
	on := true
	a.want(200, "socket", "POST", "/v1/internal/computers/pc/grant", api.ComputerGrant{Shell: &on}, nil)
	if _, err := a.s.gate().SetOwner(ga.id, a.addPanel("akumo")); err != nil {
		t.Fatal(err)
	}
	r := newFarRigAt(t, a, "bare")
	r.call(r.kumo)
	if code, raw := r.ir("POST", "/v1/internal/terms/run", api.TermRun{Computer: "pc", Cwd: ga.root, Line: "true"}); code != http.StatusForbidden || !strings.Contains(raw, "no person at") {
		t.Fatalf("ir sh pc: %d %s", code, raw)
	}
	if code, raw := r.ir("POST", "/v1/internal/files/copy", api.Copy{From: "pc:" + ga.root, To: t.TempDir()}); code != http.StatusForbidden || !strings.Contains(raw, "no person at") {
		t.Fatalf("ir cp from pc: %d %s", code, raw)
	}
	if code, raw := r.sh("true"); code != 200 {
		t.Fatalf("ir sh box (B's): %d %s", code, raw)
	}
	var apps api.Apps
	if code, raw := r.ir("GET", "/v1/internal/apps", nil); code != 200 || json.Unmarshal([]byte(raw), &apps) != nil || slices.ContainsFunc(apps.Apps, func(x api.App) bool { return x.ID == ga.id }) {
		t.Fatalf("its computers: %d %s", code, raw)
	}
	if code, raw := r.ir("POST", "/v1/internal/terms/run", api.TermRun{Computer: "nowhere", Line: "true"}); code != http.StatusUnprocessableEntity || !strings.Contains(raw, "no person") {
		t.Fatalf("ir sh nowhere: %d %s", code, raw)
	}
	if ns := slices.DeleteFunc(a.s.asks.everything().Pending, func(n api.Need) bool { return n.Kind != api.NeedComputerGrant }); len(ns) != 0 {
		t.Fatalf("cards at A: %+v", ns)
	}
	r.done(r.kumo)
}
