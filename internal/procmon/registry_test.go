package procmon

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOverlappingTreesAndPIDReuse(t *testing.T) {
	r := NewRegistry(Options{HistorySize: 2})
	r.SetTarget(TargetSpec{ID: "a", RootPID: 1})
	r.SetTarget(TargetSpec{ID: "b", PIDs: func() []int { return []int{2, 2} }})
	processes := map[int]counters{
		1: {start: 1, mem: 100, children: []int{2}},
		2: {start: 2, mem: 200, hasIO: true, read: 10},
	}
	read := func(pid int) (counters, bool) { c, ok := processes[pid]; return c, ok }
	now := time.Unix(100, 0)
	r.collect(now, read)
	processes[2] = counters{start: 2, mem: 250, cpuNS: 1e9, hasIO: true, read: 210}
	r.collect(now.Add(2*time.Second), read)
	s := r.Snapshot()
	if s.Total.Procs != 2 || s.Total.MemBytes != 350 || s.Total.CPUPercent != 50 || s.Total.ReadBPS != 100 || s.Targets[0].Latest != s.Total || s.Targets[1].Latest.Procs != 1 {
		t.Fatalf("overlapping roots: %+v", s)
	}
	processes[2] = counters{start: 3, mem: 300, cpuNS: 2e9, hasIO: true, read: 800}
	r.collect(now.Add(4*time.Second), read)
	next := r.Snapshot()
	if next.Total.CPUPercent != 0 || next.Total.ReadBPS != 0 || next.Total.MemBytes != 400 || len(next.History) != 2 || next.History[0] != s.Total || next.History[1] != next.Total || s.History[0].MemBytes != 300 {
		t.Fatalf("PID reuse or history rotation: %+v", next)
	}
}

func TestInFlightSetTargetAndSub50msDebounce(t *testing.T) {
	r := NewRegistry(Options{HistorySize: 4})
	r.SetTarget(TargetSpec{ID: "svc", Name: "v1", RootPID: 1})

	now := time.Unix(200, 0)
	r.collect(now, func(pid int) (counters, bool) {
		// Simulate concurrent Snapshot -> SyncSources -> SetTarget while collect is reading /proc.
		r.SetTarget(TargetSpec{ID: "svc", Name: "v2", RootPID: 1})
		return counters{start: 1, mem: 1024, cpuNS: 1e9, hasIO: true, read: 100}, true
	})

	snap := r.Snapshot()
	if len(snap.Targets) != 1 || snap.Targets[0].Name != "v2" || len(snap.Targets[0].History) != 1 || snap.Targets[0].Latest.MemBytes != 1024 {
		t.Fatalf("concurrent SetTarget dropped in-flight sample: %+v", snap)
	}

	// Second normal sample at +2s produces 50% CPU and 200 B/s read.
	r.collect(now.Add(2*time.Second), func(int) (counters, bool) {
		return counters{start: 1, mem: 2048, cpuNS: 2e9, hasIO: true, read: 500}, true
	})
	// Sub-50ms sample (+10ms) must be ignored completely instead of pushing a bogus 0% valley.
	r.collect(now.Add(2*time.Second+10*time.Millisecond), func(int) (counters, bool) {
		return counters{start: 1, mem: 9999, cpuNS: 2e9, hasIO: true, read: 500}, true
	})

	snap2 := r.Snapshot()
	if len(snap2.History) != 2 || snap2.Total.CPUPercent != 50 || snap2.Total.ReadBPS != 200 || snap2.Total.MemBytes != 2048 {
		t.Fatalf("sub-50ms collect polluted history: %+v", snap2)
	}
}

func TestCgroupV2AndExtraMem(t *testing.T) {
	root := t.TempDir()
	cid := "591b698b2879c8f1d1596c34a41af1f36e53ba2d99c63a72088630a2f2a694ef"
	cgDir := filepath.Join(root, "system.slice", "docker-"+cid+".scope")
	if err := os.MkdirAll(cgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeCg := func(mem, usec, rbytes, wbytes, pids string) {
		t.Helper()
		_ = os.WriteFile(filepath.Join(cgDir, "memory.current"), []byte(mem+"\n"), 0o600)
		_ = os.WriteFile(filepath.Join(cgDir, "cpu.stat"), []byte("usage_usec "+usec+"\nuser_usec 10\n"), 0o600)
		_ = os.WriteFile(filepath.Join(cgDir, "io.stat"), []byte("8:0 rbytes="+rbytes+" wbytes="+wbytes+" rios=1 wios=1\n"), 0o600)
		_ = os.WriteFile(filepath.Join(cgDir, "cgroup.procs"), []byte(pids), 0o600)
	}
	writeCg("104857600", "1000000", "1000", "2000", strings.Repeat("7\n", 24))

	resolved := ResolveContainerCgroup(root, cid[:12])
	if resolved != cgDir {
		t.Fatalf("ResolveContainerCgroup(%q) = %q, want %q", cid[:12], resolved, cgDir)
	}

	r := NewRegistry(Options{HistorySize: 4})
	r.SetTarget(TargetSpec{
		ID:      "codex-a",
		Kind:    KindService,
		RootPID: 10,
		Cgroups: func() []string { return []string{resolved} },
	})
	r.SetTarget(TargetSpec{
		ID:       "ir:icu",
		Kind:     KindInternal,
		ExtraMem: func() uint64 { return 8 << 20 },
	})

	read := func(pid int) (counters, bool) {
		if pid == 10 {
			return counters{start: 1, mem: 4 << 20}, true
		}
		return counters{}, false
	}
	now := time.Unix(300, 0)
	r.collect(now, read)

	writeCg("209715200", "2000000", "5000", "10000", strings.Repeat("7\n", 25))
	r.collect(now.Add(2*time.Second), read)

	snap := r.Snapshot()
	// codex-a: 4 MiB client PID + 200 MiB cgroup = 204 MiB, 1 + 25 = 26 procs, 1s CPU over 2s = 50%, 2000 R / 4000 W B/s.
	var svc, icu TargetSnapshot
	for _, ts := range snap.Targets {
		switch ts.ID {
		case "codex-a":
			svc = ts
		case "ir:icu":
			icu = ts
		}
	}
	wantSvcMem := uint64(4<<20 + 209715200)
	if svc.Latest.MemBytes != wantSvcMem || svc.Latest.Procs != 26 || svc.Latest.CPUPercent != 50 || svc.Latest.ReadBPS != 2000 || svc.Latest.WriteBPS != 4000 {
		t.Fatalf("unexpected cgroup service sample: %+v", svc.Latest)
	}
	// ExtraMem is attributed to ir:icu without double-counting into Total.
	if icu.Latest.MemBytes != 8<<20 {
		t.Fatalf("unexpected ExtraMem sample: %+v", icu.Latest)
	}
	if snap.Total.MemBytes != wantSvcMem || snap.Total.Procs != 26 {
		t.Fatalf("unexpected total with cgroup + ExtraMem: %+v", snap.Total)
	}
}

// A process that left the agent's tree, and one that lived only between two samples, are
// still the agent's: they ran in its unit.
func TestUnitCountsWhatLeftTheTree(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	unit := "cg/app.slice/iridium-test-a.service/"
	state := func(usec, rchar int) {
		write(unit+"cpu.stat", "usage_usec "+strconv.Itoa(usec)+"\n")
		write("proc/20/io", "rchar: "+strconv.Itoa(rchar)+"\nwchar: 0\n")
	}
	write("proc/10/cgroup", "0::/app.slice/iridium-test-a.service\n")
	write("proc/30/cgroup", "0::/app.slice/other.service\n")
	write(unit+"cgroup.procs", "10\n20\n")
	write(unit+"memory.current", "1000")
	write(unit+"memory.stat", "anon 600\ninactive_file 300\n")
	state(1_000_000, 100)

	r := NewRegistry(Options{})
	r.procRoot, r.cgroupRoot = filepath.Join(root, "proc"), filepath.Join(root, "cg")
	r.SetTarget(TargetSpec{ID: "a", Unit: "iridium-test-a", PIDs: func() []int { return []int{10} }})
	r.SetTarget(TargetSpec{ID: "b", Unit: "iridium-test-b", PIDs: func() []int { return []int{30} }})
	// b runs in no unit of its own: its tree, not the unit it happens to be in.
	read := func(pid int) (counters, bool) { return counters{start: 1, mem: 50}, pid == 30 }
	now := time.Unix(400, 0)
	r.collect(now, read)
	state(7_000_000, 500)
	r.collect(now.Add(2*time.Second), read)

	s := r.Snapshot()
	a, b := s.Targets[0].Latest, s.Targets[1].Latest
	if a.CPUPercent != 300 || a.MemBytes != 700 || a.Procs != 2 || a.ReadBPS != 200 {
		t.Fatalf("unit: %+v", a)
	}
	if b.MemBytes != 50 || b.Procs != 1 {
		t.Fatalf("tree: %+v", b)
	}
	if s.Total.CPUPercent != 300 || s.Total.MemBytes != 750 || s.Total.Procs != 3 || s.Total.ReadBPS != 200 {
		t.Fatalf("total: %+v", s.Total)
	}
}

// Read from the real system on each OS: a wrong struct layout shows here.
func TestReadHost(t *testing.T) {
	a, ok := readHost()
	if !ok || a.all == 0 || a.busy == 0 || a.busy > a.all || a.memTotal < 256<<20 || a.memUsed == 0 || a.memUsed > a.memTotal {
		t.Fatalf("host: %+v %v", a, ok)
	}
	h := hostCounters{busy: a.busy + 3, all: a.all + 4}.since(a)
	if want := float64(h.Cores) * 75; h.CPUPercent != want {
		t.Fatalf("cpu %v, want %v", h.CPUPercent, want)
	}
}
