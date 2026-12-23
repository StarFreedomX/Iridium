package server

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/session"
)

// limiting is a launcher that can hold work to limits, of a machine of 32 GB and 16 cores.
type limiting struct {
	platform.Launcher
	mu   sync.Mutex
	last platform.Limits
	err  error
}

func (l *limiting) Machine() platform.Limits { return platform.Limits{Memory: 32768 << 20, CPU: 16} }

func (l *limiting) Limit(_ context.Context, to platform.Limits) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err == nil {
		l.last = to
	}
	return l.err
}

func TestReserveSettings(t *testing.T) {
	t.Parallel()
	var l *limiting
	srv, cfg, work := setupWith(t, func(o *session.Options) {
		l = &limiting{Launcher: o.Launcher}
		o.Launcher = l
	})
	r := serveLive(t, srv, cfg, work, nil)
	n := func(v int) *int { return &v }
	put := func(want int, p api.ReservePatch) *api.ReserveSettings {
		t.Helper()
		var got api.Settings
		r.want(want, "web", "PUT", "/v1/internal/settings", api.SettingsPatch{Reserve: &p}, &got)
		return got.Reserve
	}
	var s api.Settings
	r.want(200, "web", "GET", "/v1/internal/settings", nil, &s)
	auto := api.ReserveSettings{
		Memory: api.ReserveAmount{Now: 6144, Auto: 6144, Max: 16384, Total: 32768},
		CPU:    api.ReserveAmount{Now: 2, Auto: 2, Max: 8, Total: 16},
	}
	if s.Reserve == nil || *s.Reserve != auto {
		t.Fatalf("of itself: %+v", s.Reserve)
	}

	got := put(200, api.ReservePatch{MemoryMB: n(4096)})
	if got.Memory.Now != 4096 || !got.Memory.Set || got.CPU != auto.CPU {
		t.Errorf("memory set: %+v", got)
	}
	if want := (platform.Limits{Memory: (32768 - 4096) << 20, CPU: 14}); l.last != want {
		t.Errorf("in force: %+v, want %+v", l.last, want)
	}
	if got := put(200, api.ReservePatch{CPUCores: n(0)}); got.CPU.Now != 0 || !got.CPU.Set || l.last.CPU != 0 || got.Memory.Now != 4096 {
		t.Errorf("no core kept: %+v, in force %+v", got, l.last)
	}
	if got := put(200, api.ReservePatch{MemoryMB: n(-1), CPUCores: n(-1)}); *got != auto {
		t.Errorf("automatic again: %+v", got)
	}
	put(400, api.ReservePatch{MemoryMB: n(16385)})
	put(400, api.ReservePatch{CPUCores: n(-2)})

	l.err = errors.New("systemctl: no")
	put(500, api.ReservePatch{CPUCores: n(3)})
}

// Where work cannot be limited, there is no reserve to set.
func TestReserveNowhere(t *testing.T) {
	t.Parallel()
	r := start(t)
	var s api.Settings
	r.want(200, "web", "GET", "/v1/internal/settings", nil, &s)
	if s.Reserve != nil {
		t.Errorf("%+v", s.Reserve)
	}
	r.want(400, "web", "PUT", "/v1/internal/settings", map[string]any{"reserve": map[string]int{"cpuCores": 1}}, nil)
}
