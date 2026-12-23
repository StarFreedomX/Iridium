package agent

import (
	"sync"
	"testing"
)

type seqEvent struct{ n int }

func (seqEvent) event() {}

// An event queued while another goroutine delivers is left to it, delivered after what it has.
func TestEmitterLeavesToDeliverer(t *testing.T) {
	var mu sync.Mutex
	var e Emitter
	var got []int
	in, out := make(chan struct{}), make(chan struct{})
	e.Init(&mu, "test", func(ev Event) {
		n := ev.(seqEvent).n
		if n == 1 {
			close(in)
			<-out
		}
		got = append(got, n)
	}, "", t.Logf)
	done := make(chan struct{})
	go func() {
		e.Emit(seqEvent{1})
		close(done)
	}()
	<-in
	e.Emit(seqEvent{2}) // returns at once: the first goroutine delivers it
	close(out)
	<-done
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Errorf("delivered %v", got)
	}
}
