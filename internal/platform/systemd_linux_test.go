//go:build linux

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Work goes in the slice, an agent's processes killed before a service's; the tunnel, and work
// of a launcher with no slice, runs as any unit does.
func TestStartArgs(t *testing.T) {
	s := Systemd{Slice: "iridium-work-x.slice"}
	args := func(s Systemd, w Work) string {
		return strings.Join(s.startArgs(Unit{Name: "u", Argv: []string{"/bin/true"}, Work: w, For: "kumo"}), " ")
	}
	for _, c := range []struct {
		got        string
		slice, oom string
	}{
		{args(s, WorkAgent), "--slice=iridium-work-x-" + groupKey("kumo") + ".slice", "OOMScoreAdjust=600"},
		{args(s, WorkService), "--slice=iridium-work-x-" + groupKey("kumo") + ".slice", "OOMScoreAdjust=400"},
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
	if err := s.Start(ctx, Unit{Name: id + "-out", Argv: []string{"/bin/sleep", "90"}}); err != nil {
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

func TestLiteralArgs(t *testing.T) {
	for v, want := range map[int]int{0: 0, 252: 0, 253: 0, 254: 1, 257: 1, 259: 1} {
		if got := literalArgs(v); len(got) != want {
			t.Errorf("systemd %d: %q", v, got)
		}
	}
}

// With this machine's systemd: what Scope runs is the process it was started as, in the slice, and
// has its environment and its end.
func TestScope(t *testing.T) {
	if os.Getenv("XDG_RUNTIME_DIR") == "" || exec.Command("systemctl", "--user", "show", "-p", "Version").Run() != nil {
		t.Skip("no systemd user manager")
	}
	id := fmt.Sprintf("iridium-test-scope-%d", time.Now().UnixNano())
	s := Systemd{Slice: id + ".slice"}
	argv := s.Scope(Unit{Name: id, Work: WorkAgent, For: "kumo", Argv: []string{"/bin/sh", "-c", `echo "$$ ${MARK} $(tail -1 /proc/self/cgroup) $(cat /proc/self/oom_score_adj)"; exit 7`}})
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "MARK=here")
	out, err := cmd.Output()
	t.Cleanup(func() { _ = exec.Command("systemctl", "--user", "stop", id+".slice").Run() })
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit %d, %v: %s", code, err, out)
	}
	f := strings.Fields(string(out))
	if len(f) != 4 || f[0] != strconv.Itoa(cmd.ProcessState.Pid()) || f[1] != "here" || !strings.HasSuffix(f[2], "/"+s.personSlice("kumo")+"/"+id+".scope") || f[3] != "600" {
		t.Errorf("%q", out)
	}
}

// With this machine's systemd: of two people the CPU is shared out in halves, whatever each runs,
// and a person's half among their units. All on one CPU, so that it does not suffice.
func TestSharesCPU(t *testing.T) {
	if os.Getenv("XDG_RUNTIME_DIR") == "" || exec.Command("systemctl", "--user", "show", "-p", "Version").Run() != nil {
		t.Skip("no systemd user manager")
	}
	id := fmt.Sprintf("iridium-test-share-%d", time.Now().UnixNano())
	s := Systemd{Slice: id + ".slice"}
	if s.Machine().CPU == 0 {
		t.Skip("the CPU cannot be shared out here")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	units := []struct {
		name, who string
		procs     int
		want      float64
	}{{"-a", "one", 1, 0.25}, {"-b", "one", 4, 0.25}, {"-c", "two", 1, 0.5}}
	t.Cleanup(func() {
		args := []string{"--user", "stop"}
		for _, u := range units {
			args = append(args, id+u.name+".service")
		}
		_ = exec.Command("systemctl", append(args, id+".slice")...).Run()
	})
	for _, u := range units {
		loop := fmt.Sprintf(`for i in $(seq %d); do (while :; do :; done) & done; wait`, u.procs)
		if err := s.Start(ctx, Unit{Name: id + u.name, Work: WorkAgent, For: u.who, Argv: []string{"/usr/bin/taskset", "-c", "0", "/bin/sh", "-c", loop}}); err != nil {
			t.Fatal(err)
		}
	}
	used := func() (out []float64) {
		for _, u := range units {
			b, err := exec.Command("systemctl", "--user", "show", "--value", "-p", "CPUUsageNSec", id+u.name+".service").Output()
			if err != nil {
				t.Fatal(err)
			}
			n, _ := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
			out = append(out, n)
		}
		return out
	}
	// Over three seconds of that CPU's time, however long it takes to get them here.
	before, all, got := used(), 0.0, []float64(nil)
	for all < 3e9 {
		if ctx.Err() != nil {
			t.Fatalf("they used %.1f s of the CPU in all", all/1e9)
		}
		time.Sleep(200 * time.Millisecond)
		all, got = 0, used()
		for i := range got {
			got[i] -= before[i]
			all += got[i]
		}
	}
	for i, u := range units {
		if part := got[i] / all; part < u.want-0.1 || part > u.want+0.1 {
			t.Errorf("%s of %q with %d processes: %.2f of the CPU, want %.2f", u.name, u.who, u.procs, part, u.want)
		}
	}
}
