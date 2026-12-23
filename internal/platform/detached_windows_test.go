package platform

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A supervisor of its own is this test binary run again; so is what a unit runs: threads that
// spin, or memory taken.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "hold" {
		if code, ok := Supervise(os.Args[2:]); ok {
			os.Exit(code)
		}
		n, _ := strconv.Atoi(os.Args[3])
		switch os.Args[2] {
		case "spin":
			time.Sleep(500 * time.Millisecond) // in its jobs by now
			runtime.GOMAXPROCS(n)
			for range n {
				go func() {
					for {
					}
				}()
			}
			select {}
		case "take":
			time.Sleep(500 * time.Millisecond)
			var kept [][]byte
			for range n {
				b := make([]byte, 16<<20)
				for i := 0; i < len(b); i += 4096 {
					b[i] = 1
				}
				kept = append(kept, b)
			}
			time.Sleep(time.Minute)
			runtime.KeepAlive(kept)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func (j *Job) cpuTime() int64 {
	var i struct {
		user, kernel, _, _ int64
		_, _, _, _         uint32
	}
	_ = windows.QueryInformationJobObject(j.h, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&i)), uint32(unsafe.Sizeof(i)), nil)
	return i.user + i.kernel
}

func startWork(t *testing.T, d *Detached, name, who string, argv ...string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Start(context.Background(), Unit{Name: name, Work: WorkAgent, For: who, Argv: append([]string{exe, "hold"}, argv...), StopTimeout: time.Second}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.Kill(context.Background(), name, "KILL", false)
		for range 50 {
			if st, _ := d.State(context.Background(), name); !st.Exists {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
}

// Two people have half of what all work may use each, one's half among their units.
func TestWorkSharesCPU(t *testing.T) {
	d := &Detached{Dir: filepath.Join(t.TempDir(), "units")}
	n := runtime.NumCPU()
	if err := d.Limit(context.Background(), Limits{CPU: max(n-1, 1)}); err != nil {
		t.Fatal(err)
	}
	units := []struct {
		name, who string
		threads   int
		want      float64
	}{{"t-share-a", "one", n, 0.25}, {"t-share-b", "one", 4 * n, 0.25}, {"t-share-c", "two", n, 0.5}}
	var jobs []*Job
	for _, u := range units {
		startWork(t, d, u.name, u.who, "spin", strconv.Itoa(u.threads))
		j, err := OpenJob(u.name)
		if err != nil {
			t.Fatal(err)
		}
		defer j.Close()
		jobs = append(jobs, j)
	}
	time.Sleep(time.Second)
	before, start := make([]int64, len(units)), time.Now()
	for i, j := range jobs {
		before[i] = j.cpuTime()
	}
	time.Sleep(4 * time.Second)
	took, all, got := time.Since(start).Seconds(), 0.0, make([]float64, len(units))
	for i, j := range jobs {
		got[i] = float64(j.cpuTime()-before[i]) / 1e7 / took
		all += got[i]
	}
	if most := float64(max(n-1, 1)); all > most*1.1 {
		t.Errorf("all of it used %.2f cores, more than %.0f", all, most)
	}
	for i, u := range units {
		if part := got[i] / all; part < u.want-0.1 || part > u.want+0.1 {
			t.Errorf("%s of %q with %d threads: %.2f of the CPU, want %.2f", u.name, u.who, u.threads, part, u.want)
		}
	}
}

// Memory out in the group: the process that wants more ends, the others go on.
func TestWorkMemory(t *testing.T) {
	d := &Detached{Dir: filepath.Join(t.TempDir(), "units")}
	if m := d.Machine(); m.Memory < 1<<30 || m.CPU < 1 {
		t.Fatalf("this machine: %+v", m)
	}
	if err := d.Limit(context.Background(), Limits{Memory: 500 << 20}); err != nil {
		t.Fatal(err)
	}
	startWork(t, d, "t-mem-small", "one", "take", "4")
	time.Sleep(1500 * time.Millisecond)
	startWork(t, d, "t-mem-big", "two", "take", "60")
	gone := false
	for range 100 {
		if st, err := d.State(context.Background(), "t-mem-big"); err == nil && !st.Exists {
			gone = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !gone {
		t.Error("the one that wants more than there is runs on")
	}
	if st, err := d.State(context.Background(), "t-mem-small"); err != nil || !st.Exists {
		t.Errorf("the other: %+v, %v", st, err)
	}
	if err := exec.Command("cmd", "/c", "exit 0").Run(); err != nil {
		t.Errorf("outside the group: %v", err)
	}
}
