package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/hub"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/store/storetest"
	"github.com/kumoSleeping/iridium/internal/testagent"
	"github.com/kumoSleeping/iridium/internal/update"
	"github.com/kumoSleeping/iridium/internal/webapp"
)

// A runtime that inherited the server may request a socket-preserving
// restart only onto the version already on disk, once.
func TestRuntimeUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake executable is a shell script")
	}
	s, _, dir := setup(t)
	exe := filepath.Join(dir, "iridium")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho iridium v1.2.34\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	restarts := 0
	s.Updater = update.New(update.Options{Current: "v1.2.0", Exe: exe, Restart: func() error { restarts++; return nil }})
	local, web := s.Handler(true), s.Handler(false)
	pid := strconv.Itoa(os.Getpid())
	post := func(h http.Handler, id, version string, agent bool) int {
		r := httptest.NewRequest("POST", "/v1/internal/update/runtime?pid="+id+"&version="+version, nil)
		if agent {
			r.Header.Set(HeaderAgent, "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	const next = "v1.2.34"
	if post(web, pid, next, false) < 400 || post(local, pid, next, true) < 400 ||
		post(local, "0", next, false) != 409 || post(local, pid, "v1.2.3", false) != 409 || restarts != 0 {
		t.Fatalf("invalid handover accepted, %d restarts", restarts)
	}
	if got := post(local, pid, next, false); got != 204 || restarts != 1 || s.Updater.State().Phase != "restarting" {
		t.Fatalf("handover: %d, %d restarts, %+v", got, restarts, s.Updater.State())
	}
	if post(local, pid, next, false) != 503 || restarts != 1 {
		t.Fatal("another restart while handing over")
	}
}

func TestUpdateStateSocketPIDAndManaged(t *testing.T) {
	s, _, _ := setup(t)
	was := runtimeManaged
	t.Cleanup(func() { runtimeManaged = was })

	local, web := s.Handler(true), s.Handler(false)
	get := func(h http.Handler, agent bool) api.UpdateState {
		t.Helper()
		r := httptest.NewRequest("GET", "http://127.0.0.1/v1/internal/update", nil)
		if agent {
			r.Header.Set(HeaderAgent, "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /v1/internal/update = %d", w.Code)
		}
		var st api.UpdateState
		if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		return st
	}

	runtimeManaged = func() bool { return true }
	if st := get(local, false); st.PID != os.Getpid() || !st.Managed {
		t.Fatalf("local bare managed: %+v", st)
	}
	if st := get(web, false); st.PID != 0 || st.Managed {
		t.Fatalf("web request leaked pid/managed: %+v", st)
	}
	if st := get(local, true); st.PID != 0 || st.Managed {
		t.Fatalf("agent request leaked pid/managed: %+v", st)
	}

	runtimeManaged = func() bool { return false }
	if st := get(local, false); st.PID != os.Getpid() || st.Managed {
		t.Fatalf("local bare foreground serve: %+v", st)
	}
}

// daemon is one run of the daemon on a state that outlives it.
type daemon struct {
	base string
	stop func()
	srv  *Server
}

func runDaemon(t *testing.T, cfg config.Config, st *store.Store, l *platform.Direct) *daemon {
	t.Helper()
	h := hub.New()
	var srv *Server
	logf := testagent.Logf(t)
	m, err := session.New(session.Options{Config: cfg, Store: st, Hub: h, Launcher: l, Exe: os.Args[0], UnitPrefix: "iridium-test-", Logf: logf, Poll: 10 * time.Millisecond, ReadEvery: 20 * time.Millisecond, Tag: func(id string) string { return srv.Tag(id) }})
	if err != nil {
		t.Fatal(err)
	}
	// As the daemon does (cmd/iridium): the old sessions moved before any is taken up.
	m.Load()
	AfterLoad(cfg, m, logf)
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	srv = New(cfg, m, h, logf)
	srv.relay.RequireTurnMark = false              // The restart fixture echoes messages without calling ir, as in start.
	srv.Home = filepath.Join(cfg.StateDir, "home") // the scratch folder made there
	logInHere(t, srv)
	tcp, unix, err := srv.Listen()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, tcp, unix) }()
	d := &daemon{base: "http://" + tcp.Addr().String(), srv: srv}
	d.stop = func() { cancel(); <-done; srv.Close(); m.Close() }
	return d
}

// handshaken waits until session id's agent, running on over a restart, has answered this daemon's
// own handshake: its open asks are told again by it, one answered before that too. Its models are
// said then, not by what an earlier daemon had of it.
func handshaken(t *testing.T, s *Server, id string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if at, _ := s.m.ModelsSaid(id); !at.IsZero() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: the agent never answered the new daemon", id)
		}
	}
}

// After a restart, over HTTP: the open ask of a channel's agent is back with its card and POST
// /v1/internal/button ends the turn, its reply said in the channel; the context and the quota
// come back as last read, on GET and on the stream.
func TestRestartOverHTTP(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	os.MkdirAll(bin, 0o700)
	cfg := config.Default()
	cfg.Listen = "127.0.0.1:0"
	cfg.StateDir = filepath.Join(root, "state")
	cfg.Socket = testagent.Socket(t)
	cfg.ClaudeHome = filepath.Join(root, "claude")
	cfg.Programs = testagent.Programs(t, bin)
	work := filepath.Join(root, "work")
	os.MkdirAll(work, 0o700)
	os.MkdirAll(cfg.StateDir, 0o700)
	st := storetest.Open(t, filepath.Join(cfg.StateDir, "iridium.db"))
	l := &platform.Direct{}
	t.Cleanup(func() { testagent.KillAll(l, "iridium-test-", session.HoldRoot(cfg.StatePath())) })
	c := stateClient(cfg.StatePath())
	state := func(base, id string) api.SessionState {
		var s api.SessionState
		if code := call(t, c, "GET", base+"/v1/internal/sessions/"+id, nil, &s); code != 200 {
			t.Fatalf("state: %d", code)
		}
		return s
	}
	wait := func(base, id, what string, ok func(api.SessionState) bool) api.SessionState {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if s := state(base, id); ok(s) {
				return s
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s: %+v", what, state(base, id))
			}
		}
	}

	d := runDaemon(t, cfg, st, l)
	created, _ := createAt(t, c, d.base, api.NewSession{Agent: api.AgentClaude, Cwd: atHost(work), Text: "first"})
	// The channel made, and its agent's session: the ask, the context and the state are the
	// session's; what is said to it is said in the channel.
	ch := created
	id := agentAt(t, c, d.base, ch)
	before := wait(d.base, id, "the context", func(s api.SessionState) bool { return s.Context != nil && s.Status == api.StatusIdle })
	_, sent := sendAt(t, c, d.base, ch, api.Send{Text: "please ASK"})
	if sent.Seq == 0 {
		t.Fatalf("not said in the channel: %+v", sent)
	}
	wait(d.base, id, "the ask", func(s api.SessionState) bool { return s.Status == api.StatusWaiting })
	d.stop()

	d = runDaemon(t, cfg, st, l)
	defer d.stop()
	handshaken(t, d.srv, id)
	s := wait(d.base, id, "the ask again", func(s api.SessionState) bool { return s.Live && len(s.Asks) == 1 && s.Asks[0].Card != nil })
	if s.Context == nil || s.Context.At != before.Context.At || s.Context.Used != before.Context.Used {
		t.Errorf("context after the restart: %+v, before %+v", s.Context, before.Context)
	}

	// The stream's first state: the context's parts, as last read; the quota as asked for.
	got := map[string]json.RawMessage{}
	states := watchStates(t, d.base, nil, "context:"+id)
	for deadline := time.After(5 * time.Second); len(got) < 1; {
		select {
		case st := <-states:
			var e struct {
				Key   string          `json:"key"`
				Value json.RawMessage `json:"value"`
			}
			json.Unmarshal(st.Data, &e)
			got[e.Key] = e.Value
		case <-deadline:
			t.Fatalf("states after the restart: %d", len(got))
		}
	}
	var cx api.Context
	var q api.Quota
	json.Unmarshal(got["context:"+id], &cx)
	if code := call(t, c, "GET", d.base+"/v1/internal/quota", nil, &q); code != 200 {
		t.Fatalf("quota: %d", code)
	}
	if cx.Used != 100 || len(cx.Categories) == 0 || cx.At != before.Context.At {
		t.Errorf("context:<id> after the restart: %s", got["context:"+id])
	}
	if len(q.Agents) != 1 || len(q.Agents[0].Windows) != 1 || q.Agents[0].At == 0 {
		t.Errorf("quota after the restart: %+v", q)
	}

	if code := answerAt(t, c, d.base, api.CardAnswer{Card: s.Asks[0].Card.ID, Option: "allow"}); code != 200 {
		t.Fatalf("answer: %d", code)
	}
	// The fake agent answers "ok: " and what it was given: the words under their number in the
	// channel. Its reply is the session's last words, and is said in the channel.
	reply := "ok: #" + itoa(sent.Seq) + ": please ASK"
	wait(d.base, id, "the reply", func(s api.SessionState) bool {
		return s.Last != nil && strings.HasPrefix(s.Last.Text, reply) && s.Status == api.StatusIdle
	})
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var said satori.BidiList[satori.Message]
		satAt(t, c, d.base, "message.list", map[string]any{"channel_id": ch}, &said)
		if slices.ContainsFunc(said.Data, func(m satori.Message) bool {
			return m.User != nil && m.User.ID == ident.AgentOf(d.srv.self, id) && strings.HasPrefix(m.Content, reply)
		}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the reply not said in the channel: %+v", said.Data)
		}
	}
}

// The channel list writes who the latest message mentions by name, after a restart as before it.
func TestChannelListNamesTheMentioned(t *testing.T) {
	t.Parallel()
	r := newRestartRig(t)
	l, stop := r.up()
	ch := l.create(200, "socket", api.NewSession{Cwd: atHost(r.work)})
	alice, err := l.s.gate().CreateWebLogin("alice")
	if err != nil {
		t.Fatal(err)
	}
	l.s.joined(webapp.Joined{Endpoint: alice})
	l.wantSat(200, "socket", "message.create", map[string]any{"channel_id": ch, "content": `<at id="` + l.s.personID(alice.ID) + `"/> hello`}, nil)
	named := func(when string) {
		t.Helper()
		var cl satori.List[satori.Channel]
		l.wantSat(200, "socket", "channel.list", nil, &cl)
		i := slices.IndexFunc(cl.Data, func(c satori.Channel) bool { return c.ID == ch })
		if i < 0 || cl.Data[i].Data == nil || cl.Data[i].Data.Last == nil || !strings.Contains(cl.Data[i].Data.Last.Text, "@alice hello") {
			t.Fatalf("%s: %+v", when, cl.Data)
		}
	}
	named("as it was said")
	stop()
	l, _ = r.up()
	named("after a restart")
}
