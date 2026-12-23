package desktop

import (
	"bytes"
	"image/png"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	mui "github.com/egoist/mygo/ui"

	"github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/macapp"
	"github.com/kumoSleeping/iridium/internal/macright"
)

func rightsLang() string {
	if appEnglish.Load() {
		return "en"
	}
	return "zh_CN"
}

func rightShort(k macright.Key) string { return macright.Short(k, rightsLang()) }

func consoleRights() []ConsoleRight {
	out := make([]ConsoleRight, 0, len(macright.Keys))
	for _, k := range macright.Keys {
		out = append(out, ConsoleRight{Key: k, Name: macright.Name(k, rightsLang()), OK: macright.Has(k)})
	}
	return out
}

// grant is the grant bar on screen; the main thread's.
var grant *grantBar

func granting() bool {
	up := make(chan bool, 1)
	mygo.RunOnMain(func() { up <- grant != nil })
	return <-up
}

// giveRight opens the page of System Settings right k is given on, with the grant bar where
// Iridium does not have it; k "": the first one missing, the first of all where none is.
func giveRight(k macright.Key) {
	go func() {
		miss := macright.Missing()
		if k == "" {
			k = append(miss, macright.Keys...)[0]
		}
		has := macright.Has(k)
		mygo.RunOnMain(func() {
			switch {
			case has:
				openRightPage(k)
			case grant != nil:
				grant.turn(k)
			default:
				openGrant(k)
			}
		})
	}()
}

func openRightPage(k macright.Key) {
	if err := mygo.Shell.OpenExternal(macright.Page(k)); err != nil {
		mygo.Dialog.Message(mygo.MessageOptions{Title: say("系统授权"), Message: macright.Name(k, rightsLang())})
	}
}

// grantBar is one bar for both rights. It stays on System Settings' window and goes with it.
type grantBar struct {
	grantView
	win  *mygo.Window
	done chan struct{}
}

func openGrant(k macright.Key) {
	exe, _ := os.Executable()
	app := macapp.Of(exe)
	files, err := transfer.FileData(app)
	if app == "" || err != nil {
		mygo.Dialog.Message(mygo.MessageOptions{Title: say("系统授权"), Message: say("请从 Iridium.app 启动后再授权。")})
		return
	}
	icon, err := png.Decode(bytes.NewReader(macapp.Icon))
	if err != nil {
		openRightPage(k)
		return
	}
	cfg, _ := loadConfig()
	pal := railDay
	if railDark(cfg) {
		pal = railNight
	}
	g := &grantBar{done: make(chan struct{}), grantView: grantView{
		files: files, icon: mui.NewBitmap(scaleIcon(icon, 2*grantIcon)), preview: scaleIcon(icon, grantIcon),
		pal: pal, at: k, has: map[macright.Key]bool{}, name: rightShort,
	}}
	g.close = func() { g.win.Close() }
	g.press = g.turn
	g.changed = func() { g.win.Invalidate() }
	g.drop = func() { go g.dropped() }
	g.win = mygo.NewWindow(mygo.WindowOptions{
		Title: say("系统授权"), Width: grantW, Height: grantH, Hidden: true,
		Frameless: true, CornerRadius: 20, Panel: true, DisableResize: true, DisableMove: true,
		Content: mui.View(g.draw),
	})
	g.win.OnClosed(func() {
		grant = nil
		close(g.done)
	})
	grant = g
	g.turn(k)
	go g.follow()
	go g.watch()
}

// turn shows right k's page, what the system kept of it from another build dropped first.
func (g *grantBar) turn(k macright.Key) {
	g.at, g.failed = k, false
	g.win.Invalidate()
	go func() {
		if !macright.Has(k) {
			macright.Forget(k, macapp.ID)
		}
		mygo.RunOnMain(func() { openRightPage(k) })
	}()
}

// watch asks each second whether a right was given: the next one's page then, and none left, the
// bar goes.
func (g *grantBar) watch() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	had := map[macright.Key]bool{}
	for {
		now := map[macright.Key]bool{}
		for _, k := range macright.Keys {
			now[k] = macright.Has(k)
		}
		changed := false
		for k, ok := range now {
			changed = changed || ok != had[k]
		}
		if changed {
			had = now
			g.win.Update(func() {
				g.has = now
				g.failed = g.failed && !now[g.at]
			})
			if left := missingOf(now); len(left) < len(now) {
				go g.next(left)
			}
		}
		select {
		case <-g.done:
			return
		case <-t.C:
		}
	}
}

// next leaves the check to be seen, then goes on to the first of left; none: the bar closes.
func (g *grantBar) next(left []macright.Key) {
	wait := 1100 * time.Millisecond
	if len(left) == 0 {
		wait = 2 * time.Second
	}
	select {
	case <-g.done:
		return
	case <-time.After(wait):
	}
	mygo.RunOnMain(func() {
		switch {
		case grant != g:
		case len(left) == 0:
			g.win.Close()
		case g.has[g.at]:
			g.turn(left[0])
		}
	})
}

// dropped: let go over a list. The system asks for the password first; still not had well after
// it, what it kept is dropped, for the next drag to take.
func (g *grantBar) dropped() {
	k := g.at
	select {
	case <-g.done:
		return
	case <-time.After(12 * time.Second):
	}
	if macright.Has(k) {
		return
	}
	macright.Forget(k, macapp.ID)
	g.win.Update(func() { g.failed = g.at == k && !g.has[k] && !g.dragging })
}

// follow keeps the bar on System Settings' window: gone with it while it is minimised, on another
// Space or covered, closed as it is closed.
func (g *grantBar) follow() {
	be, err := icu.NewNativeBackend()
	if err != nil {
		mygo.RunOnMain(g.win.Close)
		return
	}
	screen, ok := be.(interface {
		Windows() ([]icu.Window, error)
		AllWindows() ([]icu.Window, error)
	})
	if !ok {
		return
	}
	var (
		spot        mygo.Rectangle
		shown, seen bool
		moved       time.Time
		there       = time.Now() // when its window was last had, on screen or not
		began       = there
		asked       time.Time
	)
	for {
		wins, err := screen.Windows()
		at, ok := mygo.Rectangle{}, false
		if err == nil {
			at, ok = settingsAt(wins)
		}
		now := time.Now()
		if ok {
			there, seen = now, true
		} else if now.Sub(asked) > 500*time.Millisecond {
			asked = now
			if every, err := screen.AllWindows(); err == nil {
				if _, _, had := settingsIn(every); had {
					there = now
				}
			}
		}
		if seen && now.Sub(there) > 2*time.Second || !seen && now.Sub(began) > 20*time.Second {
			mygo.RunOnMain(func() {
				if grant == g {
					g.win.Close()
				}
			})
			return
		}
		if ok != shown || ok && at != spot {
			if ok && at != spot {
				moved = now
			}
			spot, shown = at, ok
			mygo.RunOnMain(func() { g.put(at, ok) })
		}
		wait := 120 * time.Millisecond
		if now.Sub(moved) < 600*time.Millisecond {
			wait = 16 * time.Millisecond
		}
		select {
		case <-g.done:
			return
		case <-time.After(wait):
		}
	}
}

func (g *grantBar) put(at mygo.Rectangle, show bool) {
	if grant != g {
		return
	}
	if !show {
		if !g.dragging {
			g.win.Hide()
		}
		return
	}
	g.win.SetBounds(at)
	if !g.win.IsVisible() {
		g.win.ShowInactive()
	}
}

// settingsAt is where the bar goes now; false: System Settings is not there to be dragged into.
func settingsAt(wins []icu.Window) (mygo.Rectangle, bool) {
	win, over, ok := settingsIn(wins)
	if !ok {
		return mygo.Rectangle{}, false
	}
	area := onMainGet(func() mygo.Rectangle {
		return mygo.Screen.DisplayNearestPoint(mygo.Point{X: win.X + win.Width/2, Y: win.Y + win.Height/2}).WorkArea
	})
	spot := grantSpot(win, area)
	return spot, !covered(win, spot, over)
}

// settingsIn is System Settings' largest window among wins (front to back), with what is over it.
func settingsIn(wins []icu.Window) (win mygo.Rectangle, over []mygo.Rectangle, ok bool) {
	var ahead []mygo.Rectangle
	for _, w := range wins {
		r := mygo.Rectangle{X: int(w.OriginX), Y: int(w.OriginY), Width: int(w.LogicalW), Height: int(w.LogicalH)}
		if !isSettings(programOf(w.PID)) {
			ahead = append(ahead, r)
			continue
		}
		if !ok || r.Width*r.Height > win.Width*win.Height {
			win, over, ok = r, ahead[:len(ahead):len(ahead)], true
		}
	}
	return win, over, ok
}

var pidPath = sync.OnceValue(func() func(int32, unsafe.Pointer, uint32) int32 {
	var f func(int32, unsafe.Pointer, uint32) int32
	purego.RegisterLibFunc(&f, purego.RTLD_DEFAULT, "proc_pidpath")
	return f
})

// programOf is the path of the program process pid runs.
func programOf(pid int32) string {
	buf := make([]byte, 4096)
	n := pidPath()(pid, unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n <= 0 {
		return ""
	}
	return string(buf[:n])
}

func onMainGet[T any](f func() T) T {
	c := make(chan T, 1)
	mygo.RunOnMain(func() { c <- f() })
	return <-c
}
