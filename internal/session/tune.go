package session

import (
	"context"
	"maps"
	"time"

	"github.com/kumoSleeping/iridium/internal/agents"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/config"
	"github.com/kumoSleeping/iridium/internal/harness"
	"github.com/kumoSleeping/iridium/internal/platform"
	"github.com/kumoSleeping/iridium/internal/reserve"
)

// Tunables are the config's fields the settings page changes while the daemon runs (PUT
// /v1/internal/settings): read through Manager.tuned, never Options.Config, so a change takes at once.
type Tunables struct {
	IdleReap time.Duration // 0: never
	// Modes: the approval mode a new session of each agent starts in; none: the agent's own.
	Modes map[string]string
	// Lang: the user's language ("zh", "en"; "" not known), told agents from their next start.
	Lang string
	// Reserve: what all work together leaves of the machine (LimitWork puts it in force).
	Reserve reserve.Config
}

// TunablesOf are cfg's.
func TunablesOf(cfg config.Config) Tunables {
	return Tunables{IdleReap: cfg.IdleReap.D(), Modes: maps.Clone(cfg.Modes), Lang: cfg.Lang, Reserve: cfg.Reserve}
}

// Tune puts t in place of the live values: idle reaping from the next
// time they are looked at, the default modes from the next start; a language, the channels at
// once (harness.Retuner: a holder's features' texts).
func (m *Manager) Tune(t Tunables) {
	t.Modes = maps.Clone(t.Modes)
	if old := m.tune.Swap(&t); old != nil && old.Lang != t.Lang {
		for _, c := range m.o.Channels {
			if r, ok := c.(harness.Retuner); ok {
				r.Retuned()
			}
		}
	}
}

// Tuned are the live values.
func (m *Manager) Tuned() Tunables {
	t := *m.tune.Load()
	t.Modes = maps.Clone(t.Modes)
	return t
}

// Machine is this machine's size, 0 for what work here cannot be limited in.
func (m *Manager) Machine() platform.Limits {
	if l, ok := m.o.Launcher.(platform.Limiter); ok {
		return l.Machine()
	}
	return platform.Limits{}
}

// LimitWork holds all agents and services together to what the reserve leaves of the machine.
// One started by an Iridium of before the slice (platform.WorkSlice) is in it from its next start.
func (m *Manager) LimitWork(ctx context.Context) error {
	l, ok := m.o.Launcher.(platform.Limiter)
	size := m.Machine()
	if !ok || size == (platform.Limits{}) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	m.limiting.Lock() // the last set is the last in force
	defer m.limiting.Unlock()
	work := m.tuned().Reserve.Of(size).Work(size)
	if err := l.Limit(ctx, work); err != nil {
		return err
	}
	m.o.Logf("session: all work together: at most %d MB of memory, %d cores (0: no limit)", work.Memory>>20, work.CPU)
	return nil
}

func (m *Manager) tuned() *Tunables { return m.tune.Load() }

// defaultMode is the mode a new process of agent a starts in when its session has none: the
// config's for a, else the agent's own default (agents.Info.DefaultMode).
func (m *Manager) defaultMode(a api.Agent) string {
	if mode := m.tuned().Modes[string(a)]; mode != "" {
		return mode
	}
	if info, ok := agents.Get(a); ok {
		return info.Caps.DefaultMode
	}
	return ""
}
