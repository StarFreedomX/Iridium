package sessions

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/kumoSleeping/iridium/internal/hub"
)

// A peer replaces its subscription whenever a session joins or leaves: the last one holds, a
// session it has already is not sent again, and what its agent was writing meanwhile comes whole.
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
		for range 3 {
			b.out <- Msg{Sub: &[]string{}}
		}
		b.out <- Msg{Sub: &[]string{"s1"}}
		synctest.Wait()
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
