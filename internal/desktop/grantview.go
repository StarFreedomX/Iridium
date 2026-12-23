package desktop

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo/transfer"
	mui "github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"github.com/kumoSleeping/iridium/internal/macright"
)

// grantView is what the grant bar (grant_darwin.go) shows: Iridium's icon, dragged into the list
// over it (notifications: a switch is turned on there), and the steps, the page shown being at's.
type grantView struct {
	files    transfer.Data
	icon     *mui.Bitmap
	preview  image.Image
	pal      railPalette
	steps    []macright.Key
	at       macright.Key
	has      map[macright.Key]bool
	failed   bool // dropped, and still not had
	dragging bool

	name    func(macright.Key) string
	press   func(macright.Key) // a step's
	drop    func()             // the icon let go over something that took it
	changed func()
	close   func()
}

// left are the steps not given yet.
func (g *grantView) left() []macright.Key {
	var out []macright.Key
	for _, k := range g.steps {
		if !g.has[k] {
			out = append(out, k)
		}
	}
	return out
}

func scaleIcon(src image.Image, size int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// grantIcon is the icon's whole side: 64 of it is drawn, the rest a Mac icon's margin.
const grantIcon = 80

func (g *grantView) draw(c *mui.Context) {
	p := g.pal
	c.SetTheme(p.theme())
	left := g.left()
	had := g.has[g.at]

	root := mui.Row(c).Fill().Background(p.paper).Padding(0, 14, 0, 10).AlignItems(mui.Center).TextColor(p.ink)
	if root.Shortcut(0, mui.KeyEscape) || root.Shortcut(mui.Super, mui.KeyW) {
		g.close()
	}
	root.Children(func() {
		g.drawTile(c, p, had)
		g.drawTrail(c, p, had)
		mui.Column(c).Grow(1).Gap(8).Margin(0, 0, 0, 10).Children(func() {
			title, col := say("将 Iridium 拖入上方列表"), p.ink
			if g.at == noticeRight {
				title = say("打开“允许通知”")
			}
			switch {
			case len(left) == 0:
				title = say("授权完成")
			case had:
				title = say("已授权")
			case g.failed:
				title, col = say("未生效，请再拖入一次"), p.err
			}
			mui.Text(c, title).Margin(0, 0, 0, 9).FontSize(15).Bold().TextColor(col).SingleLine()
			mui.Row(c).Gap(2).Children(func() {
				for _, k := range g.steps {
					g.drawStep(c.Key(string(k)), p, k)
				}
			})
		})
		x := mui.ButtonBase(c.Key("close")).Size(28, 28).Radius(9).Center().Label(say("关闭")).Cursor(mui.CursorPointer).
			Absolute().Right(12).Top(12)
		col := p.ink3
		if x.Hovered() {
			railPickedSurface(x, p)
			col = p.ink
		}
		x.Children(func() { mui.Icon(c, iconGrantClose).Size(15, 15).TextColor(col) })
		if x.Clicked() {
			g.close()
		}
	})
}

var iconGrantClose = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6 6 18"/></svg>`))

// drawTile is Iridium.app itself, to be dragged where it is; given, its check.
func (g *grantView) drawTile(c *mui.Context, p railPalette, had bool) {
	tile := mui.Column(c.Key("tile")).Size(grantIcon, grantIcon).AlignItems(mui.Center).Justify(mui.Center)
	if !had && g.at != noticeRight {
		tile.Cursor(mui.CursorGrab)
		lift := float32(0)
		if tile.Hovered() && !g.dragging {
			lift = 1
		}
		if l := tile.Spring("lift", lift); l > 0.001 {
			tile.Translate(0, -2.5*l)
		}
		if g.dragging {
			tile.Opacity(0.42)
		}
		tile.DragDataFrom(func() transfer.Data {
			g.dragging, g.failed = true, false
			g.changed()
			return g.files
		}, transfer.DragOptions{
			Operations: transfer.Copy, Preview: g.preview, Hotspot: image.Pt(grantIcon/2, grantIcon/2),
			Done: func(res transfer.Result) {
				g.dragging = false
				g.changed()
				if !res.Canceled {
					g.drop()
				}
			},
		})
	}
	tile.Children(func() {
		mui.Image(c, g.icon).Size(grantIcon, grantIcon)
		if had {
			mui.Column(c).Absolute().Right(3).Bottom(3).Size(26, 26).Radius(13).Background(p.paper).
				AlignItems(mui.Center).Justify(mui.Center).Children(func() {
				mui.Column(c).Size(21, 21).Radius(10.5).Background(p.plus).AlignItems(mui.Center).Justify(mui.Center).Children(func() {
					mui.Icon(c, iconTrayCheck).Size(12, 12).TextColor(mui.Hex("#ffffff"))
				})
			})
		}
	})
}

// drawTrail glides up to the list.
func (g *grantView) drawTrail(c *mui.Context, p railPalette, had bool) {
	trail := mui.Box(c.Key("trail")).Size(14, 56).Margin(0, 0, 0, 4)
	if had {
		return
	}
	phase := trail.Loop("glide", 1800*time.Millisecond, mui.Linear)
	trail.Draw(func(pt *mui.Painter, r mui.Rect) {
		wave := func(pos float32) mui.Color {
			d := float32(math.Mod(float64(pos-phase+2), 1))
			if d > 0.5 {
				d = 1 - d
			}
			return p.ink.Alpha(0.16 + 0.5*float32(math.Exp(-float64(d*d)*18)))
		}
		x := r.X + r.W/2
		for i, y := range []float32{48, 38, 28} {
			pt.Fill(mui.Rect{X: x - 1.7, Y: r.Y + y - 1.7, W: 3.4, H: 3.4}, wave(float32(i)*0.12), 1.7)
		}
		var tip mui.Path
		tip.MoveTo(x-4.5, r.Y+15.5).LineTo(x, r.Y+11).LineTo(x+4.5, r.Y+15.5)
		pt.StrokePath(&tip, 1.7, wave(0.4))
	})
}

// drawStep is right k's chip: its lamp or check, lifted while its page is shown; pressed, its page.
func (g *grantView) drawStep(c *mui.Context, p railPalette, k macright.Key) {
	name := g.name(k)
	b := mui.ButtonBase(c).Height(28).Padding(0, 10, 0, 9).Gap(7).Radius(9).Center().Label(name).Cursor(mui.CursorPointer)
	col := p.ink3
	if g.at == k {
		railPickedSurface(b, p)
		col = p.ink
	} else if b.Hovered() {
		col = p.ink2
	}
	b.Children(func() {
		if g.has[k] {
			mui.Icon(c, iconTrayCheck).Size(13, 13).TextColor(p.plus)
		} else {
			mui.Box(c).Size(6, 6).Radius(3).Background(p.warn)
		}
		mui.Text(c, name).FontSize(12.5).TextColor(col).NoWrap()
	})
	if b.Clicked() {
		g.press(k)
	}
}
