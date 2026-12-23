package testagent

import (
	"context"
	"path/filepath"
	"time"

	"github.com/kumoSleeping/iridium/internal/hold"
	"github.com/kumoSleeping/iridium/internal/platform"
)

// KillAll ends every unit of l named with prefix, its agent with it, and waits, up to ten seconds,
// till each one's StopPost ran: what they write in a test's temp dir is written before the dir is
// removed. holds is where their hold directories are (session.HoldRoot).
func KillAll(l *platform.Direct, prefix, holds string) {
	ctx := context.Background()
	names, _ := l.List(ctx, prefix)
	for _, n := range names {
		l.Stop(ctx, n) // it waits for its agent; killed, it would leave it running
	}
	for deadline := time.Now().Add(10 * time.Second); len(names) > 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		dirs, _ := filepath.Glob(filepath.Join(holds, "*"))
		for _, d := range dirs {
			if e, _ := hold.ReadExit(d); e == nil {
				hold.KillGroup(d)
			}
		}
		names, _ = l.List(ctx, prefix)
	}
	for _, n := range names {
		l.Kill(ctx, n, "KILL", true)
	}
}
