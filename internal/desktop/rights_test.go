package desktop

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/macapp"
	"github.com/kumoSleeping/iridium/internal/macright"
)

func rect(x, y, w, h int) mygo.Rectangle { return mygo.Rectangle{X: x, Y: y, Width: w, Height: h} }

// The bar is under System Settings' window in the middle of its list, over the window's edge
// where the display ends, and gone while another window is over the list or where it would be.
func TestGrantSpot(t *testing.T) {
	area := rect(0, 25, 1710, 1005)
	win := rect(400, 100, 755, 600)
	spot := grantSpot(win, area)
	if want := rect(400+215+(755-215-436)/2, 708, 436, 104); spot != want {
		t.Fatalf("under the window: %v, not %v", spot, want)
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
	if b.rightsUp() || len(b.want) != 0 {
		t.Fatalf("given, still up: %+v", b.want)
	}
}

// The bar's words and steps by what is had. IR_SHOTS: the pictures go there.
func TestGrantView(t *testing.T) {
	icon, err := png.Decode(bytes.NewReader(macapp.Icon))
	if err != nil {
		t.Fatal(err)
	}
	names := map[macright.Key]string{macright.Access: "设备控制和数据访问", macright.Screen: "录屏", noticeRight: "系统通知"}
	for _, c := range []struct {
		name   string
		at     macright.Key
		has    []macright.Key
		failed bool
		want   string
	}{
		{"first", macright.Access, nil, false, "将 Iridium 拖入上方列表"},
		{"failed", macright.Access, nil, true, "未生效，请再拖入一次"},
		{"given", macright.Access, []macright.Key{macright.Access}, false, "已授权"},
		{"second", macright.Screen, []macright.Key{macright.Access}, false, "将 Iridium 拖入上方列表"},
		{"done", macright.Screen, macright.Keys, false, "授权完成"},
		{"notices", noticeRight, nil, false, "打开“允许通知”"},
		{"notices-done", noticeRight, []macright.Key{noticeRight}, false, "授权完成"},
	} {
		for _, pal := range []railPalette{railDay, railNight} {
			var pressed macright.Key
			steps, last := macright.Keys, macright.Screen
			if c.at == noticeRight {
				steps, last = []macright.Key{noticeRight}, noticeRight
			}
			g := &grantView{
				icon: mui.NewBitmap(scaleIcon(icon, 2*grantIcon)), preview: scaleIcon(icon, grantIcon), pal: pal,
				steps: steps, at: c.at, has: map[macright.Key]bool{}, failed: c.failed,
				name: func(k macright.Key) string { return names[k] }, press: func(k macright.Key) { pressed = k },
				drop: func() {}, changed: func() {}, close: func() {},
			}
			for _, k := range c.has {
				g.has[k] = true
			}
			tt := mui.NewTester(g.draw, grantW, grantH)
			tt.SetScale(2)
			tt.Frame()
			if !tt.HasText(c.want) {
				t.Errorf("%s: %v, not %q", c.name, tt.Texts(), c.want)
			}
			if err := tt.Click(names[last]); err != nil || pressed != last {
				t.Errorf("%s: the step pressed: %q %v", c.name, pressed, err)
			}
			if dir := os.Getenv("IR_SHOTS"); dir != "" {
				tt.Move(200, 100)
				tt.Frame()
				var b bytes.Buffer
				png.Encode(&b, tt.Image())
				mode := map[bool]string{true: "-dark"}[pal.dark]
				os.WriteFile(filepath.Join(dir, "bar-"+c.name+mode+".png"), b.Bytes(), 0o644)
			}
		}
	}
}
