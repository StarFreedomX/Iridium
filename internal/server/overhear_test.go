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

// What is said while an agent works for a channel is put into its turn only if it would wake it
// (kumo, 2026-12-07: no overhearing; a running Nova took "@Nagi …" as hers): a message calling
// another, or calling no one where it wakes on @ alone, is not given then; it is given as unread,
// a file by its name alone, the next time it is called.
func TestChannelRunningHearsOnlyWhatWakesIt(t *testing.T) {
	t.Parallel()
	l := start(t)

	ch := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "hello"})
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

	// worker on a HOLD turn: it stays running till a message is put into its turn.
	if code, r := l.send("web", ch, api.Send{Text: "@worker HOLD"}); code != 200 || r.Seq == 0 {
		t.Fatalf("start worker: %d %+v", code, r)
	}
	waitSessionStatus(t, l, worker, api.StatusRunning)

	code, r := l.send("web", ch, api.Send{Text: "@other do something else\n[附件] `/tmp/secret/shot.png`"})
	if code != 200 || r.Seq == 0 {
		t.Fatalf("send @other: %d %+v", code, r)
	}
	l.waitSaid("web", ch, "@other ", "ok: #", "do something else")
	gave := func(seq int64) *store.Injection {
		injs, err := l.s.st.Injections(worker, 10)
		if err != nil {
			t.Fatal(err)
		}
		for i, in := range injs {
			if in.Seq == seq {
				return &injs[i]
			}
		}
		return nil
	}
	time.Sleep(300 * time.Millisecond)
	if in := gave(r.Seq); in != nil {
		t.Fatalf("worker was given a message calling another at work: %+v", in)
	}
	waitSessionStatus(t, l, worker, api.StatusRunning)

	// Called: into its turn, the message it did not get before among what it has not read.
	code, r2 := l.send("web", ch, api.Send{Text: "@worker go on"})
	if code != 200 || r2.Seq == 0 {
		t.Fatalf("call worker: %d %+v", code, r2)
	}
	var at *store.Injection
	for d := time.Now().Add(5 * time.Second); at == nil && time.Now().Before(d); time.Sleep(20 * time.Millisecond) {
		at = gave(r2.Seq)
	}
	if at == nil {
		t.Fatalf("worker was not given its call, seq %d", r2.Seq)
	}
	if rec := at.Record; !strings.Contains(rec, "do something else") || !strings.Contains(rec, "go on") || !strings.Contains(rec, "shot.png") || strings.Contains(rec, "/tmp/secret") {
		t.Errorf("given with its call: %s", rec)
	}
	oinjs, err := l.s.st.Injections(other, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(oinjs, func(in store.Injection) bool { return in.Seq == r.Seq }) {
		t.Errorf("other was not called: %+v", oinjs)
	}
}
