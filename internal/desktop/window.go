package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/macapp"
)

// follow draws the tray again when what the runtime says changes (its joins' states, this
// computer's Iridium's), looked at every few seconds: the runtime is another process.
func (u *ui) follow() {
	last := ""
	for {
		time.Sleep(3 * time.Second)
		r, ok := RuntimeRecord()
		var b strings.Builder
		fmt.Fprint(&b, ok, r.Server, r.ServerError)
		keys := make([]string, 0, len(r.Joins))
		for k := range r.Joins {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprint(&b, k, r.Joins[k])
		}
		if s := b.String(); s != last {
			last = s
			u.redraw()
		}
	}
}

// updateChanged: what the app's update shows changed (selfupdate.go): the tray, hub, and all
// server pages' App Settings state are refreshed.
func (u *ui) updateChanged() {
	u.redraw()
	c, _ := loadConfig()
	u.tellAppState(c)
}

// darwinRelaunchScript waits for the old GUI PID ($1) to exit completely (force-killing it at
// tick $4 if wedged, up to $5 ticks of $6 seconds each) so singleInstance.lock is released before
// launching the new bundle/binary ($2) via $7 (default /usr/bin/open). With -n: a window always
// comes, whatever else of the bundle LaunchServices has registered. Without it, a service that was
// registered was brought to the front instead, "not responding" (kumo, 2026-12-22).
const darwinRelaunchScript = `
pid="$1"
target="$2"
mode="$3"
kill_at="$4"
max_ticks="$5"
tick_s="$6"
open_bin="$7"
i=0
while kill -0 "$pid" 2>/dev/null; do
  i=$((i + 1))
  if [ "$i" -eq "$kill_at" ]; then
    kill -9 "$pid" 2>/dev/null || true
  fi
  if [ "$i" -ge "$max_ticks" ]; then
    break
  fi
  sleep "$tick_s"
done
if [ "$mode" = "app" ]; then
  exec "$open_bin" -n "$target"
else
  exec "$target" window
fi
`

func spawnDarwinRelaunchHelper(pid int, target, mode string, killAt, maxTicks int, tickSec, openBin string) error {
	if openBin == "" {
		openBin = "/usr/bin/open"
	}
	cmd := exec.Command(
		"/bin/sh", "-c", darwinRelaunchScript, "iridium-relaunch",
		strconv.Itoa(pid), target, mode,
		strconv.Itoa(killAt), strconv.Itoa(maxTicks), tickSec, openBin,
	)
	Detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

// restartApp starts the window again on the binary on disk and quits this one; the runtime is
// another process and runs on. On macOS, mygo.App.Relaunch runs `open -n` before the old PID exits
// and releases singleInstance.lock, causing the new instance to exit or leaving a zombie process;
// instead we spawn a detached helper that waits for our PID to exit (force-killing past 4s if
// wedged) and then opens the bundle.
func (u *ui) restartApp() {
	if runtime.GOOS == "darwin" {
		if exe, err := ownExe(); err == nil && exe != "" {
			target, mode := exe, "bin"
			if app := macapp.Of(exe); app != "" {
				target, mode = app, "app"
			}
			// 50 ticks * 0.1s = 5.0s max wait; force-kill at tick 40 (4.0s).
			if err := spawnDarwinRelaunchHelper(os.Getpid(), target, mode, 40, 50, "0.1", "/usr/bin/open"); err == nil {
				time.AfterFunc(2500*time.Millisecond, func() { os.Exit(0) })
				mygo.App.Quit()
				return
			}
		}
	}
	mygo.App.Relaunch()
}

const runtimeRecoverAfter = time.Minute

// runtimeRecovery tracks how long the Windows runtime has been absent so syncRuntime restarts it
// once it stays down for runtimeRecoverAfter (fixed 1-minute interval, never giving up). Brief
// gaps during updates, `ir stop` (which removes the service file), and newer-database errors reset
// the timer and never trigger recovery.
type runtimeRecovery struct {
	downSince time.Time
}

func (r *runtimeRecovery) step(now time.Time, running, needed, hasService, dbNewer, updating bool) bool {
	if running || !needed || !hasService || dbNewer || updating {
		r.downSince = time.Time{}
		return false
	}
	if r.downSince.IsZero() {
		r.downSince = now
		return false
	}
	if now.Sub(r.downSince) < runtimeRecoverAfter {
		return false
	}
	r.downSince = now
	return true
}

func (u *ui) maybeRecoverRuntime(now time.Time, rec *runtimeRecovery, c Config, self string, logf func(string, ...any)) bool {
	_, running := runtimeRecordFn()
	updating := u.upd != nil && u.upd.view().Phase == "applying"
	dbNewer := u.here.currentServerError() == ServerErrorDatabaseNewer
	if !rec.step(now, running, c.needed(), hasServiceFn(), dbNewer, updating) {
		return false
	}
	cfgPath := ""
	if c.serverOn() {
		cfgPath = localPath()
		st, err := localUpdateState(cfgPath)
		if err == nil {
			if st.Phase == "restarting" || !st.Managed {
				rec.downSince = time.Time{}
				return false
			}
		} else if !isNoServerError(err) {
			return false
		}
	}
	ran, _, _ := u.here.startRuntime(context.Background(), self, cfgPath, true, logf)
	return ran
}

// syncRuntime keeps ir's service as the settings need it (kumo, 2026-11-22): started once
// something needs it (an Iridium joined here; this computer's own is started by startLocal),
// taken away once nothing does, the window then only showing others. On Windows, where Task
// Scheduler does not restart a task whose process exited non-zero, it also recovers a crashed
// runtime after it has been absent for 1 minute while the service file is still present.
func (u *ui) syncRuntime(logf func(string, ...any)) {
	envRead.Wait()
	var seen time.Time
	var hadConfig bool
	var rec runtimeRecovery
	var lastCfg Config
	for ; ; time.Sleep(2 * time.Second) {
		if p, err := configPath(); err == nil {
			if t := modTime(p); !t.Equal(seen) {
				// Never interpret a failed settings read as a request to stop Link.
				c, err := loadConfig()
				if err != nil {
					logf("runtime: settings: %v", err)
					continue
				}
				seen = t
				lastCfg = c
				_, running := runtimeRecordFn()
				need := c.needed()
				self, err := selfExe()
				switch {
				case err != nil:
				case need && !running && !c.serverOn():
					_, _, _ = u.here.startRuntime(context.Background(), self, "", true, logf)
				case !need && running:
					cmd := exec.Command(self, "stop")
					quiet(cmd)
					out, err := cmd.CombinedOutput()
					logf("runtime: ir stop: %v\n%s", err, out)
				}
				hadConfig = true
			}
		}
		if runtime.GOOS == "windows" && hadConfig {
			if self, err := selfExe(); err == nil {
				u.maybeRecoverRuntime(time.Now(), &rec, lastCfg, self, logf)
			}
		}
	}
}

// keepFrame: a window opens where and as large as it was last (Config.Windows, Config.HubFrame),
// given as it is made; keep is given that as w moves and resizes.
func (u *ui) keepFrame(w *mygo.Window, keep func(Frame)) {
	var mu sync.Mutex
	var t *time.Timer
	save := func() {
		mu.Lock()
		defer mu.Unlock()
		if t != nil {
			t.Stop()
		}
		t = time.AfterFunc(700*time.Millisecond, func() {
			u.mu.Lock()
			here := slices.Contains(u.wins, w)
			u.mu.Unlock()
			if !here || w.IsMaximized() || w.IsFullScreen() || w.IsMinimized() {
				return
			}
			x, y := w.Position()
			ww, h := w.Size()
			keep(Frame{X: x, Y: y, W: ww, H: h})
		})
	}
	w.OnMove(save)
	w.OnResize(save)
}
