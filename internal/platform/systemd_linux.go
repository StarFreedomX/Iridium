//go:build linux

package platform

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Systemd runs holders as transient user services (systemd-run --user), children of the user's
// systemd and not of the daemon. KillMode=mixed: a stop sends SIGTERM to the holder alone, which
// closes the agent's stdin, and SIGKILL to whatever is left once StopTimeout passes.
// OOMPolicy=continue: the kernel killing one process (say a test run by the agent) leaves the
// unit running. No memory limit of a unit's own (Rhodium §4.2: a hard one kills big sessions as
// they resume): all work shares one slice's (Limit).
type Systemd struct {
	// Slice is the slice work runs in (WorkSlice); "": work runs as any unit does, not limited.
	Slice string
}

// WorkSlice names the slice of the Iridium whose state directory is state: two Iridiums of one
// account (a test instance) have two.
func WorkSlice(state string) string {
	return "iridium-work-" + groupKey(filepath.Clean(state)) + ".slice"
}

// personSlice is the slice in s's of the work that is who's.
func (s Systemd) personSlice(who string) string {
	return strings.TrimSuffix(s.Slice, ".slice") + "-" + groupKey(who) + ".slice"
}

// oomScore is how much sooner than others the kernel's OOM killer takes a kind of work's
// processes, in thousandths of the memory there is. A user unit's own is 200.
var oomScore = map[Work]int{WorkAgent: 600, WorkService: 400}

func (s Systemd) Start(ctx context.Context, u Unit) error {
	return run(ctx, "systemd-run", s.startArgs(u)...)
}

func (s Systemd) startArgs(u Unit) []string {
	timeout := u.StopTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	args := []string{
		"--user", "--unit=" + u.Name, "--collect", "--quiet", "--service-type=exec",
		"-p", "KillMode=mixed", "-p", "OOMPolicy=continue",
		"-p", fmt.Sprintf("TimeoutStopSec=%dms", timeout.Milliseconds()),
	}
	if s.Slice != "" && u.Work != WorkNone {
		// A weight of its own, the default one: without it systemd does not share the CPU out by
		// unit, in this slice or those above, and who runs more threads has more.
		args = append(args, "--slice="+s.personSlice(u.For), "-p", "CPUWeight=100", "-p", fmt.Sprintf("OOMScoreAdjust=%d", oomScore[u.Work]))
	}
	if len(u.StopPost) > 0 {
		args = append(args, "-p", "ExecStopPost="+quote(u.StopPost))
	}
	return append(append(args, "--"), u.Argv...)
}

// Scope runs u by systemd-run --scope, which becomes u.Argv once the scope is there. A scope has
// no OOMScoreAdjust of its own: the shell that starts it sets it.
func (s Systemd) Scope(u Unit) []string {
	if s.Slice == "" || u.Work == WorkNone {
		return u.Argv
	}
	args := []string{
		"/bin/sh", "-c", fmt.Sprintf(`echo %d 2>/dev/null >/proc/self/oom_score_adj; exec "$@"`, oomScore[u.Work]), "sh",
		"systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit=" + u.Name,
		"--slice=" + s.personSlice(u.For), "-p", "CPUWeight=100",
	}
	return append(append(append(args, literalArgs(systemdVersion())...), "--"), u.Argv...)
}

// literalArgs has systemd-run --scope of version v leave the $ in a command line alone. From 258 on
// it expands them unless told not to; before 254 it neither does nor knows the option.
func literalArgs(v int) []string {
	if v < 254 {
		return nil
	}
	return []string{"--expand-environment=no"}
}

// systemdVersion is systemd-run's own ("systemd 257 (257.13-1)" is 257), 0 where it does not say.
var systemdVersion = sync.OnceValue(func() int {
	out, _ := exec.Command("systemd-run", "--version").Output()
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return 0
	}
	v, _ := strconv.Atoi(f[1])
	return v
})

// Limit sets the slice's MemoryMax and CPUQuota, till this account's systemd ends (--runtime).
func (s Systemd) Limit(ctx context.Context, l Limits) error {
	if s.Slice == "" {
		return nil
	}
	return run(ctx, "systemctl", s.limitArgs(l)...)
}

func (s Systemd) limitArgs(l Limits) []string {
	memory, cpu := "MemoryMax=infinity", "CPUQuota="
	if l.Memory > 0 {
		memory = fmt.Sprintf("MemoryMax=%d", l.Memory)
	}
	if l.CPU > 0 {
		cpu = fmt.Sprintf("CPUQuota=%d%%", l.CPU*100)
	}
	return []string{"--user", "set-property", "--runtime", s.Slice, memory, cpu}
}

// Machine: memory and CPU count where the machine's systemd hands their controller to this
// account's (cgroup v2; an older systemd hands memory alone).
func (s Systemd) Machine() Limits {
	var m Limits
	if s.Slice == "" {
		return m
	}
	uid := os.Getuid()
	b, err := os.ReadFile(fmt.Sprintf("/sys/fs/cgroup/user.slice/user-%d.slice/user@%d.service/cgroup.controllers", uid, uid))
	if err != nil {
		return m
	}
	has := strings.Fields(string(b))
	if slices.Contains(has, "memory") {
		m.Memory = totalMemory()
	}
	if slices.Contains(has, "cpu") {
		m.CPU = runtime.NumCPU()
	}
	return m
}

func (Systemd) Stop(ctx context.Context, name string) error {
	return run(ctx, "systemctl", "--user", "stop", "--no-block", name)
}

func (Systemd) Kill(ctx context.Context, name, sig string, main bool) error {
	whom := "all"
	if main {
		whom = "main"
	}
	return run(ctx, "systemctl", "--user", "kill", "--kill-whom="+whom, "--signal="+sig, name)
}

func (Systemd) State(ctx context.Context, name string) (State, error) {
	out, err := exec.CommandContext(ctx, "systemctl", "--user", "show", "--property=LoadState,ActiveState,MainPID", name).Output()
	if err != nil {
		return State{}, fmt.Errorf("systemctl show %s: %w", name, err)
	}
	var s State
	load := ""
	for line := range strings.Lines(string(out)) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch k {
		case "LoadState":
			load = v
		case "ActiveState":
			s.Active = v
		case "MainPID":
			s.MainPID, _ = strconv.Atoi(v)
		}
	}
	// A unit collected after it ended shows as not-found and inactive.
	s.Exists = load == "loaded" || (s.Active != "inactive" && s.Active != "")
	return s, nil
}

func (Systemd) List(ctx context.Context, prefix string) ([]string, error) {
	out, err := exec.CommandContext(ctx, "systemctl", "--user", "list-units", "--all", "--plain", "--no-legend", "--type=service", prefix+"*").Output()
	if err != nil {
		return nil, fmt.Errorf("systemctl list-units: %w", err)
	}
	var names []string
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) > 0 && strings.HasPrefix(f[0], prefix) {
			names = append(names, strings.TrimSuffix(f[0], ".service"))
		}
	}
	return names, nil
}

func run(ctx context.Context, name string, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// quote makes argv one systemd command line: each word double-quoted, \ and " escaped, and %
// doubled so that no specifier is expanded.
func quote(argv []string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		a = strings.ReplaceAll(a, `\`, `\\`)
		a = strings.ReplaceAll(a, `"`, `\"`)
		a = strings.ReplaceAll(a, "%", "%%")
		words[i] = `"` + a + `"`
	}
	return strings.Join(words, " ")
}

// Where: a systemd user unit, its output in the user's journal.
func (Systemd) Where(name string) string {
	return "systemd user unit " + name + " (journalctl --user -u " + name + ")"
}
