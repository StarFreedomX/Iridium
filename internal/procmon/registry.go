// Package procmon samples registered process trees without starting helpers.
package procmon

import (
	"context"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"
)

type Kind string

const (
	KindInternal Kind = "internal"
	KindService  Kind = "service"
)

type TargetSpec struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Kind      Kind            `json:"kind"`
	RootPID   int             `json:"rootPid,omitempty"`
	PIDs      func() []int    `json:"-"`
	Cgroups   func() []string `json:"-"`
	ExtraMem  func() uint64   `json:"-"`
	SelfOnly  bool            `json:"-"`
	Unit      string          `json:"-"` // systemd unit without .service: where a PID runs in it, the target is the unit's cgroup
	State     string          `json:"state,omitempty"`
	AutoStart bool            `json:"autoStart,omitempty"`
	Restart   string          `json:"restart,omitempty"`
	Cron      string          `json:"cron,omitempty"`
}

// Sample uses Unix milliseconds and bytes per second. One saturated CPU is
// 100%. A target is its unit's cgroup where it has one, else its PIDs and all
// their descendants. Total counts shared PIDs once.
type Sample struct {
	At           int64   `json:"at"`
	CPUPercent   float64 `json:"cpuPercent"`
	MemBytes     uint64  `json:"memBytes"`
	ReadBPS      uint64  `json:"readBps"`
	WriteBPS     uint64  `json:"writeBps"`
	PhysReadBPS  uint64  `json:"physReadBps,omitempty"`
	PhysWriteBPS uint64  `json:"physWriteBps,omitempty"`
	Procs        int     `json:"procs"`
}

type TargetSnapshot struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      Kind     `json:"kind"`
	State     string   `json:"state"`
	AutoStart bool     `json:"autoStart,omitempty"`
	Restart   string   `json:"restart,omitempty"`
	Cron      string   `json:"cron,omitempty"`
	Latest    Sample   `json:"latest"`
	History   []Sample `json:"history"`
}

type Snapshot struct {
	At      int64            `json:"at"`
	Total   Sample           `json:"total"`
	Host    *Host            `json:"host,omitempty"`
	History []Sample         `json:"history"`
	Targets []TargetSnapshot `json:"targets"`
}

// Host is the whole machine's use, on the same scale as Sample: one saturated
// CPU is 100%, so CPUPercent reaches Cores*100.
type Host struct {
	CPUPercent float64 `json:"cpuPercent"`
	Cores      int     `json:"cores"`
	MemBytes   uint64  `json:"memBytes"`
	MemTotal   uint64  `json:"memTotal"`
}

// hostCounters are cumulative CPU times, in any one unit, over all CPUs.
type hostCounters struct {
	busy, all         uint64
	memUsed, memTotal uint64
}

func (now hostCounters) since(prev hostCounters) *Host {
	h := &Host{Cores: runtime.NumCPU(), MemBytes: now.memUsed, MemTotal: now.memTotal}
	if prev.all > 0 && now.all > prev.all && now.busy > prev.busy {
		h.CPUPercent = float64(now.busy-prev.busy) / float64(now.all-prev.all) * float64(h.Cores) * 100
	}
	return h
}

type Options struct {
	HistorySize                int
	FastInterval, SlowInterval time.Duration
}

type history struct {
	points []Sample
	next   int
}

func (h *history) push(s Sample, limit int) {
	if len(h.points) < limit {
		h.points = append(h.points, s)
		return
	}
	h.points[h.next] = s
	h.next = (h.next + 1) % limit
}

func (h history) copy() []Sample {
	out := make([]Sample, 0, len(h.points))
	out = append(out, h.points[h.next:]...)
	return append(out, h.points[:h.next]...)
}

type target struct {
	spec    TargetSpec
	history history
}

// Registry has one sampling goroutine. Neither native calls nor dynamic PID
// callbacks run under the lock used by Snapshot and SetTarget.
type Registry struct {
	opts                    Options
	mu                      sync.Mutex
	targets                 map[string]*target
	total                   history
	host                    *Host
	active, started, closed bool
	wake                    chan struct{}
	stop                    chan struct{}
	done                    chan struct{}
	// Owned by the sampling goroutine.
	prev        map[int]counters
	prevCgroups map[string]cgroupCounters
	prevIO      map[int]counters
	prevHost    hostCounters
	last        time.Time
	// Where /proc and the cgroup v2 tree are; tests point them at fixtures.
	procRoot, cgroupRoot string
}

func NewRegistry(opts Options) *Registry {
	if opts.HistorySize <= 0 {
		opts.HistorySize = 60
	}
	if opts.FastInterval <= 0 {
		opts.FastInterval = 2 * time.Second
	}
	if opts.SlowInterval <= 0 {
		opts.SlowInterval = 15 * time.Second
	}
	return &Registry{opts: opts, targets: make(map[string]*target), wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}), procRoot: "/proc", cgroupRoot: defaultCgroupRoot}
}

func (r *Registry) SetTarget(spec TargetSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if old := r.targets[spec.ID]; old != nil {
		old.spec = spec
		return
	}
	r.targets[spec.ID] = &target{spec: spec}
}

func (r *Registry) RemoveTarget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.targets, id)
}

func (r *Registry) SetActive(fast bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == fast {
		return
	}
	r.active = fast
	if r.started {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
}

func (r *Registry) interval() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active {
		return r.opts.FastInterval
	}
	return r.opts.SlowInterval
}

func (r *Registry) needsTree() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.targets {
		if !t.spec.SelfOnly && (t.spec.RootPID > 0 || t.spec.PIDs != nil) {
			return true
		}
	}
	return false
}

// Start is idempotent. A stopped registry cannot be restarted.
func (r *Registry) Start(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started || r.closed {
		return
	}
	r.started = true
	go func() {
		defer close(r.done)
		if ctx.Err() != nil {
			return
		}
		sample := func() {
			reader := processReader{wantTree: r.needsTree()}
			r.collect(time.Now(), reader.read)
			if now, ok := readHost(); ok {
				host := now.since(r.prevHost)
				r.prevHost = now
				r.mu.Lock()
				r.host = host
				r.mu.Unlock()
			}
		}
		sample()
		timer := time.NewTimer(r.interval())
		defer timer.Stop()
		drainReset := func(d time.Duration) {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(d)
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-r.stop:
				return
			case <-r.wake:
				if r.interval() == r.opts.FastInterval && time.Since(r.last) >= 500*time.Millisecond {
					sample()
				}
				drainReset(max(0, max(50*time.Millisecond, r.interval())-time.Since(r.last)))
				continue
			case <-timer.C:
				if ctx.Err() != nil {
					return
				}
				sample()
			}
			drainReset(r.interval())
		}
	}()
}

func (r *Registry) Close() {
	r.mu.Lock()
	if !r.closed {
		close(r.stop)
		r.closed = true
	}
	started := r.started
	r.mu.Unlock()
	if started {
		<-r.done
	}
}

func (r *Registry) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := Snapshot{Host: r.host, History: r.total.copy(), Targets: make([]TargetSnapshot, 0, len(r.targets))}
	if n := len(s.History); n > 0 {
		s.Total = s.History[n-1]
		s.At = s.Total.At
	}
	for _, id := range slices.Sorted(maps.Keys(r.targets)) {
		t := r.targets[id]
		spec := t.spec
		ts := TargetSnapshot{ID: id, Name: spec.Name, Kind: spec.Kind, State: spec.State, AutoStart: spec.AutoStart, Restart: spec.Restart, Cron: spec.Cron, History: t.history.copy()}
		if n := len(ts.History); n > 0 {
			ts.Latest = ts.History[n-1]
		}
		if ts.State == "" {
			ts.State = "stopped"
			if ts.Latest.Procs > 0 {
				ts.State = "running"
			}
		}
		s.Targets = append(s.Targets, ts)
	}
	return s
}

type counters struct {
	start, cpuNS, mem                uint64
	read, write, physRead, physWrite uint64
	hasIO                            bool
	children                         []int
}

func rate(now, prev uint64, seconds float64) uint64 {
	if now <= prev {
		return 0
	}
	return uint64(float64(now-prev) / seconds)
}

func (s *Sample) add(c counters, previous map[int]counters, pid int, seconds float64) {
	prev, ok := previous[pid]
	s.Procs++
	s.MemBytes += c.mem
	if seconds <= 0 || !ok || c.start != prev.start {
		return
	}
	if c.cpuNS > prev.cpuNS {
		s.CPUPercent += float64(c.cpuNS-prev.cpuNS) * 100 / (seconds * 1e9)
	}
	s.addIO(c, prev, seconds)
}

func (s *Sample) addIO(c, prev counters, seconds float64) {
	if seconds > 0 && c.hasIO && prev.hasIO {
		s.ReadBPS += rate(c.read, prev.read, seconds)
		s.WriteBPS += rate(c.write, prev.write, seconds)
		s.PhysReadBPS += rate(c.physRead, prev.physRead, seconds)
		s.PhysWriteBPS += rate(c.physWrite, prev.physWrite, seconds)
	}
}

func (r *Registry) collect(now time.Time, read func(int) (counters, bool)) {
	if !r.last.IsZero() && now.Sub(r.last) < 50*time.Millisecond {
		return
	}
	type targetJob struct {
		t    *target
		spec TargetSpec
	}
	r.mu.Lock()
	jobs := make(map[string]targetJob, len(r.targets))
	for id, t := range r.targets {
		jobs[id] = targetJob{t: t, spec: t.spec}
	}
	r.mu.Unlock()

	elapsed := 0.0
	if !r.last.IsZero() {
		elapsed = now.Sub(r.last).Seconds()
	}
	total := Sample{At: now.UnixMilli()}
	samples := make(map[string]Sample, len(jobs))
	current := make(map[int]counters)
	currentCgroups := make(map[string]cgroupCounters)
	currentIO := make(map[int]counters)
	for id, j := range jobs {
		spec := j.spec
		s := Sample{At: total.At}
		queue := []int{spec.RootPID}
		if spec.PIDs != nil {
			queue = append(queue, spec.PIDs()...)
		}
		if dir := unitCgroup(r.procRoot, r.cgroupRoot, spec.Unit, queue); dir != "" {
			if cg, ok := readCgroupDir(dir); ok && cg.mem > 0 {
				// A user manager is not delegated the io controller: IO is its processes'.
				cg.hasIO = false
				currentCgroups[dir] = cg
				total.addCgroup(cg, r.prevCgroups, dir, elapsed)
				s.addCgroup(cg, r.prevCgroups, dir, elapsed)
				for _, pid := range cg.pids {
					var c counters
					c.readIO(filepath.Join(r.procRoot, strconv.Itoa(pid)))
					currentIO[pid] = c
					total.addIO(c, r.prevIO[pid], elapsed)
					s.addIO(c, r.prevIO[pid], elapsed)
				}
				queue = nil
			}
		}
		seen := make(map[int]bool)
		for len(queue) > 0 {
			pid := queue[0]
			queue = queue[1:]
			if pid <= 0 || seen[pid] {
				continue
			}
			seen[pid] = true
			c, ok := current[pid]
			if !ok {
				c, ok = read(pid)
				if !ok {
					continue
				}
				current[pid] = c
				total.add(c, r.prev, pid, elapsed)
			}
			s.add(c, r.prev, pid, elapsed)
			if !spec.SelfOnly {
				queue = append(queue, c.children...)
			}
		}
		if spec.Cgroups != nil {
			seenCg := make(map[string]bool)
			for _, raw := range spec.Cgroups() {
				cgDir := ResolveCgroupTarget(raw)
				if cgDir == "" || seenCg[cgDir] {
					continue
				}
				seenCg[cgDir] = true
				cg, ok := currentCgroups[cgDir]
				if !ok {
					cg, ok = readCgroupDir(cgDir)
					if !ok {
						continue
					}
					currentCgroups[cgDir] = cg
					total.addCgroup(cg, r.prevCgroups, cgDir, elapsed)
				}
				s.addCgroup(cg, r.prevCgroups, cgDir, elapsed)
			}
		}
		if spec.ExtraMem != nil {
			s.MemBytes += spec.ExtraMem()
		}
		samples[id] = s
	}
	r.prev, r.prevCgroups, r.prevIO, r.last = current, currentCgroups, currentIO, now
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total.push(total, r.opts.HistorySize)
	for id, j := range jobs {
		if r.targets[id] == j.t {
			j.t.history.push(samples[id], r.opts.HistorySize)
		}
	}
}
