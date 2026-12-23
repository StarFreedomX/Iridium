package desktop

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/axnotice"
	"github.com/kumoSleeping/iridium/internal/computer/join"
	"github.com/kumoSleeping/iridium/internal/macright"
	"github.com/kumoSleeping/iridium/internal/osnotice"
)

// The rights macOS gives an app (internal/macright), asked for where a person sees it (docs/app.md
// "系统授权"): a call that lacks one leaves rights.json in the run directory, from the runtime or
// this computer's own Iridium; the app has the system notify of it; its 授权, a row of the settings
// or the menu opens the page of System Settings, the grant bar on it (grant_darwin.go).

type rightsFile struct {
	By     *api.CUBy      `json:"by,omitempty"`
	Rights []macright.Key `json:"rights"`
}

// AskRights asks this computer's person for rights, for by (cuhost.Host.Ask); false: no window
// shows it.
func AskRights(by *api.CUBy, rights []macright.Key) bool {
	d, err := runDir()
	if err != nil || !windowOpen() {
		return false
	}
	if c, err := loadConfig(); err != nil || c.DoNotDisturb {
		return false
	}
	b, _ := json.Marshal(rightsFile{By: by, Rights: rights})
	return writeWhole(filepath.Join(d, "rights.json"), b) == nil
}

// takeRights is the request left, taken out of the run directory.
func takeRights() (f rightsFile, ok bool) {
	d, err := runDir()
	if err != nil {
		return f, false
	}
	p := filepath.Join(d, "rights.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return f, false
	}
	_ = os.Remove(p)
	return f, json.Unmarshal(b, &f) == nil && len(f.Rights) > 0
}

// putOff is how long the same rights asked for by the same one are not told of again.
const putOff = 10 * time.Minute

// rightsNotice is the notification of the rights: no server's.
var rightsNotice = noticeTarget{ID: "rights"}

// watchRights tells of each request left, and of a command here that macOS turned down (axnotice);
// the func it returns stops it.
func (u *ui) watchRights() func() {
	if runtime.GOOS != "darwin" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	stop := axnotice.Listen(func() {
		if !macright.Has(macright.Access) {
			u.askRights(rightsFile{Rights: []macright.Key{macright.Access}})
		}
	})
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if f, ok := takeRights(); ok {
					u.askRights(f)
				} else if u.notices.rightsUp() && len(macright.Missing()) == 0 {
					u.notices.done(rightsNotice)
				}
			}
		}
	}()
	return func() { cancel(); stop() }
}

func (u *ui) askRights(f rightsFile) {
	c, err := loadConfig()
	if err != nil || c.DoNotDisturb || granting() {
		return
	}
	a := u.rightsAlert(c, f)
	if u.notices.newRights(a) {
		u.notices.put(a)
	}
}

// newRights: were the rights not told of just now in a's words?
func (b *noticeBoard) newRights(a alert) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	text := a.title + "\n" + a.text
	if b.rights.text == text && time.Since(b.rights.at) < putOff {
		return false
	}
	b.rights.text, b.rights.at = text, time.Now()
	return true
}

// rightsUp: is the notification of the rights up, and told of lately? Whether they are given by now
// is not asked for ever: it starts a process each time.
func (b *noticeBoard) rightsUp() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return time.Since(b.rights.at) < putOff && slices.ContainsFunc(b.want, func(a alert) bool { return a.to == rightsNotice })
}

// rightsAlert names who asks, with its face, and what is missing.
func (u *ui) rightsAlert(c Config, f rightsFile) alert {
	a := alert{to: rightsNotice, from: join.MachineName(), stay: true, keys: []osnotice.Key{{ID: "grant", Label: say("授权")}}}
	missing := strings.Join(rightNames(f.Rights), say("、"))
	by := f.By
	if by == nil {
		a.title, a.text = "Iridium", say("本机的命令缺少系统授权：")+missing
		return a
	}
	a.text = say("请求使用本机的 Computer Use，缺少系统授权：") + missing
	a.from = cmp.Or(by.Node, a.from)
	a.title = cmp.Or(by.Name, a.from)
	if by.At != "" {
		if c.server(by.At) != nil {
			a.faces = append(a.faces, u.face(apiSite{hc: rosterClient, base: by.At, cookie: u.cookies(by.At)}, by.At, by.Face))
		}
	} else if own, done, ok := ownSite(c); ok {
		a.faces = append(a.faces, u.face(own, "", by.Face))
		done()
	}
	for _, s := range c.Servers {
		if s.URL == by.At || serverName(s) == a.from {
			a.faces = append(a.faces, s.Face)
		}
	}
	return a
}

func rightNames(keys []macright.Key) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, rightShort(k))
	}
	return out
}

const (
	grantW, grantH = 436, 104
	grantGap       = 8
	// settingsSide is the width of System Settings' own sidebar: the list is right of it.
	settingsSide = 215
)

// grantSpot is where the grant bar goes with System Settings' window at win: under its lower edge
// in the middle of the list, over that edge where the display's area ends before it.
func grantSpot(win, area mygo.Rectangle) mygo.Rectangle {
	x := win.X + settingsSide + (win.Width-settingsSide-grantW)/2
	y := win.Y + win.Height + grantGap
	x = max(area.X+grantGap, min(x, area.X+area.Width-grantW-grantGap))
	y = max(area.Y+grantGap, min(y, area.Y+area.Height-grantH-grantGap))
	return mygo.Rectangle{X: x, Y: y, Width: grantW, Height: grantH}
}

// covered reports whether one of the windows over System Settings' (at win) hides its list, or is
// where the bar (at spot) would be.
func covered(win, spot mygo.Rectangle, over []mygo.Rectangle) bool {
	x, y := win.X+settingsSide+(win.Width-settingsSide)/2, win.Y+win.Height/2
	for _, w := range over {
		if x >= w.X && x < w.X+w.Width && y >= w.Y && y < w.Y+w.Height {
			return true
		}
		if w.X < spot.X+spot.Width && spot.X < w.X+w.Width && w.Y < spot.Y+spot.Height && spot.Y < w.Y+w.Height {
			return true
		}
	}
	return false
}

// isSettings: is path the program of System Settings (System Preferences before macOS 13)?
func isSettings(path string) bool {
	return strings.Contains(path, "/System Settings.app/Contents/MacOS/") || strings.Contains(path, "/System Preferences.app/Contents/MacOS/")
}
