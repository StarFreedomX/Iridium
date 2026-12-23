//go:build linux || darwin

package platform

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// A supervisor of its own is this test binary run again.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "hold" {
		if code, ok := Supervise(os.Args[2:]); ok {
			os.Exit(code)
		}
		// The unit's own program: its words after "hold", as they are.
		_ = unix.Exec(os.Args[2], os.Args[2:], os.Environ())
		os.Exit(127)
	}
	os.Exit(m.Run())
}

func TestDetachedWork(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The memory each process is said to have, by its pid.
	mem := map[int]uint64{}
	d := &Detached{Dir: filepath.Join(t.TempDir(), "units"), Tree: func(roots []int) map[int]uint64 {
		out := map[int]uint64{}
		for _, p := range roots {
			out[p] = mem[p]
		}
		return out
	}}
	pid := map[string]int{}
	for name, w := range map[string]Work{"own": WorkNone, "agent": WorkAgent, "other": WorkAgent, "service": WorkService} {
		if err := d.Start(context.Background(), Unit{Name: name, Work: w, Argv: []string{exe, "hold", "/bin/sleep", "60"}, StopTimeout: time.Second}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Kill(context.Background(), name, "KILL", true) })
		st, err := d.State(context.Background(), name)
		if err != nil || !st.Exists {
			t.Fatalf("%s: %+v, %v", name, st, err)
		}
		pid[name] = st.MainPID
	}
	// Work's priority is lower, Iridium's own as it was.
	nice := func(name string) int {
		b, err := exec.Command("ps", "-o", "nice=", "-p", strconv.Itoa(pid[name])).Output()
		if err != nil {
			t.Fatal(err)
		}
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		return n
	}
	if own := nice("own"); own < workNice && nice("agent") != workNice || nice("service") != nice("agent") {
		t.Errorf("priorities: own %d, agent %d, service %d", own, nice("agent"), nice("service"))
	}

	mem[pid["own"]], mem[pid["agent"]], mem[pid["other"]], mem[pid["service"]] = 900, 100, 200, 500
	for _, c := range []struct {
		most int64
		over bool
	}{{0, false}, {800, false}, {799, true}} {
		d.most.Store(c.most)
		got, m, over := d.over()
		if over != c.over || over && (got != pid["other"] || m != [2]uint64{800, 200}) {
			t.Errorf("at most %d: %d (%v), over %v; the larger agent is %d", c.most, got, m, over, pid["other"])
		}
	}
}
