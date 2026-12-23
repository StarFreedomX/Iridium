//go:build !android

package osnotice

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	busName = "org.freedesktop.Notifications"
	busPath = "/org/freedesktop/Notifications"
)

// Center is the desktop's notification server.
type Center struct {
	app    App
	press  func(id, key string)
	bus    *dbus.Conn
	markup bool // a body is markup there

	mu   sync.Mutex
	ids  map[string]uint32
	back map[uint32]string
}

// Open connects to the desktop's notifications; press is told each one pressed: key "" the
// notification itself, else its button.
func Open(app App, press func(id, key string), _ func()) (*Center, error) {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	c := &Center{app: app, press: press, bus: bus, ids: map[string]uint32{}, back: map[uint32]string{}}
	var caps []string
	err = c.server().Call(busName+".GetCapabilities", 0).Store(&caps)
	if err == nil {
		c.markup = slices.Contains(caps, "body-markup")
		err = bus.AddMatchSignal(dbus.WithMatchInterface(busName), dbus.WithMatchObjectPath(busPath))
	}
	if err != nil {
		bus.Close()
		return nil, err
	}
	told := make(chan *dbus.Signal, 64)
	bus.Signal(told)
	go c.listen(told)
	return c, nil
}

func (c *Center) server() dbus.BusObject { return c.bus.Object(busName, busPath) }

func (c *Center) listen(told chan *dbus.Signal) {
	for s := range told {
		if len(s.Body) < 2 {
			continue
		}
		n, _ := s.Body[0].(uint32)
		c.mu.Lock()
		id, ours := c.back[n]
		if ours && s.Name == busName+".NotificationClosed" {
			delete(c.back, n)
			delete(c.ids, id)
		}
		c.mu.Unlock()
		if key, _ := s.Body[1].(string); ours && s.Name == busName+".ActionInvoked" {
			if key == "default" {
				key = ""
			}
			c.press(id, key)
		}
	}
}

// Allowed: the desktop has no say in it that an app can read.
func (c *Center) Allowed() bool { return true }

// Show shows n.
func (c *Center) Show(n Notice) error {
	body := n.Body
	if n.Subtitle != "" {
		body = n.Subtitle + "\n" + body
	}
	if c.markup {
		body = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(body)
	}
	keys := []string{"default", ""}
	for _, k := range n.Keys {
		keys = append(keys, k.ID, k.Label)
	}
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant("iridium")}
	expire := int32(-1)
	if n.Stay {
		// Critical alone is kept on screen by GNOME, whatever expire says.
		hints["urgency"], expire = dbus.MakeVariant(byte(2)), 0
	}
	if p, ok := pictureOf(n.Face); ok {
		hints["image-data"] = dbus.MakeVariant(p)
	}
	c.mu.Lock()
	was := c.ids[n.ID]
	c.mu.Unlock()
	var got uint32
	if err := c.server().Call(busName+".Notify", 0, c.app.Name, was, "", n.Title, body, keys, hints, expire).Store(&got); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.back, was)
	c.ids[n.ID], c.back[got] = got, n.ID
	c.mu.Unlock()
	return nil
}

// Remove takes the notification id away.
func (c *Center) Remove(id string) error {
	c.mu.Lock()
	n, up := c.ids[id]
	delete(c.ids, id)
	delete(c.back, n)
	c.mu.Unlock()
	if !up {
		return nil
	}
	return c.server().Call(busName+".CloseNotification", 0, n).Err
}

// picture is an image as the server takes it (image-data).
type picture struct {
	Width, Height, Stride int32
	Alpha                 bool
	Bits, Channels        int32
	Data                  []byte
}

func pictureOf(face []byte) (picture, bool) {
	m, _, err := image.Decode(bytes.NewReader(face))
	if err != nil {
		return picture{}, false
	}
	b := m.Bounds()
	p := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(p, p.Bounds(), m, b.Min, draw.Src)
	return picture{int32(b.Dx()), int32(b.Dy()), int32(p.Stride), true, 8, 4, p.Pix}, true
}
