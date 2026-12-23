package sessions

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"

	"github.com/kumoSleeping/iridium/internal/hub"
)

// A long-lived peer replaces its subscription whenever a session joins or leaves.
// Stopped senders must drain before the connection itself is closed.
func TestReplaceSubscriptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a, b := pipes()
		local := &fake{}
		h := hub.New()
		go Serve(ctx, a, local, NewFeed(local), h, peer{owns: map[string]bool{"s1": true, "s2": true}}, nodeA, t.Logf)
		<-b.in
		b.out <- Msg{Hello: &Hello{Node: nodeB, Wire: WireNow}}
		synctest.Wait()
		before := runtime.NumGoroutine()
		for range 8 {
			go func() {
				for range 64 {
					b.out <- Msg{Sub: &[]string{}}
				}
			}()
		}
		synctest.Wait()
		b.out <- Msg{Sub: &[]string{"s1"}}
		synctest.Wait()
		if n := runtime.NumGoroutine() - before; n > 8 {
			t.Errorf("after 512 replacements, %d additional goroutines", n)
		}
		if len(b.in) != 2 {
			t.Fatalf("latest subscription: got %d snapshots, want session and context", len(b.in))
		}
		<-b.in
		<-b.in
		// Keep the draft waiting to be batched and snapshot only the new session.
		h.Draft("s1", 1, 1, "hello")
		synctest.Wait()
		<-b.in
		h.Draft("s1", 1, 1, " world")
		h.Seal("s1", 1, 1)
		b.out <- Msg{Sub: &[]string{"s1", "s2"}}
		synctest.Wait()
		var text string
		var done bool
		var snapshots int
		for len(b.in) > 0 {
			m := <-b.in
			if m.Draft != nil && m.S == "s1" {
				text += m.Draft.Text
				done = m.Draft.Done
			} else if m.State != nil && m.S == "s2" {
				snapshots++
			} else {
				t.Fatalf("unexpected replay: %+v", m)
			}
		}
		if text != " world" || !done || snapshots != 2 {
			t.Fatalf("draft %q done=%v new snapshots=%d", text, done, snapshots)
		}
	})
}

func TestRemoteAbsentAcrossTTL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		attach := func(r *Remote) (*pipe, context.CancelFunc, chan struct{}) {
			a, b := pipes()
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); _ = r.Attach(ctx, b) }()
			a.out <- Msg{Hello: &Hello{Gives: []string{TakesIr}, Methods: []string{"State", "SendAs"}, Node: nodeA, Wire: WireNow}}
			<-a.in // sub
			<-a.in // hello
			return a, cancel, done
		}
		sendNotFound := func(r *Remote, a *pipe) {
			t.Helper()
			errCh := make(chan error, 1)
			go func() {
				_, _, err := r.SendAs(t.Context(), "s1", "", "hi", session.Call{}, false)
				errCh <- err
			}()
			call := <-a.in
			if call.M != "SendAs" {
				t.Fatalf("call.M = %q, want SendAs", call.M)
			}
			a.out <- Msg{ID: call.ID, E: &Err{Code: codeNotFound, Text: session.ErrNotFound.Error()}}
			if err := <-errCh; err == nil {
				t.Fatal("SendAs succeeded, want ErrNotFound")
			}
		}

		r := NewRemote("peer")
		var onStateCount int
		r.OnState = func(key string, _ json.RawMessage) {
			if key == "session:s1" {
				onStateCount++
			}
		}
		r.Follow([]string{"s1"})
		a, cancel, done := attach(r)
		defer func() {
			if cancel != nil {
				cancel()
				<-done
			}
		}()

		// 1. SendAs ErrNotFound marks s1 absent.
		sendNotFound(r, a)
		if !r.Absent("s1") {
			t.Fatal("expected Absent=true after SendAs ErrNotFound")
		}

		// 2. After TTL expires, repeated Absent calls stay true without blocking and send 1 background State.
		time.Sleep(stateTTL + time.Second)
		if !r.Absent("s1") || !r.Absent("s1") {
			t.Fatal("expected sticky Absent=true after TTL expiry")
		}
		synctest.Wait()
		if got := len(a.in); got != 1 {
			t.Fatalf("queued calls after two Absent checks = %d, want 1", got)
		}
		recheck1 := <-a.in
		if recheck1.M != "State" {
			t.Fatalf("recheck1.M = %q, want State", recheck1.M)
		}
		a.out <- Msg{ID: recheck1.ID, E: &Err{Code: codeNotFound, Text: session.ErrNotFound.Error()}}
		synctest.Wait()
		if !r.Absent("s1") {
			t.Fatal("expected Absent=true to stay after ErrNotFound recheck")
		}

		// 3. Next expired recheck sees s1 back, clears Absent, and calls OnState.
		time.Sleep(stateTTL + time.Second)
		if !r.Absent("s1") {
			t.Fatal("expected Absent=true before recovery recheck completes")
		}
		synctest.Wait()
		recheck2 := <-a.in
		if recheck2.M != "State" {
			t.Fatalf("recheck2.M = %q, want State", recheck2.M)
		}
		rawSt, _ := json.Marshal(api.SessionState{Session: api.Session{ID: "s1"}, AgentName: "Back"})
		a.out <- Msg{ID: recheck2.ID, R: []json.RawMessage{rawSt}}
		synctest.Wait()
		if r.Absent("s1") {
			t.Fatal("expected Absent=false after State recheck succeeded")
		}
		if onStateCount != 1 {
			t.Fatalf("OnState count = %d, want 1", onStateCount)
		}

		// 4. State push clears Absent.
		sendNotFound(r, a)
		if !r.Absent("s1") {
			t.Fatal("expected Absent=true before push")
		}
		ev, _ := json.Marshal(map[string]any{"key": "session:s1", "value": json.RawMessage(rawSt)})
		a.out <- Msg{S: "s1", State: ev}
		synctest.Wait()
		if r.Absent("s1") {
			t.Fatal("expected Absent=false after State push")
		}

		// 5. Reconnect clears Absent.
		sendNotFound(r, a)
		if !r.Absent("s1") {
			t.Fatal("expected Absent=true before reconnect")
		}
		oldCancel, oldDone := cancel, done
		a, cancel, done = attach(r)
		oldCancel()
		<-oldDone
		if r.Absent("s1") {
			t.Fatal("expected Absent=false after reconnect")
		}
	})
}
