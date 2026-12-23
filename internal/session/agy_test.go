package session

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/testagent"
	"github.com/kumoSleeping/iridium/internal/transcript"
)

// agy keeps no record Iridium can read: Iridium keeps it, from the driver, in the session's hold
// directory. A stop and a new message resume agy's session (no second one opened); a new daemon
// taken up writes nothing twice. Not in parallel: its daemon restart beside the others' turns
// made their timing flaky.
func TestAgyRecord(t *testing.T) {
	t.Run("echo", func(t *testing.T) { agyRecord(t) })
	// agy 1.5.10 says no prompt back: the record has it as it went out, after a restart too.
	t.Run("no echo", func(t *testing.T) {
		t.Setenv(testagent.AgyNoEcho, "1")
		agyRecord(t)
	})
}

func agyRecord(t *testing.T) {
	r := newRig(t, nil)
	id, err := r.m.Create(context.Background(), api.NewSession{Agent: api.AgentAgy, Cwd: r.cwd, Text: "hello"}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	s := r.waitState(id, "the reply", func(s *api.SessionState) bool {
		return s.Status == api.StatusIdle && s.Last != nil && s.Last.Text == "ok"
	})
	if !s.Live || s.Model != "fake-flash" || s.Mode != "auto" || s.Title != "hello" {
		t.Errorf("state: %+v", s)
	}
	b := r.messages(id)
	if len(b) != 2 || b[0].Kind != api.BlockKindUser || b[0].Text != "hello" || b[0].From != "网页" || b[1].Text != "ok" {
		t.Fatalf("blocks: %+v", b)
	}
	dir := filepath.Join(r.cfg.StatePath(), "hold", id)
	if _, err := os.Stat(filepath.Join(dir, transcript.OwnFile)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the usage row", func() bool { u, _ := r.store.UsageSince(0); return len(u) == 1 })

	if err := r.m.Stop(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the stop", func(s *api.SessionState) bool { return !s.Live })
	if _, err := r.m.Send(context.Background(), id, "two", "网页"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the second reply", func() bool { return len(r.messages(id)) >= 4 })
	in, _ := os.ReadFile(filepath.Join(dir, hold.FileInLog))
	if n := strings.Count(string(in), `"method":"session/new"`); n != 1 || !strings.Contains(string(in), `"method":"session/resume"`) {
		t.Errorf("session/new %d times; in.log %s", n, in)
	}
	if b := r.messages(id); len(b) != 4 {
		out, _ := os.ReadFile(filepath.Join(dir, hold.FileOutLog))
		rec, _ := os.ReadFile(filepath.Join(dir, transcript.OwnFile))
		t.Fatalf("blocks after resume: %+v\nin %s\nout %s\nrecord %s", b, in, out, rec)
	}

	r.again() // the daemon goes; the holder and agy stay
	r.waitState(id, "the session taken up", func(s *api.SessionState) bool { return s.Live && s.Model == "fake-flash" })
	if _, err := r.m.Send(context.Background(), id, "three", "网页"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the third reply", func() bool { return len(r.messages(id)) >= 6 })
	r.usageOf(3) // its turn over: nothing more is written
	if b := r.messages(id); len(b) != 6 || b[4].Text != "three" {
		t.Errorf("blocks after the restart: %+v", b)
	}
}

// Live 2026-12-23: the daemon was updated in the second agy was started; agy's answer to session/new
// came to no one, and every message after failed with "agy: no session open". A process taken up
// before its session opened is started again, in the model, level and mode asked.
func TestAgyTakenUpOpening(t *testing.T) {
	t.Setenv(testagent.AgySlowOpen, "1m") // not open however late the daemon goes
	r := newRig(t, nil)
	id, err := r.m.Create(context.Background(), api.NewSession{Agent: api.AgentAgy, Cwd: r.cwd, Mode: "default"}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(r.cfg.StatePath(), "hold", id)
	asked := func() int {
		in, _ := os.ReadFile(filepath.Join(dir, hold.FileInLog))
		return strings.Count(string(in), `"method":"session/new"`)
	}
	waitFor(t, "session/new asked", func() bool { return asked() == 1 })
	t.Setenv(testagent.AgySlowOpen, "")
	r.again()
	if _, err := r.m.Send(context.Background(), id, "hello", "网页"); err != nil {
		t.Fatal(err)
	}
	s := r.waitState(id, "the reply", func(s *api.SessionState) bool {
		return s.Status == api.StatusIdle && s.Last != nil && s.Last.Text == "ok"
	})
	if s.Mode != "default" || asked() != 2 {
		t.Errorf("mode %q, session/new %d times", s.Mode, asked())
	}
	// Opened: the next daemon takes the same process up, and leaves it be.
	r.again()
	if _, err := r.m.Send(context.Background(), id, "two", "网页"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the second reply", func() bool { return len(r.messages(id)) >= 4 })
	if s, _ := r.m.State(id); s.Proc != 2 {
		t.Errorf("process %d after the second restart, want 2", s.Proc)
	}
}

// Live 2026-11-26: a message sent while agy writes a code block has the running prompt answered
// at once, the block still being written. The record keeps the message whole (not cut inside a
// word and its fence) and has the new one after it, where the model's next step begins; the
// user's block is told recorded (NoticeUserRecorded) only then, so a channel splits there.
func TestAgyJoinedMidMessage(t *testing.T) {
	t.Setenv(testagent.AgyNoEcho, "1")
	r := newRig(t, nil)
	var mu sync.Mutex
	var notes []Notice
	r.m.Watch(func(n Notice) {
		mu.Lock()
		notes = append(notes, n)
		mu.Unlock()
	})
	id, err := r.m.Create(context.Background(), api.NewSession{Agent: api.AgentAgy, Cwd: r.cwd, Text: testagent.AgySteer + " write it"}, "网页")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the block's start", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return slices.ContainsFunc(notes, func(n Notice) bool { return n.Kind == NoticeWriting })
	})
	if _, _, err := r.m.SendWith(context.Background(), id, "@Neon also check", "网页", true); err != nil {
		t.Fatal(err)
	}
	r.waitState(id, "the reply", func(s *api.SessionState) bool {
		return s.Status == api.StatusIdle && s.Last != nil && s.Last.Text == "ok"
	})
	var got []string
	for _, b := range r.messages(id) {
		if b.Kind == api.BlockKindUser || b.Kind == api.BlockKindAssistant {
			got = append(got, string(b.Kind)+":"+b.Text)
		}
	}
	want := []string{"user:" + testagent.AgySteer + " write it", "assistant:Here:\n```go\nfunc main() {}\n```", "user:@Neon also check", "assistant:ok"}
	if !slices.Equal(got, want) {
		t.Fatalf("blocks %q, want %q", got, want)
	}
	mu.Lock()
	defer mu.Unlock()
	var seq []string
	for _, n := range notes {
		if n.Session == id && (n.Kind == NoticeUserRecorded || n.Kind == NoticeMessage) {
			seq = append(seq, string(n.Kind)+":"+n.Text)
		}
	}
	// The second user block is told recorded after the whole message, never between its halves.
	if len(seq) < 3 || seq[len(seq)-3] != string(NoticeMessage)+":Here:\n```go\nfunc main() {}\n```" || !strings.HasPrefix(seq[len(seq)-2], string(NoticeUserRecorded)+":") {
		t.Fatalf("notices %q", seq)
	}
}

// What Iridium itself puts into a running turn (SendIfRunning: tool images, notes) is not told as a
// user's message (NoticeUserRecorded), so the channel's live work carrier is not split into a new
// message on every screenshot. What a person says next is, whether Iridium keeps the record (agy)
// or reads the agent's own (Claude).
func TestSendIfRunningSuppressesUserRecorded(t *testing.T) {
	hint := assemble.Of(assemble.IridiumPart(assemble.Iridium{Events: []string{"auto-denied hint"}}))
	begin := func(t *testing.T, agent api.Agent, text string) (r *rig, before *api.SessionState, recorded func() []string) {
		r = newRig(t, nil)
		var mu sync.Mutex
		var told []string
		r.m.Watch(func(n Notice) {
			if n.Kind == NoticeUserRecorded {
				mu.Lock()
				defer mu.Unlock()
				told = append(told, n.Text)
			}
		})
		id, err := r.m.Create(context.Background(), api.NewSession{Agent: agent, Cwd: r.cwd, Text: text}, "网页")
		if err != nil {
			t.Fatal(err)
		}
		// Its turn runs, and its message is in the record.
		before = r.waitState(id, "the turn", func(s *api.SessionState) bool { return s.Status == api.StatusRunning && s.Last != nil })
		if ok, err := r.m.SendIfRunning(context.Background(), id, "", hint); err != nil || !ok {
			t.Fatalf("SendIfRunning = (%v, %v), want (true, nil)", ok, err)
		}
		return r, before, func() []string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(told)
		}
	}

	t.Run("agy", func(t *testing.T) {
		t.Setenv(testagent.AgyNoEcho, "1")
		r, before, recorded := begin(t, api.AgentAgy, testagent.AgySteer+" write it")
		id := before.ID
		r.waitState(id, "the hint answered", func(s *api.SessionState) bool {
			return s.Status == api.StatusIdle && s.Last != nil && s.Last.Text == "ok"
		})
		next, err := r.m.Send(context.Background(), id, "real follow-up", "网页")
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the next message told", func() bool { return slices.Contains(recorded(), next) })
		if got := recorded(); len(got) != 2 {
			t.Fatalf("told as a user's: %q, want the first message and %s", got, next)
		}
	})

	t.Run("claude", func(t *testing.T) {
		r, before, recorded := begin(t, api.AgentClaude, filepath.Join(t.TempDir(), "never")+" UNTIL")
		id := before.ID
		r.waitState(id, "the hint in the record", func(s *api.SessionState) bool { return s.End > before.End })
		next, _, err := r.m.SendWith(context.Background(), id, "real follow-up", "网页", true)
		if err != nil {
			t.Fatal(err)
		}
		r.waitState(id, "the next message in the record", func(s *api.SessionState) bool { return said(s, "real follow-up") })
		if got := recorded(); !slices.Equal(got, []string{next}) {
			t.Fatalf("told as a user's: %q, want only %s", got, next)
		}
	})
}
