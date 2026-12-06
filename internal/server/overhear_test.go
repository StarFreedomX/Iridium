package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

func waitSessionStatus(t *testing.T, l *live, id string, want api.Status) {
	t.Helper()
	for d := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var st api.SessionState
		l.want(200, "web", "GET", "/v1/internal/sessions/"+id, nil, &st)
		if st.Status == want {
			return
		}
		if time.Now().After(d) {
			t.Fatalf("session %s status=%s, want %s", id, st.Status, want)
		}
	}
}

// A running agent in a multi-agent channel is given what is said there meanwhile into its turn
// (docs/inputs.md, timing 3): the channel's words with the messages alone, a file by its name
// only; an idle agent is never woken, and one the message wakes is given it once, as its call.
func TestChannelRunningOverhear(t *testing.T) {
	t.Parallel()
	l := start(t)

	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "hello"})
	l.waitReply("web", ch, "ok: hello")
	direct := l.agentOf(ch)

	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "worker"}, &ms)
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "sleeper"}, &ms)
	var worker, sleeper string
	for _, m := range ms.Members {
		switch m.Nick {
		case "worker":
			worker = m.Session
		case "sleeper":
			sleeper = m.Session
		}
	}
	if worker == "" || sleeper == "" {
		t.Fatalf("missing sessions: %+v", ms.Members)
	}

	// Start worker on a HOLD turn so it stays in agent.Running until a steered message arrives.
	if code, r := l.send("web", ch, api.Send{Text: "@worker HOLD"}); code != 200 || r.Seq == 0 {
		t.Fatalf("start worker: %d %+v", code, r)
	}
	waitSessionStatus(t, l, worker, api.StatusRunning)

	// Human sends an unmentioned message with an attachment path: worker is given it into its
	// turn (the file by its name); idle sleeper stays idle and gets nothing; the channel's first
	// agent, which it wakes, is given it as its call alone.
	code, r := l.send("web", ch, api.Send{Text: "also fix hover\n[附件] `/tmp/secret/shot.png`"})
	if code != 200 || r.Seq == 0 {
		t.Fatalf("send unmentioned: %d %+v", code, r)
	}

	var given *store.Injection
	for d := time.Now().Add(5 * time.Second); given == nil && time.Now().Before(d); time.Sleep(20 * time.Millisecond) {
		injs, err := l.s.st.Injections(worker, 10)
		if err != nil {
			t.Fatal(err)
		}
		for i, in := range injs {
			if in.Seq == r.Seq && in.Channel == ch {
				given = &injs[i]
			}
		}
	}
	if given == nil {
		t.Fatalf("worker was not given seq %d at work", r.Seq)
	}
	// The messages alone: no members, no Iridium's words; the file by its name.
	if rec := given.Record; !strings.Contains(rec, `"kind":"channel"`) || strings.Contains(rec, `"name":"members"`) || strings.Contains(rec, `"kind":"iridium"`) ||
		!strings.Contains(rec, "（附件：shot.png）") || strings.Contains(rec, "/tmp/secret") {
		t.Errorf("given at work: %s", rec)
	}

	// What it was given, it has read.
	var reads api.ChannelReads
	l.want(200, "web", "GET", "/v1/internal/channels/"+ch+"/reads", nil, &reads)
	var workerSeen int64
	for _, rd := range reads.Readers {
		if rd.Member == store.AgentMember(worker) {
			workerSeen = rd.Seq
		}
	}
	if workerSeen < r.Seq {
		t.Errorf("worker seen=%d, want >= %d", workerSeen, r.Seq)
	}

	// Idle sleeper must NOT be woken and must get no injection for r.Seq.
	var sleeperSt api.SessionState
	l.want(200, "web", "GET", "/v1/internal/sessions/"+sleeper, nil, &sleeperSt)
	if sleeperSt.Status == api.StatusRunning {
		t.Fatalf("idle sleeper was unexpectedly woken: %+v", sleeperSt)
	}
	sinjs, err := l.s.st.Injections(sleeper, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range sinjs {
		if in.Seq == r.Seq {
			t.Fatalf("idle sleeper unexpectedly got injection for seq %d: %+v", r.Seq, in)
		}
	}

	// The agent the message woke is given it once: its call.
	l.waitSaid("web", ch, "@claude ", "ok: #", "also fix hover")
	directInjs, err := l.s.st.Injections(direct, 10)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, in := range directInjs {
		if in.Seq == r.Seq {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the woken agent was given seq %d %d times, want once", r.Seq, n)
	}

	// What worker said back (the fake agent echoes what it is given): the file's name, never
	// its path.
	msgs := l.waitSaid("web", ch, "@worker", "also fix hover", "shot.png")
	for _, m := range msgs {
		if strings.Contains(m, "@worker") && strings.Contains(m, "/tmp/secret/shot.png") {
			t.Errorf("leaked raw attachment path: %s", m)
		}
	}
}

// A message calling another agent is given to one at work for the channel all the same, as what
// was said there (docs/inputs.md "旁听": messages that do not mention it are background): into
// its turn, the messages alone, no call of its own; the agent it calls is called.
func TestChannelRunningHearsOthersCalls(t *testing.T) {
	t.Parallel()
	l := start(t)

	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: l.work, Text: "hello"})
	l.waitReply("web", ch, "ok: hello")

	var ms api.ChannelMembers
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "worker"}, &ms)
	l.want(200, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Agent: api.AgentClaude, Nick: "other"}, &ms)
	var worker, other string
	for _, m := range ms.Members {
		switch m.Nick {
		case "worker":
			worker = m.Session
		case "other":
			other = m.Session
		}
	}
	if worker == "" || other == "" {
		t.Fatalf("missing sessions: %+v", ms.Members)
	}

	if code, r := l.send("web", ch, api.Send{Text: "@worker HOLD"}); code != 200 || r.Seq == 0 {
		t.Fatalf("start worker: %d %+v", code, r)
	}
	waitSessionStatus(t, l, worker, api.StatusRunning)

	code, r := l.send("web", ch, api.Send{Text: "@other do something else"})
	if code != 200 || r.Seq == 0 {
		t.Fatalf("send @other: %d %+v", code, r)
	}
	l.waitSaid("web", ch, "@other ", "ok: #", "do something else")
	var at *store.Injection
	for d := time.Now().Add(5 * time.Second); at == nil && time.Now().Before(d); time.Sleep(20 * time.Millisecond) {
		injs, err := l.s.st.Injections(worker, 10)
		if err != nil {
			t.Fatal(err)
		}
		for i, in := range injs {
			if in.Seq == r.Seq {
				at = &injs[i]
			}
		}
	}
	if at == nil {
		t.Fatalf("worker was not given what was said at work, seq %d", r.Seq)
	}
	if rec := at.Record; strings.Contains(rec, `"name":"members"`) || strings.Contains(rec, `"kind":"iridium"`) || !strings.Contains(rec, `\u003cat name=\"other\"/\u003e do something else`) {
		t.Errorf("given at work: %s", rec)
	}
	if calls, _ := l.s.st.OpenCalls(); slices.ContainsFunc(calls, func(c store.Call) bool { return c.Session == worker && c.Seq == r.Seq }) {
		t.Errorf("a call of worker's for a message calling another: %+v", calls)
	}
	oinjs, err := l.s.st.Injections(other, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(oinjs, func(in store.Injection) bool { return in.Seq == r.Seq }) {
		t.Errorf("other was not called: %+v", oinjs)
	}
}
