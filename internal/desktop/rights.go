package desktop

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/axnotice"
	"github.com/kumoSleeping/iridium/internal/computer/join"
	"github.com/kumoSleeping/iridium/internal/macapp"
	"github.com/kumoSleeping/iridium/internal/macright"
)

// The rights macOS gives an app (internal/macright), asked for where a person sees it (docs/app.md
// "系统授权"): a call that lacks one leaves rights.json in the run directory, from the runtime or
// this computer's own Iridium; the window shows it as a corner card; the card's 授权, a row of the
// settings or the menu opens the page of System Settings, the grant bar on it (grant_darwin.go).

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

// putOff is how long a card put off (以后) stays away.
const putOff = 10 * time.Minute

// rightsKey is the one card's of the rights: no server's.
var rightsKey = requestKey{"", "rights"}

// watchRights shows a card for each request left, and for a command here that macOS turned down
// (axnotice); the func it returns stops it.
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
				} else if u.approving.has(rightsKey) && len(macright.Missing()) == 0 {
					u.approving.drop(rightsKey)
					mygo.RunOnMain(u.refreshApprovalWindow)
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
	card := u.rightsCard(c, f)
	mygo.RunOnMain(func() {
		if time.Since(u.approving.putOff) < putOff {
			return
		}
		if u.approving.add(card) {
			u.refreshApprovalWindow()
		}
	})
}

// rightsCard names who asks, with its face, and what is missing.
func (u *ui) rightsCard(c Config, f rightsFile) cornerCard {
	card := cornerCard{key: rightsKey, Rights: rightNames(f.Rights), Node: join.MachineName()}
	by := f.By
	if by == nil {
		card.Title, card.Text = "Iridium", say("本机的命令缺少系统授权：")
		card.Row = api.SideRow{Title: card.Title, Face: appFace()}
		return card
	}
	card.Text = say("请求使用本机的 Computer Use，缺少系统授权：")
	card.Node = cmp.Or(by.Node, card.Node)
	card.Title = cmp.Or(by.Name, card.Node)
	card.Row = api.SideRow{Title: card.Title, Agent: by.Agent, Color: by.Color}
	for _, s := range c.Servers {
		if s.URL == by.At || serverName(s) == card.Node {
			card.NodeFace = s.Face
		}
	}
	if by.At != "" {
		if c.server(by.At) != nil {
			card.Row.Face = u.face(apiSite{hc: rosterClient, base: by.At, cookie: u.cookies(by.At)}, by.At, by.Face)
		}
	} else if own, done, ok := ownSite(c); ok {
		card.Row.Face = u.face(own, "", by.Face)
		done()
	}
	return card
}

// appFace is Iridium's icon as a face, a data: URL.
var appFace = sync.OnceValue(func() string {
	icon, err := png.Decode(bytes.NewReader(macapp.Icon))
	if err != nil {
		return ""
	}
	var b bytes.Buffer
	if png.Encode(&b, scaleIcon(icon, 96)) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
})

func rightNames(keys []macright.Key) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, rightShort(k))
	}
	return out
}

// add puts card up, or in the place of the one of its key; false: nothing to draw anew.
func (q *approvalQueue) add(card cornerCard) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := slices.IndexFunc(q.pending, func(c cornerCard) bool { return c.key == card.key })
	if i < 0 {
		q.pending = append(q.pending, card)
		return true
	}
	if q.pending[i].Title == card.Title && slices.Equal(q.pending[i].Rights, card.Rights) {
		return false
	}
	q.pending[i] = card
	return true
}

func (q *approvalQueue) has(key requestKey) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.ContainsFunc(q.pending, func(c cornerCard) bool { return c.key == key })
}

func (q *approvalQueue) drop(key requestKey) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = slices.DeleteFunc(q.pending, func(c cornerCard) bool { return c.key == key })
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
