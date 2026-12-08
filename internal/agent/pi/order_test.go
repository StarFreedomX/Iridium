package pi

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
)

// The opening's events and the feed's come in the order they were queued, whichever goroutine
// queued them (as codex's: Hello and Started swapped on CI). A line fed while the opening delivers
// its Started waits behind it, not ahead; Hello comes after both.
func TestOpeningInOrder(t *testing.T) {
	var (
		mu   sync.Mutex
		got  []string
		once sync.Once
	)
	in, out := make(chan struct{}), make(chan struct{})
	var d *Driver
	d = New(Options{IDPrefix: "ir-test-", Logf: t.Logf, Emit: func(e agent.Event) {
		if _, ok := e.(agent.Started); ok {
			once.Do(func() {
				close(in)
				<-out
			})
		}
		mu.Lock()
		got = append(got, fmt.Sprintf("%T", e))
		mu.Unlock()
	}})
	d.spawned = true
	d.Attach(func(line []byte) error {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Errorf("the driver wrote %q", line)
			return nil
		}
		if data, ok := synthetic[m["type"].(string)]; ok {
			go d.Feed(fmt.Appendf(nil, `{"id":%q,"type":"response","command":%q,"success":true,"data":%s}`, m["id"], m["type"], data), false)
		}
		return nil
	}, 1)
	select {
	case <-in:
	case <-time.After(3 * time.Second):
		t.Fatal("no Started")
	}
	d.Feed([]byte(`{"type":"agent_start"}`), false) // queued: the opening delivers it
	close(out)
	want := []string{"agent.Started", "agent.TurnStart", "agent.StateChange", "agent.Hello"}
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		mu.Lock()
		g := slices.Clone(got)
		mu.Unlock()
		if len(g) >= len(want) {
			if !slices.Equal(g, want) {
				t.Errorf("delivered %v, want %v", g, want)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatalf("delivered %v, want %v", g, want)
		}
	}
}
