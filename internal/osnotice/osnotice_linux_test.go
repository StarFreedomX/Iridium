//go:build !android

package osnotice

import (
	"bufio"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// fakeServer is a desktop's notifications on a bus of the test's own.
type fakeServer struct {
	bus    *dbus.Conn
	shown  chan []any
	closed chan uint32
	last   uint32
}

func (f *fakeServer) GetCapabilities() ([]string, *dbus.Error) {
	return []string{"actions", "body", "body-markup"}, nil
}

func (f *fakeServer) Notify(app string, was uint32, icon, title, body string, keys []string, hints map[string]dbus.Variant, expire int32) (uint32, *dbus.Error) {
	if was == 0 {
		f.last++
		was = f.last
	}
	f.shown <- []any{title, body, keys, hints, expire, was}
	return was, nil
}

func (f *fakeServer) CloseNotification(id uint32) *dbus.Error {
	f.closed <- id
	return nil
}

func (f *fakeServer) press(t *testing.T, id uint32, key string) {
	t.Helper()
	if err := f.bus.Emit(busPath, busName+".ActionInvoked", id, key); err != nil {
		t.Fatal(err)
	}
	if err := f.bus.Emit(busPath, busName+".NotificationClosed", id, uint32(2)); err != nil {
		t.Fatal(err)
	}
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no dbus-daemon here")
	}
	cmd := exec.Command(daemon, "--session", "--nofork", "--print-address=1", "--address=unix:tmpdir="+t.TempDir())
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	lines := bufio.NewScanner(out)
	if !lines.Scan() {
		t.Fatal("dbus-daemon gave no address")
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", lines.Text())
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { bus.Close() })
	f := &fakeServer{bus: bus, shown: make(chan []any, 4), closed: make(chan uint32, 4)}
	if err := bus.Export(f, busPath, busName); err != nil {
		t.Fatal(err)
	}
	if _, err := bus.RequestName(busName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	return f
}

func got[T any](t *testing.T, what string, from chan T) (v T) {
	t.Helper()
	select {
	case v = <-from:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: nothing came", what)
	}
	return v
}

func TestLinuxNotifications(t *testing.T) {
	f := newFakeServer(t)
	pressed := make(chan [2]string, 4)
	c, err := Open(App{ID: "test", Name: "Iridium"}, func(id, key string) { pressed <- [2]string{id, key} }, nil)
	if err != nil {
		t.Fatal(err)
	}
	ask := Notice{ID: "a", Title: "修登录", Subtitle: "Kumo-2", Body: "rm <old> && ls", Stay: true, Keys: []Key{{ID: "allow", Label: "批准"}, {ID: "deny", Label: "拒绝"}}}
	if err := c.Show(ask); err != nil {
		t.Fatal(err)
	}
	n := got(t, "shown", f.shown)
	if n[0] != "修登录" || n[1] != "Kumo-2\nrm &lt;old&gt; &amp;&amp; ls" || n[4] != int32(0) {
		t.Errorf("shown as %q", n[:2])
	}
	if keys := n[2].([]string); !slices.Equal(keys, []string{"default", "", "allow", "批准", "deny", "拒绝"}) {
		t.Errorf("keys %q", keys)
	}
	if n[3].(map[string]dbus.Variant)["urgency"].Value() != byte(2) {
		t.Error("one that stays is not urgent")
	}
	// Shown again it takes its own place; then a key, and the notification itself.
	if err := c.Show(ask); err != nil {
		t.Fatal(err)
	}
	if again := got(t, "shown again", f.shown); again[5] != n[5] {
		t.Errorf("a second one, %v, beside %v", again[5], n[5])
	}
	f.press(t, 99, "allow") // another app's
	f.press(t, n[5].(uint32), "deny")
	if p := got(t, "a key", pressed); p != [2]string{"a", "deny"} {
		t.Errorf("pressed %v", p)
	}
	if err := c.Show(Notice{ID: "b", Title: "b"}); err != nil {
		t.Fatal(err)
	}
	b := got(t, "b shown", f.shown)[5].(uint32)
	f.press(t, b, "default")
	if p := got(t, "itself", pressed); p != [2]string{"b", ""} {
		t.Errorf("pressed %v", p)
	}
	if err := c.Show(Notice{ID: "c", Title: "c"}); err != nil {
		t.Fatal(err)
	}
	id := got(t, "c shown", f.shown)[5].(uint32)
	if err := c.Remove("c"); err != nil {
		t.Fatal(err)
	}
	if gone := got(t, "taken away", f.closed); gone != id {
		t.Errorf("took away %d, not %d", gone, id)
	}
}
