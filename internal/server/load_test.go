package server

import (
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/store/storetest"
)

// With every connection taken, the load log names the code that waits for one, and nothing else.
func TestLoadNamesWaiters(t *testing.T) {
	t.Parallel()
	st := storetest.Open(t, filepath.Join(t.TempDir(), "iridium.db"))
	s := &Server{st: st}
	var wg sync.WaitGroup
	defer wg.Wait()
	free, held := make(chan struct{}), make(chan struct{})
	defer close(free)
	// One writes; the rest wait for it, each at a connection of its own, till none is left.
	wg.Go(func() { _ = st.Tx(func(*sql.Tx) error { close(held); <-free; return nil }) })
	<-held
	for range st.Conns().Max - 1 {
		wg.Go(func() { _ = st.Keep("a", "b") })
	}
	for until := time.Now().Add(4 * time.Second); st.Conns().InUse < st.Conns().Max; time.Sleep(time.Millisecond) {
		if time.Now().After(until) {
			t.Fatalf("connections: %+v", st.Conns())
		}
	}
	wg.Go(func() { s.farOf("x") })
	const want = "store.(*Store).Kept < server.(*Server).farOf < server.TestLoadNamesWaiters"
	who := map[string]int{}
	for until := time.Now().Add(4 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		clear(who)
		waiters(who)
		if got := topWaiters(who, 1000); strings.Contains(got, "1 "+want) {
			return
		} else if time.Now().After(until) {
			t.Fatalf("waiting: %q, want %q", got, want)
		}
	}
}
