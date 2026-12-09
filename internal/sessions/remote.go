package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/session"
)

// callTimeout bounds a call whose context has no deadline.
const callTimeout = 30 * time.Second

var bg = context.Background()

// Remote is the sessions another Iridium runs for this one (B's side), as Sessions: each call
// made there over the connection it dialed (Attach). Its sessions' states carry App as their
// Iridium: where they are, and not here.
type Remote struct {
	App string // that Iridium, as an app here
	// Notify is told each notice of its sessions; OnState, each state of one ({key, value}, the
	// value's Iridium made App); OnDraft, each piece of what one's agent writes. Set before Attach.
	Notify  func(session.Notice)
	OnState func(key string, value json.RawMessage)
	OnDraft func(api.DraftEvent)
	// OnConnect is told each time that Iridium connects, its hello had.
	OnConnect func()
	// Takes is what this Iridium takes of that one beyond the calls (Hello.Takes), told it as it
	// connects.
	Takes []string
	// Here makes a state of that Iridium's this one's: what this one keeps of the session itself
	// (its name, group, channels here), over that one's. nil: its Iridium alone.
	Here func(st *api.SessionState)
	// Caller completes what a call of session id says of whose it is, before it goes (SendAs):
	// who where it says none, that one's face (session.Call's Who, Name, Face; docs/link.md
	// "用量"). nil: as it is.
	Caller func(id string, c session.Call) session.Call
	// Login is the login of that Iridium's session id was asked of it as (Open's Login), to ask it
	// to carry it on again (Archive). nil: none.
	Login func(id string) string
	// SetArchived keeps session id archived here (on) or not, where this Iridium keeps its own
	// sessions' (Archive); its states say it (Here).
	SetArchived func(id string, on bool) error

	mu      sync.Mutex
	conn    Conn
	hello   Hello
	next    int64
	waiting map[int64]chan Msg
	watched []string
	last    map[string]*api.SessionState // each session's last state, for when it is offline
	// from: where each input given here came from (SendAs); turnFrom, the turn's going on in
	// each session: its notices say them, not where that Iridium has them from (Peer.From).
	from     map[string]string
	turnFrom map[string]string
}

// Gives: that Iridium said it sends what (Hello.Gives), as it last connected.
func (r *Remote) Gives(what string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Contains(r.hello.Gives, what)
}

// NewRemote is the sessions app's Iridium runs for this one.
func NewRemote(app string) *Remote {
	return &Remote{App: app, waiting: map[int64]chan Msg{}, last: map[string]*api.SessionState{}, from: map[string]string{}, turnFrom: map[string]string{}}
}

// Attach serves connection c, dialed by that Iridium, till it or ctx ends: its first message is
// its hello. One connection at a time: a new one takes the place of the last.
func (r *Remote) Attach(ctx context.Context, c Conn) error {
	m, err := c.Read(ctx)
	if err != nil {
		return err
	}
	if m.Hello == nil || !slices.Contains(m.Hello.Gives, TakesIr) {
		return refuse(c, fmt.Errorf("sessions: app %s: %w", r.App, ErrPeerOld))
	}
	r.mu.Lock()
	r.conn, r.hello = c, *m.Hello
	watched := slices.Clone(r.watched)
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.conn == c {
			r.conn = nil
			for id, ch := range r.waiting {
				close(ch)
				delete(r.waiting, id)
			}
		}
		r.mu.Unlock()
		r.offline()
	}()
	if err := c.Write(ctx, Msg{Sub: &watched}); err != nil {
		return err
	}
	// After the Sub, at once: that Iridium waits for it (HelloWait).
	if err := c.Write(ctx, Msg{Hello: &Hello{Takes: r.Takes}}); err != nil {
		return err
	}
	if r.OnConnect != nil {
		go r.OnConnect()
	}
	for {
		m, err := c.Read(ctx)
		if err != nil {
			return err
		}
		switch {
		case m.ID != 0:
			r.mu.Lock()
			ch := r.waiting[m.ID]
			delete(r.waiting, m.ID)
			r.mu.Unlock()
			if ch != nil {
				ch <- m
			}
		case m.Notice != nil:
			n := r.ours(*m.Notice)
			if r.Notify != nil {
				r.Notify(n)
			}
		case m.State != nil:
			r.state(m.State)
		case m.Draft != nil:
			if r.OnDraft != nil {
				r.OnDraft(*m.Draft)
			}
		}
	}
}

// ours is notice n as this Iridium's own would be: where its turn came from, here.
func (r *Remote) ours(n session.Notice) session.Notice {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch n.Kind {
	case session.NoticeTurnStart:
		delete(r.turnFrom, n.Session)
		if f, ok := r.from[n.Input]; ok {
			r.turnFrom[n.Session] = f
		}
	case session.NoticeTaken:
		if f, ok := r.from[n.Text]; ok {
			r.turnFrom[n.Session] = f
		}
	}
	if n.From != "" {
		n.From = r.turnFrom[n.Session] // none known: no one here's
	}
	if n.Kind == session.NoticeTurnEnd || n.Kind == session.NoticeEnded {
		delete(r.turnFrom, n.Session)
	}
	return n
}

// OwnIDs: that Iridium, connected, answers Open with the ID the session has there (Hello.OwnIDs).
func (r *Remote) OwnIDs() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conn != nil && r.hello.OwnIDs
}

// forget: session id is no session of that Iridium's here any more: its last state goes.
func (r *Remote) forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.last, id)
	delete(r.turnFrom, id)
}

// Online: that Iridium is connected.
func (r *Remote) Online() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conn != nil
}

// Follow makes ids the sessions whose notices, states and drafts come (all of them, each time).
func (r *Remote) Follow(ids []string) {
	r.mu.Lock()
	r.watched = slices.Clone(ids)
	c := r.conn
	r.mu.Unlock()
	if c != nil {
		_ = c.Write(context.Background(), Msg{Sub: &ids})
	}
}

// state takes a state of A's hub: a session's, made where it is here.
func (r *Remote) state(raw json.RawMessage) {
	var ev struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal(raw, &ev) != nil || string(ev.Value) == "null" {
		return // none there yet: what is here stays
	}
	v := ev.Value
	if id, ok := cutPrefix(ev.Key, "session:"); ok {
		var st api.SessionState
		if json.Unmarshal(v, &st) == nil && st.ID != "" {
			r.here(&st)
			r.mu.Lock()
			r.last[id] = &st
			r.mu.Unlock()
			v, _ = json.Marshal(st)
		}
	}
	if r.OnState != nil {
		r.OnState(ev.Key, v)
	}
}

// here makes st, a state of A's, one of B's: at A.
func (r *Remote) here(st *api.SessionState) {
	if r.Here != nil {
		r.Here(st)
	}
	st.Computer, st.Node, st.Offline = "", r.App, false
}

// Seed is session st.ID's last state as kept from before (this Iridium restarted): what it says
// while that Iridium is not connected.
func (r *Remote) Seed(st api.SessionState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last[st.ID] == nil {
		r.last[st.ID] = &st
	}
}

// Last is session id's last state as said here, offline or not; nil none.
func (r *Remote) Last(id string) *api.SessionState {
	r.mu.Lock()
	defer r.mu.Unlock()
	if st := r.last[id]; st != nil {
		cp := *st
		return &cp
	}
	return nil
}

// offline says each session's last state again, offline.
func (r *Remote) offline() {
	r.mu.Lock()
	var out []api.SessionState
	for _, st := range r.last {
		st.Offline = true
		out = append(out, *st)
	}
	r.mu.Unlock()
	if r.OnState == nil {
		return
	}
	for _, st := range out {
		b, _ := json.Marshal(st)
		r.OnState("session:"+st.ID, b)
	}
}

func cutPrefix(s, p string) (string, bool) {
	if len(s) >= len(p) && s[:len(p)] == p {
		return s[len(p):], true
	}
	return s, false
}

// call makes method there with args; out, what it gave, in order (pointers).
func (r *Remote) call(ctx context.Context, method string, out []any, args ...any) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, callTimeout)
		defer cancel()
	}
	m := Msg{M: method}
	for _, a := range args {
		b, err := json.Marshal(a)
		if err != nil {
			return err
		}
		m.A = append(m.A, b)
	}
	r.mu.Lock()
	c := r.conn
	if c == nil {
		r.mu.Unlock()
		return ErrOffline
	}
	if !slices.Contains(r.hello.Methods, method) {
		r.mu.Unlock()
		return fmt.Errorf("%w (no %s)", ErrOlder, method)
	}
	r.next++
	m.ID = r.next
	ch := make(chan Msg, 1)
	r.waiting[m.ID] = ch
	r.mu.Unlock()
	drop := func() {
		r.mu.Lock()
		delete(r.waiting, m.ID)
		r.mu.Unlock()
	}
	if err := c.Write(ctx, m); err != nil {
		drop()
		return ErrOffline
	}
	select {
	case <-ctx.Done():
		drop()
		return ctx.Err()
	case got, ok := <-ch:
		if !ok {
			return ErrOffline
		}
		if got.E != nil {
			return got.E.err()
		}
		for i, o := range out {
			if i < len(got.R) {
				if err := json.Unmarshal(got.R[i], o); err != nil {
					return err
				}
			}
		}
		return nil
	}
}

// Open asks that Iridium for a session, as o says: its ID.
func (r *Remote) Open(ctx context.Context, o Open) (string, error) {
	var id string
	err := r.call(ctx, "Open", []any{&id}, o)
	return id, err
}

// Close tells that Iridium this one has done with session id.
func (r *Remote) Close(ctx context.Context, id string) error {
	return r.call(ctx, "Close", nil, id)
}

// Choices is what a session of login, shared with this Iridium there, may be started with.
func (r *Remote) Choices(ctx context.Context, login string) (api.AgentChoices, error) {
	var c api.AgentChoices
	err := r.call(ctx, "Choices", []any{&c}, login)
	return c, err
}

// PatchAgent changes its agent there as p says (its name, its colour); its state is read again
// at once and told (OnState), what it is called here settled before the caller goes on.
func (r *Remote) PatchAgent(ctx context.Context, id string, p AgentPatch) error {
	if err := r.call(ctx, "PatchAgent", nil, id, p); err != nil {
		return err
	}
	r.told(id)
	return nil
}

// Card, Memories, Face, ForgetMemory: its agent's card there.
func (r *Remote) Card(ctx context.Context, id string) (c AgentCard, err error) {
	err = r.call(ctx, "Card", []any{&c}, id)
	return
}
func (r *Remote) Memories(ctx context.Context, id string) (m []api.Memory, err error) {
	err = r.call(ctx, "Memories", []any{&m}, id)
	return
}
func (r *Remote) Face(ctx context.Context, id string) (img []byte, v string, err error) {
	err = r.call(ctx, "Face", []any{&img, &v}, id)
	return
}
func (r *Remote) ForgetMemory(ctx context.Context, id string, memory int64) error {
	return r.call(ctx, "ForgetMemory", nil, id, memory)
}

// Archive: archived (on), kept so here (SetArchived), its last state what is said of it once
// that Iridium is done with it (Close, the server's, once it is in no channel). Back: that
// Iridium asked to carry it on (Open with it as Resume, by the login it was asked of as: Login).
func (r *Remote) Archive(ctx context.Context, id string, on bool) error {
	if !on {
		login := ""
		if r.Login != nil {
			login = r.Login(id)
		}
		got, err := r.Open(ctx, Open{Login: login, Resume: id, Only: true})
		if err != nil {
			return err
		}
		if got != id {
			return fmt.Errorf("%w: that Iridium carries it on as %s", session.ErrNotFound, got)
		}
	}
	if r.SetArchived != nil {
		if err := r.SetArchived(id, on); err != nil {
			return err
		}
	}
	r.told(id)
	return nil
}

// told says session id's state as it is now (State) to OnState, as a push.
func (r *Remote) told(id string) {
	st, err := r.State(id)
	if err != nil || r.OnState == nil {
		return
	}
	b, _ := json.Marshal(st)
	r.OnState("session:"+id, b)
}

// The calls of Sessions, each made there.

func (r *Remote) State(id string) (*api.SessionState, error) {
	var st api.SessionState
	if err := r.call(bg, "State", []any{&st}, id); err != nil {
		r.mu.Lock()
		last := r.last[id]
		r.mu.Unlock()
		// Not connected, or archived here (that Iridium done with it: Peer.Close, none of its
		// there any more): as it was last said.
		if offline := errors.Is(err, ErrOffline); last != nil && (offline || errors.Is(err, session.ErrNotFound)) {
			cp := *last
			if r.Here != nil {
				r.Here(&cp)
			}
			if offline || cp.Archived {
				cp.Computer, cp.Node, cp.Offline = "", r.App, offline
				return &cp, nil
			}
		}
		return nil, err
	}
	r.here(&st)
	r.mu.Lock()
	r.last[id] = &st
	r.mu.Unlock()
	cp := st
	return &cp, nil
}

// Where is its last state's row (no call): the same whether that Iridium is connected or not.
func (r *Remote) Where(id string) (api.Session, bool) {
	r.mu.Lock()
	last := r.last[id]
	r.mu.Unlock()
	if last == nil {
		if st, err := r.State(id); err == nil {
			return st.Session, true
		}
		return api.Session{}, false
	}
	s := last.Session
	s.Offline = !r.Online()
	return s, true
}

// End is how far the record goes there now; an Iridium there from before End (ErrOlder), or
// one not reached: as its state says.
func (r *Remote) End(id string) (end int64, err error) {
	if err = r.call(bg, "End", []any{&end}, id); err == nil {
		return end, nil
	}
	st, err := r.State(id)
	if err != nil {
		return 0, err
	}
	return st.End, nil
}

func (r *Remote) Messages(id string, before, after int64) (p api.MessagePage, err error) {
	err = r.call(bg, "Messages", []any{&p}, id, before, after)
	return
}
func (r *Remote) Raw(id string, before, after int64) (p api.MessagePage, err error) {
	err = r.call(bg, "Raw", []any{&p}, id, before, after)
	return
}
func (r *Remote) Full(id, at string) (s string, err error) {
	err = r.call(bg, "Full", []any{&s}, id, at)
	return
}
func (r *Remote) Image(ctx context.Context, id, at string, n int) (name string, data []byte, err error) {
	err = r.call(ctx, "Image", []any{&name, &data}, id, at, n)
	return
}
func (r *Remote) InTurn(id string) (in, known bool) {
	_ = r.call(bg, "InTurn", []any{&in, &known}, id)
	return
}
func (r *Remote) AskKind(id, request string) (k string) {
	_ = r.call(bg, "AskKind", []any{&k}, id, request)
	return
}
func (r *Remote) IsCommand(id, text string) (ok bool) {
	_ = r.call(bg, "IsCommand", []any{&ok}, id, text)
	return
}
func (r *Remote) RunsItself(id, text string) (ok bool) {
	_ = r.call(bg, "RunsItself", []any{&ok}, id, text)
	return
}
func (r *Remote) Quota(ctx context.Context, id string, refresh bool) (q *api.AgentQuota, err error) {
	err = r.call(ctx, "Quota", []any{&q}, id, refresh)
	return q, err
}
func (r *Remote) Usage(ctx context.Context, id string, ask UsageAsk) (u api.Usage, err error) {
	err = r.call(ctx, "Usage", []any{&u}, id, ask)
	return
}

func (r *Remote) SessionPresets(ctx context.Context, id string) (p api.Presets, err error) {
	err = r.call(ctx, "SessionPresets", []any{&p}, id)
	return
}
func (r *Remote) FileRead(ctx context.Context, id, ref string, offset, length int64) (f api.FileRef, b []byte, err error) {
	err = r.call(ctx, "FileRead", []any{&f, &b}, id, ref, offset, length)
	return
}
func (r *Remote) UploadPart(ctx context.Context, id, upload, name string, size, offset int64, data []byte, sum string) (u api.Upload, err error) {
	err = r.call(ctx, "UploadPart", []any{&u}, id, upload, name, size, offset, data, sum)
	return
}
func (r *Remote) SendAs(ctx context.Context, id, want, text string, call session.Call, steer bool, images ...agent.Image) (input string, queued bool, err error) {
	// The Iridium it runs at names this one itself (Peer.Ir).
	call.Ir = ""
	if r.Caller != nil {
		call = r.Caller(id, call)
	}
	err = r.call(ctx, "SendAs", []any{&input, &queued}, id, want, text, call, steer, images)
	if err == nil && input != "" {
		r.mu.Lock()
		if len(r.from) > 1000 {
			clear(r.from)
		}
		r.from[input] = call.From
		r.mu.Unlock()
	}
	return
}
func (r *Remote) SendIfRunning(ctx context.Context, id, want string, line assemble.Injection) (ok bool, err error) {
	err = r.call(ctx, "SendIfRunning", []any{&ok}, id, want, line)
	return
}
func (r *Remote) EditQueued(id, input, text string) error {
	return r.call(bg, "EditQueued", nil, id, input, text)
}
func (r *Remote) DeleteQueued(id, input string) error {
	return r.call(bg, "DeleteQueued", nil, id, input)
}
func (r *Remote) Requeue(ctx context.Context, id string, inputs []string) error {
	return r.call(ctx, "Requeue", nil, id, inputs)
}
func (r *Remote) Continue(ctx context.Context, id string) error {
	return r.call(ctx, "Continue", nil, id)
}
func (r *Remote) Steer(ctx context.Context, id, input string) error {
	return r.call(ctx, "Steer", nil, id, input)
}
func (r *Remote) Interrupt(ctx context.Context, id string) error {
	return r.call(ctx, "Interrupt", nil, id)
}
func (r *Remote) Stop(ctx context.Context, id string) error { return r.call(ctx, "Stop", nil, id) }
func (r *Remote) StopTask(ctx context.Context, id, task string) error {
	return r.call(ctx, "StopTask", nil, id, task)
}
func (r *Remote) Answer(ctx context.Context, id string, a api.Answer) error {
	return r.call(ctx, "Answer", nil, id, a)
}
func (r *Remote) AnswerCard(ctx context.Context, a api.CardAnswer) error {
	return r.call(ctx, "AnswerCard", nil, a)
}
func (r *Remote) Press(ctx context.Context, id, from, button string, u session.PressUser) (app string, err error) {
	err = r.call(ctx, "Press", []any{&app}, id, from, button, u)
	return
}
func (r *Remote) SetModel(ctx context.Context, id, model string) error {
	return r.call(ctx, "SetModel", nil, id, model)
}
func (r *Remote) SetEffort(ctx context.Context, id, effort string) error {
	return r.call(ctx, "SetEffort", nil, id, effort)
}
func (r *Remote) SetPreset(ctx context.Context, id, preset string) error {
	return r.call(ctx, "SetPreset", nil, id, preset)
}
func (r *Remote) SetUltracode(ctx context.Context, id string, on bool) error {
	return r.call(ctx, "SetUltracode", nil, id, on)
}

func (r *Remote) SetMode(ctx context.Context, id, mode string) error {
	return r.call(ctx, "SetMode", nil, id, mode)
}
func (r *Remote) Rules(ctx context.Context, id string) (l []api.AllowRule, err error) {
	err = r.call(ctx, "Rules", []any{&l}, id)
	return
}
func (r *Remote) ClearRules(ctx context.Context, id string) error {
	return r.call(ctx, "ClearRules", nil, id)
}

// Shell: its run named as this Iridium names it (farRun), so that what it writes is asked of
// that Iridium by it (Router.FarRun, ShellRead).
func (r *Remote) Shell(ctx context.Context, id, line, cwd string) (st api.ShellStarted, err error) {
	if err = r.call(ctx, "Shell", []any{&st}, id, line, cwd); err == nil && st.Run != "" {
		st.Run = farRun(id, st.Run)
	}
	return
}
func (r *Remote) ShellRead(ctx context.Context, id, run string, from int64) (out api.ShellOutput, err error) {
	at, there, ok := cutRun(run)
	if !ok || at != id {
		return out, session.ErrNoRun
	}
	err = r.call(ctx, "ShellRead", []any{&out}, id, there, from)
	return
}
func (r *Remote) ShellStop(ctx context.Context, id, run string) error {
	at, there, ok := cutRun(run)
	if !ok || at != id {
		return session.ErrNoRun
	}
	return r.call(ctx, "ShellStop", nil, id, there)
}

// AskApproval is the agent's own, asked where it runs: never here.
func (r *Remote) AskApproval(ctx context.Context, id, reason string) (api.ApprovalState, error) {
	return api.ApprovalState{}, fmt.Errorf("%w: AskApproval is the agent's own, asked at the Iridium it runs at", session.ErrBadRequest)
}

// Watch: its notices go to Notify.
func (r *Remote) Watch(f func(session.Notice)) {}

// farRun is run, of session id at the Iridium that runs it, as this one names it:
// "<id>~<run>" (Router.FarRun, cutRun).
func farRun(id, run string) string { return id + "~" + run }

// cutRun is the session and the run there of run (farRun); false: none such.
func cutRun(run string) (id, there string, ok bool) {
	i := strings.LastIndexByte(run, '~')
	if i <= 0 || i == len(run)-1 {
		return "", "", false
	}
	return run[:i], run[i+1:], true
}

var _ Sessions = (*Remote)(nil)
