package hold

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kumoSleeping/iridium/internal/platform"
)

// DefaultLaunchWait is how long Launch waits for a newly started holder to become ready.
const DefaultLaunchWait = 10 * time.Second

// LaunchOptions configures Launch, the shared startup path for agents and managed services.
type LaunchOptions struct {
	Launcher    platform.Launcher
	Unit        string
	Exe         string
	Dir         string
	Spec        Spec
	Work        platform.Work
	For         string // whose work (platform.Unit)
	StopTimeout time.Duration // 0 -> 2*grace + 10s
	Wait        time.Duration // 0 -> DefaultLaunchWait
	// WaitInput: wait until the holder opens its input pipe (interactive agents).
	// When false, waits until the child PID or exit file appears (background services).
	WaitInput bool
	// BeforeStart, if set, runs after Prepare and before Launcher.Start (e.g. writing proc metadata).
	BeforeStart func() error
}

// Launch prepares dir, starts the holder unit via o.Launcher, and waits until the holder
// is ready (or exited). If waiting fails, the started unit is stopped before returning.
func Launch(ctx context.Context, o LaunchOptions) (*Input, error) {
	if err := Prepare(o.Dir, o.Spec); err != nil {
		return nil, err
	}
	if o.BeforeStart != nil {
		if err := o.BeforeStart(); err != nil {
			return nil, err
		}
	}
	stopTimeout := o.StopTimeout
	if stopTimeout <= 0 {
		grace := DefaultStopGrace
		if o.Spec.StopGraceMS > 0 {
			grace = time.Duration(o.Spec.StopGraceMS) * time.Millisecond
		}
		stopTimeout = 2*grace + 10*time.Second
	}
	u := platform.Unit{
		Name:        o.Unit,
		Argv:        []string{o.Exe, "hold", o.Dir},
		StopPost:    []string{o.Exe, "hold", "--stop-post", o.Dir},
		StopTimeout: stopTimeout,
		Work:        o.Work,
		For:         o.For,
	}
	if err := o.Launcher.Start(ctx, u); err != nil {
		return nil, err
	}
	wait := o.Wait
	if wait <= 0 {
		wait = DefaultLaunchWait
	}
	var in *Input
	var err error
	if o.WaitInput {
		in = NewInput(o.Dir)
		err = WaitInput(ctx, in, o.Dir, o.Launcher, o.Unit, wait)
	} else {
		err = WaitReady(ctx, o.Dir, o.Launcher, o.Unit, wait)
	}
	if err != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = o.Launcher.Stop(stopCtx, o.Unit)
		cancel()
		return nil, err
	}
	return in, nil
}

// WaitInput waits for the holder of unit to open its input pipe, or to have exited.
func WaitInput(ctx context.Context, in *Input, dir string, l platform.Launcher, unit string, wait time.Duration) error {
	for deadline := time.Now().Add(wait); !in.Ready(); {
		if e, _ := ReadExit(dir); e != nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			if st, err := l.State(ctx, unit); err != nil || st.Exists {
				return nil
			}
			return fmt.Errorf("%w: it did not come up and its unit is gone: %s", ErrNoHolder, l.Where(unit))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	return nil
}

// WaitReady waits until a started holder writes its child PID or an exit file.
func WaitReady(ctx context.Context, dir string, l platform.Launcher, unit string, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		if ReadPID(dir) > 0 {
			return nil
		}
		if e, _ := ReadExit(dir); e != nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			if st, err := l.State(ctx, unit); err != nil || st.Exists {
				return nil
			}
			return fmt.Errorf("hold: unit %s did not come up: %s", unit, l.Where(unit))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Alive reports whether a holder currently holds dir's lock file, without spawning
// external tools (such as systemctl).
func Alive(dir string) bool {
	lock := filepath.Join(dir, FileLock)
	st, err := os.Lstat(lock)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	unlock, err := platform.TryLock(lock)
	if err != nil {
		return true
	}
	unlock()
	return false
}
