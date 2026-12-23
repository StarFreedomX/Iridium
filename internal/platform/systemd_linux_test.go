//go:build linux

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// Work goes in the slice, an agent's processes killed before a service's; the tunnel, and work
// of a launcher with no slice, runs as any unit does.
func TestStartArgs(t *testing.T) {
	s := Systemd{Slice: "iridium-work-x.slice"}
	args := func(s Systemd, w Work) string {
		return strings.Join(s.startArgs(Unit{Name: "u", Argv: []string{"/bin/true"}, Work: w}), " ")
	}
	for _, c := range []struct {
		got        string
		slice, oom string
	}{
		{args(s, WorkAgent), "--slice=iridium-work-x.slice", "OOMScoreAdjust=600"},
		{args(s, WorkService), "--slice=iridium-work-x.slice", "OOMScoreAdjust=400"},
	} {
		if !strings.Contains(c.got, c.slice) || !strings.Contains(c.got, c.oom) || !strings.HasSuffix(c.got, `-- /bin/true`) {
			t.Errorf("%s", c.got)
		}
	}
	for _, got := range []string{args(s, WorkNone), args(Systemd{}, WorkAgent)} {
		if strings.Contains(got, "slice") || strings.Contains(got, "OOMScoreAdjust") {
			t.Errorf("outside the slice: %s", got)
		}
	}
}

func TestLimitArgs(t *testing.T) {
	s := Systemd{Slice: "w.slice"}
	if got := s.limitArgs(Limits{Memory: 1 << 30, CPU: 14}); !slices.Contains(got, "MemoryMax=1073741824") || !slices.Contains(got, "CPUQuota=1400%") {
		t.Errorf("%q", got)
	}
	if got := s.limitArgs(Limits{}); !slices.Contains(got, "MemoryMax=infinity") || !slices.Contains(got, "CPUQuota=") {
		t.Errorf("no limit: %q", got)
	}
}

// With this machine's systemd: work that takes more than the slice may is killed in it, and a
// unit outside goes on.
func TestLimitHolds(t *testing.T) {
	if os.Getenv("XDG_RUNTIME_DIR") == "" || exec.Command("systemctl", "--user", "is-system-running").Run() != nil && exec.Command("systemctl", "--user", "show", "-p", "Version").Run() != nil {
		t.Skip("no systemd user manager")
	}
	id := fmt.Sprintf("iridium-test-limit-%d", time.Now().UnixNano())
	s := Systemd{Slice: id + ".slice"}
	if s.Machine().Memory == 0 {
		t.Skip("memory cannot be limited here")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	t.Cleanup(func() {
		_ = exec.Command("systemctl", "--user", "stop", id+"-out.service", id+".slice").Run()
		_ = exec.Command("systemctl", "--user", "revert", id+".slice").Run()
	})
	// Before anything runs in it: what starts later is held to it too.
	if err := s.Limit(ctx, Limits{Memory: 48 << 20, CPU: 1}); err != nil {
		t.Fatal(err)
	}
	// Where the machine has swap, a slice over its limit is swapped out first.
	if err := run(ctx, "systemctl", "--user", "set-property", "--runtime", s.Slice, "MemorySwapMax=0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctx, Unit{Name: id + "-out", Argv: []string{"/bin/sleep", "50"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctx, Unit{Name: id + "-in", Work: WorkAgent, Argv: []string{"/bin/sh", "-c", `x=$(head -c 200000000 /dev/zero | tr '\0' x); sleep 40`}}); err != nil {
		t.Fatal(err)
	}
	b, err := exec.Command("systemctl", "--user", "show", "--value", "-p", "ControlGroup", s.Slice).Output()
	if err != nil {
		t.Fatal(err)
	}
	events := "/sys/fs/cgroup" + strings.TrimSpace(string(b)) + "/memory.events"
	for {
		b, _ := os.ReadFile(events)
		if i := strings.Index(string(b), "oom_kill "); i >= 0 && !strings.HasPrefix(string(b)[i:], "oom_kill 0\n") {
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("nothing killed: %s %s", events, b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st, err := s.State(ctx, id+"-out"); err != nil || st.Active != "active" {
		t.Errorf("the unit outside: %+v, %v", st, err)
	}
}
