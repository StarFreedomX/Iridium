package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/procmon"
)

// All work over its memory: the process that has the most ends, what it is a child of goes on, as
// does the other agent.
func TestWorkMemoryWatched(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	d := &Detached{Dir: filepath.Join(t.TempDir(), "units"), Tree: procmon.Tree}
	if m := d.Machine(); m.Memory < 1<<30 || m.CPU != 0 {
		t.Fatalf("this machine: %+v", m)
	}
	if err := d.Limit(context.Background(), Limits{Memory: 250 << 20}); err != nil {
		t.Fatal(err)
	}
	ended := filepath.Join(t.TempDir(), "ended")
	for name, line := range map[string]string{
		"small": "sleep 60",
		"big":   `perl -e '$x = "x" x 400000000; sleep 60'; echo $? > ` + ended + `; sleep 60`,
	} {
		if err := d.Start(context.Background(), Unit{Name: name, Work: WorkAgent, Argv: []string{exe, "hold", "/bin/sh", "-c", line}, StopTimeout: time.Second}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Kill(context.Background(), name, "KILL", false) })
	}
	for range 150 {
		if _, err := os.Stat(ended); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if b, err := os.ReadFile(ended); err != nil || string(b) != "137\n" {
		t.Errorf("the large process: %q, %v", b, err)
	}
	for _, name := range []string{"small", "big"} {
		if st, err := d.State(context.Background(), name); err != nil || !st.Exists {
			t.Errorf("%s: %+v, %v", name, st, err)
		}
	}
}
