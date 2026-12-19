// Package prochost manages standalone long-running processes on top of
// platform.Launcher and hold, and aggregates live process-tree telemetry via
// procmon for both managed services and externally supervised units (agents,
// tunnels). It has no dependency on channels, sessions, or archiving.
package prochost

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/procmon"
)

// DefaultUnitPrefix names units managed by prochost; tests override it with iridium-test-.
const DefaultUnitPrefix = "iridium-proc-"

const (
	metaFile       = "meta.json"
	maxLogBytes    = 64 << 10
	defaultTail    = 200
	defaultPoll    = 2 * time.Second
	stableRunAfter = 30 * time.Second
	maxBackoff     = 30 * time.Second
)

var (
	ErrNotFound = errors.New("prochost: process not found")
	ErrBadSpec  = errors.New("prochost: invalid spec")
	ErrReadOnly = errors.New("prochost: external process cannot be modified here")
)

var validID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// Kind distinguishes managed services from externally supervised units.
type Kind string

const (
	KindService Kind = "service"
	KindAgent   Kind = "agent"
	KindTunnel  Kind = "tunnel"
)

// RestartPolicy controls automatic restart of a managed service when it exits.
type RestartPolicy string

const (
	RestartNo        RestartPolicy = "no"
	RestartOnFailure RestartPolicy = "on-failure"
	RestartAlways    RestartPolicy = "always"
)

func normalizeRestart(p RestartPolicy) (RestartPolicy, error) {
	switch p {
	case "", RestartNo:
		return RestartNo, nil
	case RestartOnFailure:
		return RestartOnFailure, nil
	case RestartAlways:
		return RestartAlways, nil
	default:
		return "", fmt.Errorf("%w: unsupported restart policy %q (want no, on-failure, or always)", ErrBadSpec, p)
	}
}

// Options configures a Manager.
type Options struct {
	Dir        string            // state directory holding per-service subdirs (required)
	Launcher   platform.Launcher // unit launcher (required to run services)
	Exe        string            // binary implementing `hold`; "" uses os.Executable()
	UnitPrefix string            // "" uses DefaultUnitPrefix
	BaseEnv    func() []string   // base environment for started services; nil uses os.Environ
	Logf       func(string, ...any)
	Poll       time.Duration // restart monitor cadence; 0 uses defaultPoll
	Procmon    procmon.Options
}

// ServiceSpec defines or replaces a managed service.
type ServiceSpec struct {
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name"`
	Argv    []string          `json:"argv"`
	Cwd     string            `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Restart RestartPolicy     `json:"restart,omitempty"`
	Port    int               `json:"port,omitempty"`
	Start   *bool             `json:"start,omitempty"`
}

// ServicePatch updates mutable fields of an existing managed service.
type ServicePatch struct {
	Name    *string           `json:"name,omitempty"`
	Argv    *[]string         `json:"argv,omitempty"`
	Cwd     *string           `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Restart *RestartPolicy    `json:"restart,omitempty"`
	Port    *int              `json:"port,omitempty"`
}

// External describes a process supervised outside prochost (such as an agent
// session or cloudflared tunnel) registered for unified listing and telemetry.
type External struct {
	ID        string
	Name      string
	Kind      Kind
	Unit      string
	Dir       string
	Session   string
	Agent     string
	PIDs      func() []int
	StateFn   func() string
	StartedAt int64
}

// Entry is the unified view of a managed or registered process.
type Entry struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Kind      Kind             `json:"kind"`
	State     string           `json:"state"`
	Unit      string           `json:"unit,omitempty"`
	Dir       string           `json:"dir,omitempty"`
	Argv      []string         `json:"argv,omitempty"`
	Cwd       string           `json:"cwd,omitempty"`
	Restart   RestartPolicy    `json:"restart,omitempty"`
	Port      int              `json:"port,omitempty"`
	PID       int              `json:"pid,omitempty"`
	ExitCode  *int             `json:"exitCode,omitempty"`
	Signal    string           `json:"signal,omitempty"`
	StartedAt int64            `json:"startedAt,omitempty"`
	UpdatedAt int64            `json:"updatedAt,omitempty"`
	Session   string           `json:"session,omitempty"`
	Agent     string           `json:"agent,omitempty"`
	Latest    procmon.Sample   `json:"latest"`
	History   []procmon.Sample `json:"history,omitempty"`
}

// Snapshot aggregates process-tree totals and all entries.
type Snapshot struct {
	At      int64            `json:"at"`
	Total   procmon.Sample   `json:"total"`
	History []procmon.Sample `json:"history,omitempty"`
	Procs   []Entry          `json:"procs"`
}

type serviceMeta struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Argv        []string          `json:"argv"`
	Cwd         string            `json:"cwd,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Restart     RestartPolicy     `json:"restart"`
	Port        int               `json:"port,omitempty"`
	WantRunning bool              `json:"wantRunning"`
	CreatedAt   int64             `json:"createdAt"`
	UpdatedAt   int64             `json:"updatedAt"`
	StartedAt   int64             `json:"startedAt,omitempty"`
}

type serviceState struct {
	meta        serviceMeta
	dir         string
	unit        string
	state       string // "running", "starting", "stopped", "failed"
	exitCode    *int
	signal      string
	fails       int
	nextRestart time.Time
	opMu        sync.Mutex // serializes start/stop/restart for this service
}

// Manager supervises registered services and exposes unified procmon telemetry.
type Manager struct {
	o   Options
	exe string
	reg *procmon.Registry

	mu        sync.Mutex
	services  map[string]*serviceState
	externals map[string]External

	activeMu    sync.Mutex
	activeTimer *time.Timer

	stopOnce sync.Once
	stopCh   chan struct{}
	doneCh   chan struct{}
	started  bool
}

// New constructs a Manager and loads any persisted services from o.Dir.
func New(o Options) (*Manager, error) {
	if o.Dir == "" {
		return nil, fmt.Errorf("%w: dir is required", ErrBadSpec)
	}
	if o.UnitPrefix == "" {
		o.UnitPrefix = DefaultUnitPrefix
	}
	if o.Poll <= 0 {
		o.Poll = defaultPoll
	}
	exe := o.Exe
	if exe == "" {
		p, err := os.Executable()
		if err == nil {
			if real, rerr := filepath.EvalSymlinks(p); rerr == nil {
				p = real
			}
			exe = p
		}
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{
		o:         o,
		exe:       exe,
		reg:       procmon.NewRegistry(o.Procmon),
		services:  make(map[string]*serviceState),
		externals: make(map[string]External),
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	if err := m.loadPersisted(); err != nil {
		return nil, err
	}
	return m, nil
}

// Start begins procmon sampling and the service monitor loop.
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.mu.Unlock()

	m.reconcileAll(ctx)
	m.reg.Start(ctx)
	go func() {
		defer close(m.doneCh)
		t := time.NewTicker(m.o.Poll)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-m.stopCh:
				return
			case <-t.C:
				m.reconcileAll(ctx)
			}
		}
	}()
}

// Close stops sampling and monitoring without terminating detached managed services.
func (m *Manager) Close() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	m.activeMu.Lock()
	if m.activeTimer != nil {
		m.activeTimer.Stop()
		m.activeTimer = nil
	}
	m.activeMu.Unlock()
	m.reg.Close()
	m.mu.Lock()
	started := m.started
	m.mu.Unlock()
	if started {
		<-m.doneCh
	}
}

// TouchActive switches procmon sampling to fast cadence for d, then returns to slow cadence.
func (m *Manager) TouchActive(d time.Duration) {
	if d <= 0 {
		d = 10 * time.Second
	}
	m.reg.SetActive(true)
	m.activeMu.Lock()
	defer m.activeMu.Unlock()
	if m.activeTimer != nil {
		m.activeTimer.Stop()
	}
	m.activeTimer = time.AfterFunc(d, func() {
		m.reg.SetActive(false)
	})
}

// RegisterExternal adds or updates an externally supervised process (agent, tunnel).
func (m *Manager) RegisterExternal(ext External) {
	if ext.ID == "" {
		return
	}
	m.mu.Lock()
	m.externals[ext.ID] = ext
	m.mu.Unlock()

	kind := procmon.KindInternal
	if ext.Kind == KindService {
		kind = procmon.KindService
	}
	m.reg.SetTarget(procmon.TargetSpec{
		ID:   ext.ID,
		Name: cmp.Or(ext.Name, ext.ID),
		Kind: kind,
		PIDs: ext.PIDs,
	})
}

// UnregisterExternal removes an externally supervised process from the registry.
func (m *Manager) UnregisterExternal(id string) {
	if id == "" {
		return
	}
	m.mu.Lock()
	delete(m.externals, id)
	m.mu.Unlock()
	m.reg.RemoveTarget(id)
}

// UpsertService creates or replaces a managed service and optionally starts it.
func (m *Manager) UpsertService(ctx context.Context, spec ServiceSpec) (Entry, error) {
	if m.o.Launcher == nil {
		return Entry{}, fmt.Errorf("%w: launcher unavailable", ErrBadSpec)
	}
	id := strings.TrimSpace(spec.ID)
	if id == "" {
		id = newServiceID()
	}
	if !validID.MatchString(id) || strings.HasPrefix(id, "agent:") || id == "tunnel" {
		return Entry{}, fmt.Errorf("%w: invalid id %q", ErrBadSpec, id)
	}
	if len(spec.Argv) == 0 || strings.TrimSpace(spec.Argv[0]) == "" {
		return Entry{}, fmt.Errorf("%w: argv is required", ErrBadSpec)
	}
	restart, err := normalizeRestart(spec.Restart)
	if err != nil {
		return Entry{}, err
	}
	if spec.Port < 0 || spec.Port > 65535 {
		return Entry{}, fmt.Errorf("%w: invalid port %d", ErrBadSpec, spec.Port)
	}
	cwd := strings.TrimSpace(spec.Cwd)
	if cwd != "" {
		st, err := os.Stat(cwd)
		if err != nil || !st.IsDir() {
			return Entry{}, fmt.Errorf("%w: cwd %q is not a directory", ErrBadSpec, cwd)
		}
	}
	name := strings.TrimSpace(spec.Name)
	if name == "" {
		name = id
	}
	wantStart := true
	if spec.Start != nil {
		wantStart = *spec.Start
	}

	now := time.Now().UnixMilli()
	m.mu.Lock()
	ss, existed := m.services[id]
	if !existed {
		ss = &serviceState{
			dir:   filepath.Join(m.o.Dir, id),
			unit:  m.o.UnitPrefix + id,
			state: "stopped",
			meta: serviceMeta{
				ID:        id,
				CreatedAt: now,
			},
		}
		m.services[id] = ss
	}
	m.mu.Unlock()

	ss.opMu.Lock()
	defer ss.opMu.Unlock()

	if existed && wantStart {
		_ = m.stopServiceLocked(ctx, ss)
	}
	m.mu.Lock()
	ss.meta.Name = name
	ss.meta.Argv = slices.Clone(spec.Argv)
	ss.meta.Cwd = cwd
	ss.meta.Env = cloneMap(spec.Env)
	ss.meta.Restart = restart
	ss.meta.Port = spec.Port
	ss.meta.UpdatedAt = now
	ss.meta.WantRunning = wantStart
	ss.fails = 0
	ss.nextRestart = time.Time{}
	meta := ss.meta
	m.mu.Unlock()

	if err := saveMeta(ss.dir, meta); err != nil {
		return Entry{}, err
	}
	m.syncServiceTarget(ss)

	if wantStart {
		if err := m.startServiceLocked(ctx, ss); err != nil {
			return m.entryOfService(ctx, ss, false), err
		}
	}
	return m.entryOfService(ctx, ss, false), nil
}

// PatchService updates mutable config fields on an existing managed service.
func (m *Manager) PatchService(ctx context.Context, id string, patch ServicePatch) (Entry, error) {
	ss, err := m.getService(id)
	if err != nil {
		return Entry{}, err
	}
	ss.opMu.Lock()
	defer ss.opMu.Unlock()

	m.mu.Lock()
	meta := ss.meta
	m.mu.Unlock()

	if patch.Name != nil {
		if n := strings.TrimSpace(*patch.Name); n != "" {
			meta.Name = n
		}
	}
	if patch.Argv != nil {
		if len(*patch.Argv) == 0 || strings.TrimSpace((*patch.Argv)[0]) == "" {
			return Entry{}, fmt.Errorf("%w: argv cannot be empty", ErrBadSpec)
		}
		meta.Argv = slices.Clone(*patch.Argv)
	}
	if patch.Cwd != nil {
		cwd := strings.TrimSpace(*patch.Cwd)
		if cwd != "" {
			st, err := os.Stat(cwd)
			if err != nil || !st.IsDir() {
				return Entry{}, fmt.Errorf("%w: cwd %q is not a directory", ErrBadSpec, cwd)
			}
		}
		meta.Cwd = cwd
	}
	if patch.Env != nil {
		meta.Env = cloneMap(patch.Env)
	}
	if patch.Restart != nil {
		r, err := normalizeRestart(*patch.Restart)
		if err != nil {
			return Entry{}, err
		}
		meta.Restart = r
	}
	if patch.Port != nil {
		if *patch.Port < 0 || *patch.Port > 65535 {
			return Entry{}, fmt.Errorf("%w: invalid port %d", ErrBadSpec, *patch.Port)
		}
		meta.Port = *patch.Port
	}
	meta.UpdatedAt = time.Now().UnixMilli()

	if err := saveMeta(ss.dir, meta); err != nil {
		return Entry{}, err
	}
	m.mu.Lock()
	ss.meta = meta
	m.mu.Unlock()
	m.syncServiceTarget(ss)
	return m.entryOfService(ctx, ss, false), nil
}

// StartService starts a stopped or failed managed service.
func (m *Manager) StartService(ctx context.Context, id string) (Entry, error) {
	ss, err := m.getService(id)
	if err != nil {
		return Entry{}, err
	}
	ss.opMu.Lock()
	defer ss.opMu.Unlock()

	if err := m.startServiceLocked(ctx, ss); err != nil {
		return m.entryOfService(ctx, ss, false), err
	}
	return m.entryOfService(ctx, ss, false), nil
}

// StopService stops a running managed service and disables auto-restart until started again.
func (m *Manager) StopService(ctx context.Context, id string) (Entry, error) {
	ss, err := m.getService(id)
	if err != nil {
		return Entry{}, err
	}
	ss.opMu.Lock()
	defer ss.opMu.Unlock()

	if err := m.stopServiceLocked(ctx, ss); err != nil {
		return Entry{}, err
	}
	return m.entryOfService(ctx, ss, false), nil
}

// RestartService stops (if running) and starts a managed service.
func (m *Manager) RestartService(ctx context.Context, id string) (Entry, error) {
	ss, err := m.getService(id)
	if err != nil {
		return Entry{}, err
	}
	ss.opMu.Lock()
	defer ss.opMu.Unlock()

	_ = m.stopServiceLocked(ctx, ss)
	if err := m.startServiceLocked(ctx, ss); err != nil {
		return m.entryOfService(ctx, ss, false), err
	}
	return m.entryOfService(ctx, ss, false), nil
}

// DeleteService stops and removes a managed service and its directory.
func (m *Manager) DeleteService(ctx context.Context, id string) error {
	ss, err := m.getService(id)
	if err != nil {
		return err
	}
	ss.opMu.Lock()
	defer ss.opMu.Unlock()

	_ = m.stopServiceLocked(ctx, ss)

	m.mu.Lock()
	delete(m.services, id)
	m.mu.Unlock()
	m.reg.RemoveTarget(id)

	if err := os.RemoveAll(ss.dir); err != nil {
		return err
	}
	return nil
}

// Logs returns the tail of stdout and/or stderr logs for any registered process.
func (m *Manager) Logs(id string, tailLines int, stream string) (out, errLog, dir string, err error) {
	if tailLines <= 0 {
		tailLines = defaultTail
	}
	m.mu.Lock()
	if ss, ok := m.services[id]; ok {
		dir = ss.dir
	} else if ext, ok := m.externals[id]; ok {
		dir = ext.Dir
	}
	m.mu.Unlock()
	if dir == "" {
		return "", "", "", ErrNotFound
	}
	switch strings.ToLower(strings.TrimSpace(stream)) {
	case "", "all":
		out = readTail(filepath.Join(dir, hold.FileOutLog), maxLogBytes, tailLines)
		errLog = readTail(filepath.Join(dir, hold.FileErrLog), maxLogBytes, tailLines)
	case "out", "stdout":
		out = readTail(filepath.Join(dir, hold.FileOutLog), maxLogBytes, tailLines)
	case "err", "stderr":
		errLog = readTail(filepath.Join(dir, hold.FileErrLog), maxLogBytes, tailLines)
	default:
		return "", "", "", fmt.Errorf("%w: invalid stream %q", ErrBadSpec, stream)
	}
	return out, errLog, dir, nil
}

// Snapshot returns the unified view of all managed services and registered external units.
func (m *Manager) Snapshot(ctx context.Context, withHistory bool) Snapshot {
	pm := m.reg.Snapshot()
	byID := make(map[string]procmon.TargetSnapshot, len(pm.Targets))
	for _, t := range pm.Targets {
		byID[t.ID] = t
	}

	m.mu.Lock()
	svcs := make([]*serviceState, 0, len(m.services))
	for _, ss := range m.services {
		svcs = append(svcs, ss)
	}
	exts := make([]External, 0, len(m.externals))
	for _, ext := range m.externals {
		exts = append(exts, ext)
	}
	m.mu.Unlock()

	procs := make([]Entry, 0, len(svcs)+len(exts))
	for _, ss := range svcs {
		e := m.entryOfService(ctx, ss, withHistory)
		if ts, ok := byID[ss.meta.ID]; ok {
			e.Latest = ts.Latest
			if withHistory {
				e.History = ts.History
			}
		}
		procs = append(procs, e)
	}
	for _, ext := range exts {
		e := m.entryOfExternal(ext)
		if ts, ok := byID[ext.ID]; ok {
			e.Latest = ts.Latest
			if withHistory {
				e.History = ts.History
			}
		}
		procs = append(procs, e)
	}

	kindRank := func(k Kind) int {
		switch k {
		case KindService:
			return 0
		case KindAgent:
			return 1
		default:
			return 2
		}
	}
	slices.SortFunc(procs, func(a, b Entry) int {
		return cmp.Or(
			cmp.Compare(kindRank(a.Kind), kindRank(b.Kind)),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.ID, b.ID),
		)
	})

	snap := Snapshot{
		At:    cmp.Or(pm.At, time.Now().UnixMilli()),
		Total: pm.Total,
		Procs: procs,
	}
	if withHistory {
		snap.History = pm.History
	}
	return snap
}

// Get returns a single Entry by ID.
func (m *Manager) Get(ctx context.Context, id string, withHistory bool) (Entry, error) {
	snap := m.Snapshot(ctx, withHistory)
	for _, p := range snap.Procs {
		if p.ID == id {
			return p, nil
		}
	}
	return Entry{}, ErrNotFound
}

func (m *Manager) getService(id string) (*serviceState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ss, ok := m.services[id]; ok {
		return ss, nil
	}
	if _, ok := m.externals[id]; ok {
		return nil, ErrReadOnly
	}
	return nil, ErrNotFound
}

func (m *Manager) loadPersisted() error {
	entries, err := os.ReadDir(m.o.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		dir := filepath.Join(m.o.Dir, de.Name())
		b, err := os.ReadFile(filepath.Join(dir, metaFile))
		if err != nil {
			continue
		}
		var meta serviceMeta
		if err := json.Unmarshal(b, &meta); err != nil || meta.ID == "" {
			continue
		}
		if meta.Restart == "" {
			meta.Restart = RestartNo
		}
		ss := &serviceState{
			meta:  meta,
			dir:   dir,
			unit:  m.o.UnitPrefix + meta.ID,
			state: "stopped",
		}
		m.services[meta.ID] = ss
		m.syncServiceTarget(ss)
	}
	return nil
}

func (m *Manager) syncServiceTarget(ss *serviceState) {
	m.mu.Lock()
	id, name, dir, restart := ss.meta.ID, ss.meta.Name, ss.dir, ss.meta.Restart
	m.mu.Unlock()
	m.reg.SetTarget(procmon.TargetSpec{
		ID:      id,
		Name:    name,
		Kind:    procmon.KindService,
		Restart: string(restart),
		PIDs: func() []int {
			if pid := hold.ReadPID(dir); pid > 0 {
				return []int{pid}
			}
			return nil
		},
	})
}

func (m *Manager) startServiceLocked(ctx context.Context, ss *serviceState) error {
	if m.o.Launcher == nil {
		return fmt.Errorf("%w: launcher unavailable", ErrBadSpec)
	}
	if m.exe == "" {
		return fmt.Errorf("%w: executable path unavailable", ErrBadSpec)
	}
	// If already running, nothing to do.
	if us, err := m.o.Launcher.State(ctx, ss.unit); err == nil && us.Exists {
		m.mu.Lock()
		ss.state = "running"
		ss.meta.WantRunning = true
		meta := ss.meta
		m.mu.Unlock()
		_ = saveMeta(ss.dir, meta)
		return nil
	}

	m.mu.Lock()
	meta := ss.meta
	ss.state = "starting"
	ss.exitCode = nil
	ss.signal = ""
	m.mu.Unlock()

	env := m.buildEnv(meta.Env, meta.Port)
	hspec := hold.Spec{
		Argv:        slices.Clone(meta.Argv),
		Env:         env,
		Cwd:         meta.Cwd,
		StopGraceMS: int(hold.DefaultStopGrace.Milliseconds()),
	}
	if err := hold.Prepare(ss.dir, hspec); err != nil {
		m.mu.Lock()
		ss.state = "failed"
		m.mu.Unlock()
		return err
	}
	u := platform.Unit{
		Name:        ss.unit,
		Argv:        []string{m.exe, "hold", ss.dir},
		StopPost:    []string{m.exe, "hold", "--stop-post", ss.dir},
		StopTimeout: 2*hold.DefaultStopGrace + 10*time.Second,
	}
	if err := m.o.Launcher.Start(ctx, u); err != nil {
		m.mu.Lock()
		ss.state = "failed"
		m.mu.Unlock()
		return err
	}

	// Briefly wait for pid or immediate exit so the caller sees real state.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if hold.ReadPID(ss.dir) > 0 {
			break
		}
		if ex, _ := hold.ReadExit(ss.dir); ex != nil {
			break
		}
		select {
		case <-ctx.Done():
			break
		case <-time.After(25 * time.Millisecond):
		}
	}

	now := time.Now().UnixMilli()
	ex, _ := hold.ReadExit(ss.dir)
	m.mu.Lock()
	ss.meta.WantRunning = true
	ss.meta.StartedAt = now
	ss.meta.UpdatedAt = now
	if ex != nil {
		ss.applyExitLocked(ex)
	} else {
		ss.state = "running"
	}
	meta = ss.meta
	m.mu.Unlock()
	_ = saveMeta(ss.dir, meta)
	m.syncServiceTarget(ss)
	return nil
}

func (m *Manager) stopServiceLocked(ctx context.Context, ss *serviceState) error {
	m.mu.Lock()
	ss.meta.WantRunning = false
	ss.meta.UpdatedAt = time.Now().UnixMilli()
	ss.fails = 0
	ss.nextRestart = time.Time{}
	meta := ss.meta
	m.mu.Unlock()
	_ = saveMeta(ss.dir, meta)

	if m.o.Launcher != nil {
		if us, err := m.o.Launcher.State(ctx, ss.unit); err == nil && us.Exists {
			if err := m.o.Launcher.Stop(ctx, ss.unit); err != nil {
				return err
			}
			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				us, err := m.o.Launcher.State(ctx, ss.unit)
				if err != nil || !us.Exists {
					break
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(50 * time.Millisecond):
				}
			}
		}
	}
	m.mu.Lock()
	ss.state = "stopped"
	m.mu.Unlock()
	return nil
}

func (m *Manager) reconcileAll(ctx context.Context) {
	if m.o.Launcher == nil {
		return
	}
	m.mu.Lock()
	svcs := make([]*serviceState, 0, len(m.services))
	for _, ss := range m.services {
		svcs = append(svcs, ss)
	}
	m.mu.Unlock()

	now := time.Now()
	for _, ss := range svcs {
		if !ss.opMu.TryLock() {
			continue
		}
		m.reconcileOneLocked(ctx, ss, now)
		ss.opMu.Unlock()
	}
}

func (m *Manager) reconcileOneLocked(ctx context.Context, ss *serviceState, now time.Time) {
	us, err := m.o.Launcher.State(ctx, ss.unit)
	if err != nil {
		return
	}
	if us.Exists {
		m.mu.Lock()
		ss.state = "running"
		if ss.meta.StartedAt > 0 && now.Sub(time.UnixMilli(ss.meta.StartedAt)) >= stableRunAfter {
			ss.fails = 0
		}
		m.mu.Unlock()
		return
	}

	ex, _ := hold.ReadExit(ss.dir)
	m.mu.Lock()
	want := ss.meta.WantRunning
	policy := ss.meta.Restart
	nextAt := ss.nextRestart
	if ex != nil {
		ss.applyExitLocked(ex)
	} else if !want {
		ss.state = "stopped"
	}
	failed := ex == nil || ex.Signal != nil || ex.Code == nil || *ex.Code != 0
	shouldRestart := want && (policy == RestartAlways || (policy == RestartOnFailure && failed))
	if !shouldRestart {
		if want {
			ss.meta.WantRunning = false
			meta := ss.meta
			m.mu.Unlock()
			_ = saveMeta(ss.dir, meta)
			return
		}
		m.mu.Unlock()
		return
	}
	if !nextAt.IsZero() && now.Before(nextAt) {
		m.mu.Unlock()
		return
	}
	ss.fails++
	delay := min(time.Second<<min(ss.fails-1, 5), maxBackoff)
	ss.nextRestart = now.Add(delay)
	m.mu.Unlock()

	if err := m.startServiceLocked(ctx, ss); err != nil && m.o.Logf != nil {
		m.o.Logf("prochost: restart %s: %v", ss.meta.ID, err)
	}
}

func (ss *serviceState) applyExitLocked(ex *hold.Exit) {
	if ex.Code != nil {
		c := *ex.Code
		ss.exitCode = &c
	} else {
		ss.exitCode = nil
	}
	if ex.Signal != nil {
		ss.signal = *ex.Signal
	} else {
		ss.signal = ""
	}
	if ss.signal != "" || (ss.exitCode != nil && *ss.exitCode != 0) {
		ss.state = "failed"
	} else {
		ss.state = "stopped"
	}
}

func (m *Manager) entryOfService(ctx context.Context, ss *serviceState, _ bool) Entry {
	m.mu.Lock()
	meta := ss.meta
	st := ss.state
	code := ss.exitCode
	sig := ss.signal
	dir := ss.dir
	unit := ss.unit
	m.mu.Unlock()

	pid := 0
	if m.o.Launcher != nil {
		if us, err := m.o.Launcher.State(ctx, unit); err == nil {
			if us.Exists {
				st = "running"
				pid = cmp.Or(hold.ReadPID(dir), us.MainPID)
			} else if st == "running" {
				if ex, _ := hold.ReadExit(dir); ex != nil {
					if ex.Code != nil {
						c := *ex.Code
						code = &c
					}
					if ex.Signal != nil {
						sig = *ex.Signal
					}
					if sig != "" || (code != nil && *code != 0) {
						st = "failed"
					} else {
						st = "stopped"
					}
				} else {
					st = "stopped"
				}
			}
		}
	}
	if st == "" {
		st = "stopped"
	}
	return Entry{
		ID:        meta.ID,
		Name:      meta.Name,
		Kind:      KindService,
		State:     st,
		Unit:      unit,
		Dir:       dir,
		Argv:      slices.Clone(meta.Argv),
		Cwd:       meta.Cwd,
		Restart:   meta.Restart,
		Port:      meta.Port,
		PID:       pid,
		ExitCode:  code,
		Signal:    sig,
		StartedAt: meta.StartedAt,
		UpdatedAt: meta.UpdatedAt,
	}
}

func (m *Manager) entryOfExternal(ext External) Entry {
	pid := 0
	if ext.PIDs != nil {
		if pids := ext.PIDs(); len(pids) > 0 {
			pid = pids[0]
		}
	}
	st := ""
	if ext.StateFn != nil {
		st = ext.StateFn()
	}
	if st == "" {
		if pid > 0 {
			st = "running"
		} else {
			st = "stopped"
		}
	}
	return Entry{
		ID:        ext.ID,
		Name:      cmp.Or(ext.Name, ext.ID),
		Kind:      ext.Kind,
		State:     st,
		Unit:      ext.Unit,
		Dir:       ext.Dir,
		PID:       pid,
		StartedAt: ext.StartedAt,
		Session:   ext.Session,
		Agent:     ext.Agent,
	}
}

func (m *Manager) buildEnv(extra map[string]string, port int) []string {
	var base []string
	if m.o.BaseEnv != nil {
		base = m.o.BaseEnv()
	} else {
		base = os.Environ()
	}
	if len(extra) == 0 && port <= 0 {
		return base
	}
	kv := make(map[string]string, len(base)+len(extra)+1)
	for _, e := range base {
		if k, v, ok := strings.Cut(e, "="); ok {
			kv[k] = v
		}
	}
	if port > 0 {
		kv["PORT"] = fmt.Sprintf("%d", port)
	}
	for k, v := range extra {
		if strings.TrimSpace(k) != "" {
			kv[k] = v
		}
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+kv[k])
	}
	return out
}

func saveMeta(dir string, meta serviceMeta) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, metaFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, metaFile))
}

func newServiceID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "p-" + hex.EncodeToString(b[:])
}

func cloneMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func readTail(path string, maxBytes int64, maxLines int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return ""
	}
	size := st.Size()
	start := int64(0)
	if size > maxBytes {
		start = size - maxBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return ""
	}
	if start > 0 {
		if idx := bytes.IndexByte(b, '\n'); idx >= 0 {
			b = b[idx+1:]
		}
	}
	if maxLines > 0 {
		lines := bytes.Split(b, []byte{'\n'})
		if len(lines) > maxLines {
			lines = lines[len(lines)-maxLines:]
			b = bytes.Join(lines, []byte{'\n'})
		}
	}
	return string(b)
}
