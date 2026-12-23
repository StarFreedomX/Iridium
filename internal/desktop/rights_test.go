package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/macright"
)

func rect(x, y, w, h int) mygo.Rectangle { return mygo.Rectangle{X: x, Y: y, Width: w, Height: h} }

// The bar is under System Settings' window in the middle of its list, over the window's edge
// where the display ends, and gone while another window is over the list or where it would be.
func TestGrantSpot(t *testing.T) {
	area := rect(0, 25, 1710, 1005)
	win := rect(400, 100, 755, 600)
	spot := grantSpot(win, area)
	if spot.Y < win.Y+win.Height || spot.X < win.X || spot.X+spot.Width > win.X+win.Width {
		t.Fatalf("not under the window: %v", spot)
	}
	if low := grantSpot(rect(711, 58, 753, 911), area); low.Y+low.Height > area.Y+area.Height || low.Y < 58 {
		t.Errorf("a window as high as the display: %v is off it", low)
	}
	if side := grantSpot(rect(1500, 100, 755, 600), area); side.X+side.Width > area.X+area.Width {
		t.Errorf("a window half off the display: %v is off it", side)
	}
	for _, c := range []struct {
		name string
		over []mygo.Rectangle
		want bool
	}{
		{"nothing", nil, false},
		{"a window beside it", []mygo.Rectangle{rect(0, 100, 380, 600)}, false},
		{"one over its sidebar", []mygo.Rectangle{rect(300, 100, 300, 500)}, false},
		{"one over the list", []mygo.Rectangle{rect(500, 200, 700, 400)}, true},
		{"one where the bar is", []mygo.Rectangle{rect(600, 750, 300, 200)}, true},
	} {
		if got := covered(win, spot, c.over); got != c.want {
			t.Errorf("%s: covered %v", c.name, got)
		}
	}
}

// The request a call leaves is read once.
func TestAskRights(t *testing.T) {
	t.Setenv("IR_APP_CONFIG", filepath.Join(t.TempDir(), "app.json"))
	if AskRights(nil, macright.Keys) {
		t.Fatal("told with no window open")
	}
	r := &Record{Kind: "window"}
	d, _ := runDir()
	os.MkdirAll(d, 0o700)
	r.save(nil)
	defer r.remove()
	by := &api.CUBy{Name: "千早", Node: "Kumo-2"}
	if !AskRights(by, []macright.Key{macright.Screen}) {
		t.Fatal("not told with a window open")
	}
	f, ok := takeRights()
	if !ok || f.By == nil || *f.By != *by || !slices.Equal(f.Rights, []macright.Key{macright.Screen}) {
		t.Fatalf("read: %+v %v", f, ok)
	}
	if _, ok := takeRights(); ok {
		t.Fatal("read twice")
	}
	if _, err := updateConfig(func(c *Config) { c.DoNotDisturb = true }); err != nil {
		t.Fatal(err)
	}
	if AskRights(by, macright.Keys) {
		t.Fatal("told with 勿扰 on")
	}
}

// The same rights asked for by the same one are told of once a while, others at once; a server's
// side leaves them up.
func TestRightsToldOnce(t *testing.T) {
	var b noticeBoard
	a := alert{to: rightsNotice, title: "千早", text: "缺少系统授权：录屏、辅助功能"}
	if !b.newRights(a) || b.newRights(a) {
		t.Fatal("the same rights told of twice")
	}
	b.put(a)
	b.side("https://a.example", nil, nil, nil)
	if !b.rightsUp() {
		t.Fatal("gone with a server's side")
	}
	a.text = "缺少系统授权：录屏"
	if !b.newRights(a) {
		t.Fatal("another right missing: not told of")
	}
	b.put(a)
	b.done(rightsNotice)
	if b.rightsUp() {
		t.Fatal("given, still up")
	}
}
