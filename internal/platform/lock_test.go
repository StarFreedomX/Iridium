package platform

import (
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// A lock let go is free at once, also as children start: each has a copy of the file till its exec.
func TestUnlockAsChildrenStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	var children sync.WaitGroup
	stop := make(chan struct{})
	for range 4 {
		children.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					exec.Command("true").Run()
				}
			}
		})
	}
	defer children.Wait()
	defer close(stop)
	for i := range 1000 {
		unlock, err := TryLock(path)
		if err != nil {
			t.Fatalf("lock %d: %v", i, err)
		}
		unlock()
	}
}
