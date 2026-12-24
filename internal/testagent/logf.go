package testagent

import (
	"sync"
	"testing"
)

// Logf logs to t till it has ended: an agent's driver still opening its session as its manager
// closes goes on by itself, and a log of it then would panic.
func Logf(t testing.TB) func(format string, a ...any) {
	var mu sync.Mutex
	over := false
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		over = true
	})
	return func(format string, a ...any) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if !over {
			t.Logf(format, a...)
		}
	}
}
