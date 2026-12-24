//go:build !windows

package remote_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/machineid"
	"github.com/kumoSleeping/iridium/internal/remote"
	"github.com/kumoSleeping/iridium/internal/remote/executor"
	"github.com/kumoSleeping/iridium/internal/remote/wire"
)

// runAll reads run till its end: its stdout, its stderr, and its last event.
func runAll(t *testing.T, r *remote.Run) (string, string, remote.RunEvent) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out, errs strings.Builder
	var last remote.RunEvent
	for {
		ev, err := r.Next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				t.Fatal("the run did not end")
			}
			return out.String(), errs.String(), last
		}
		if ev.Err {
			errs.WriteString(ev.Data)
		} else {
			out.WriteString(ev.Data)
		}
		last = ev
	}
}

// waitData reads run till what it wrote has want.
func waitData(t *testing.T, r *remote.Run, want string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var got string
	for !strings.Contains(got, want) {
		ev, err := r.Next(ctx)
		if err != nil {
			t.Fatalf("no %q in %q: %v", want, got, err)
		}
		got += ev.Data
	}
}

// gone: process pid has ended (and been waited for).
func gone(pid int) bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

func pidIn(t *testing.T, file string) int {
	t.Helper()
	var pid int
	waitFor(t, "the pid", func() bool {
		b, _ := os.ReadFile(file)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		return pid > 0
	})
	return pid
}

// run (docs/exec.md "命令"): a command line at the machine, its output as it comes, its exit code;
// stopped, and ended with the connection.
func TestRun(t *testing.T) {
	t.Parallel()
	r := newRig(t, "go")
	ctx := context.Background()
	m := r.machine()
	if !m.Has(wire.CapRun) {
		t.Fatal("no run in the caps")
	}
	hi, _ := m.Hello()
	if !hi.ShellOn() || hi.Shell == nil {
		t.Errorf("the hello's shell: %+v", hi)
	}

	// Its output, stdout and stderr apart, and its code; in the folder asked, else its home.
	run, err := m.Run(ctx, "", "echo out; echo err >&2; printf 'é'; pwd; exit 3", r.state, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, errs, last := runAll(t, run)
	at, _ := filepath.EvalSymlinks(r.state) // as pwd says it
	if out != "out\né"+at+"\n" || errs != "err\n" || last.Exit == nil || last.Exit.Code == nil || *last.Exit.Code != 3 {
		t.Errorf("run: %q %q %+v", out, errs, last.Exit)
	}
	home, _ := os.UserHomeDir()
	run, _ = m.Run(ctx, "", "pwd", "", nil)
	if out, _, _ := runAll(t, run); out != home+"\n" {
		t.Errorf("in its home: %q", out)
	}
	// Not there: as a shell says.
	run, _ = m.Run(ctx, "", "no-such-program-here", "", nil)
	if _, errs, last := runAll(t, run); last.Exit == nil || last.Exit.Code == nil || *last.Exit.Code != 127 || errs == "" {
		t.Errorf("not there: %q %+v", errs, last.Exit)
	}
	// A folder that is not: it cannot start.
	run, _ = m.Run(ctx, "", "true", filepath.Join(r.state, "none"), nil)
	if _, _, last := runAll(t, run); last.Exit == nil || last.Exit.Error == "" || *last.Exit.Code != 127 {
		t.Errorf("no folder: %+v", last.Exit)
	}

	// Stopped: TERM.
	pidFile := filepath.Join(t.TempDir(), "pid")
	run, err = m.Run(ctx, "", "echo $$ > "+pidFile+"; echo started; exec sleep 30", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitData(t, run, "started")
	if err := run.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, last := runAll(t, run); last.Exit == nil || last.Exit.Signal == nil || *last.Exit.Signal != "TERM" {
		t.Errorf("stopped: %+v", last.Exit)
	}

	// The connection ends: the reader hears so, and the process there is ended.
	os.Remove(pidFile)
	run, err = m.Run(ctx, "", "echo $$ > "+pidFile+"; echo started; exec sleep 30", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitData(t, run, "started")
	pid := pidIn(t, pidFile)
	r.drop()
	if _, _, last := runAll(t, run); !last.Gone {
		t.Errorf("cut off: %+v", last)
	}
	waitFor(t, "the process ended", func() bool { return gone(pid) })
}

// An executor whose owner keeps command lines off runs none, by run or as a holder.
func TestRunShellOff(t *testing.T) {
	t.Parallel()
	self := machineid.Of("this computer")
	r := newRigWith(t, "go", nil, func(o *executor.Options) {
		o.Shell = false
		o.MachineID = self
	})
	m := r.machine()
	hi, ok := m.Hello()
	if !ok || hi.ShellOn() || hi.Shell == nil || hi.MachineID != self {
		t.Fatalf("the hello: %+v", hi)
	}
	if _, err := m.Run(context.Background(), "", "id", "", nil); !wire.IsCode(err, wire.CodeDenied) {
		t.Errorf("run with shell off: %v", err)
	}
}

// Found by its app's name now (SetNameOf), not the one it connected with; nothing for an ID only ever
// looked up.
func TestFindByName(t *testing.T) {
	t.Parallel()
	name := "mini"
	r := newRigWith(t, "go", func(h *remote.Hub) {
		h.SetNameOf(func(id string) string {
			if id == "m1" {
				return name
			}
			return ""
		})
	}, nil)
	if r.hub.Find("mini") == nil || r.hub.Find("MINI") == nil || r.hub.Find("m1") == nil {
		t.Error("not found by its name or ID")
	}
	if r.hub.Find("pc") != nil {
		t.Error("found by the name it connected with")
	}
	r.hub.Machine("nothing") // looked up, never connected, no app
	if r.hub.Find("nothing") != nil {
		t.Error("a machine of nothing found")
	}
	r.hub.Drop("nothing")
}
