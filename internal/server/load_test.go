package server

import (
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/store/storetest"
)

// readsForLoadTest is code that asks the database, by a name the load log can say.
func readsForLoadTest(st *store.Store) { st.Kept("x") }

// With every connection taken, the load log names the code that waits for one.
func TestLoadNamesWaiters(t *testing.T) {
	t.Parallel()
	st := storetest.Open(t, filepath.Join(t.TempDir(), "iridium.db"))
	var wg sync.WaitGroup
	defer wg.Wait()
	free, held := make(chan struct{}), make(chan struct{})
	defer close(free)
	// Each asks again as long as the test goes on: SQLite gives up on a lock by itself.
	again := func(f func()) {
		wg.Go(func() {
			for {
				select {
				case <-free:
					return
				default:
					f()
				}
			}
		})
	}
	// One writes; the rest wait for it, each at a connection of its own, till none is left.
	wg.Go(func() { _ = st.Tx(func(*sql.Tx) error { close(held); <-free; return nil }) })
	<-held
	for range st.Conns().Max - 1 {
		again(func() { _ = st.Keep("a", "b") })
	}
	again(func() { readsForLoadTest(st) })
	const want = "store.(*Store).Kept < server.readsForLoadTest"
	who := map[string]int{}
	for until := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		clear(who)
		waiters(who)
		if got := topWaiters(who, 1000); strings.Contains(got, want) {
			return
		} else if time.Now().After(until) {
			t.Fatalf("waiting: %q, want %q", got, want)
		}
	}
}
