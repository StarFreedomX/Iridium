package desktop

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/kumoSleeping/iridium/internal/api"
)

// The tray's panel is whole on the display its icon is on, and not over the icon, whatever side of the
// display the taskbar is at.
func TestTrayFlyoutPos(t *testing.T) {
	bottom := mygo.Rectangle{Width: 1920, Height: 1040}
	for _, tc := range []struct {
		name string
		wa   mygo.Rectangle
		pt   mygo.Point
	}{
		{"bottom taskbar", bottom, mygo.Point{X: 1400, Y: 1060}},
		{"right edge", bottom, mygo.Point{X: 1900, Y: 1060}},
		{"tray overflow", bottom, mygo.Point{X: 1520, Y: 894}},
		{"near top", bottom, mygo.Point{X: 800, Y: 200}},
		{"top taskbar", mygo.Rectangle{Y: 40, Width: 1920, Height: 1040}, mygo.Point{X: 800, Y: 20}},
		{"left display", mygo.Rectangle{X: -1880, Y: -120, Width: 1880, Height: 1080}, mygo.Point{X: -1900, Y: 600}},
		{"small work area", mygo.Rectangle{X: 100, Y: 60, Width: 330, Height: 250}, mygo.Point{X: 400, Y: 320}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const w, h = 320, 240
			at := trayFlyoutPos(tc.pt, w, h, tc.wa)
			if at.X < tc.wa.X || at.Y < tc.wa.Y || at.X+w > tc.wa.X+tc.wa.Width || at.Y+h > tc.wa.Y+tc.wa.Height {
				t.Errorf("at %v: not whole in %v", at, tc.wa)
			}
			if tc.pt.X >= at.X && tc.pt.X < at.X+w && tc.pt.Y >= at.Y && tc.pt.Y < at.Y+h {
				t.Errorf("at %v: over the icon at %v", at, tc.pt)
			}
		})
	}
}

// What the tray's panel shows: the requests waiting, and each Iridium as it is.
func TestBuildTrayPanel(t *testing.T) {
	c := Config{
		Theme:   "light",
		Current: "https://b.example",
		Servers: []Server{
			{URL: "http://127.0.0.1:7810", Local: true},
			{URL: "https://b.example", Title: "Beta", LoggedIn: true},
			{URL: "https://c.example", Title: "Gamma", LoggedIn: false},
		},
	}
	u := &ui{
		lamps: map[string]railLamps{
			"https://b.example": {Running: true, Asks: 2, Unread: true},
		},
		side: sideState{sides: map[string]sideAt{
			"https://b.example": {
				Up: true,
				Side: api.Side{
					Requests: []api.SideRequest{{ID: "ask:s1:r1", Kind: api.NeedAsk, Name: "dev", Summary: "Run tests", Allow: "allow", Deny: "deny"}},
				},
			},
		}},
		todo: trayTodoState{n: 3},
	}
	st := u.buildTrayPanel(c)
	if !st.localOn || st.todo != 3 || len(st.requests) != 1 || st.requests[0].ID != "ask:s1:r1" {
		t.Fatalf("header/todo/requests state: localOn=%v todo=%d requests=%+v", st.localOn, st.todo, st.requests)
	}
	if len(st.servers) != 3 {
		t.Fatalf("servers count: %d", len(st.servers))
	}
	if !st.servers[0].local || st.servers[1].url != "https://b.example" || !st.servers[1].active || !st.servers[1].running || st.servers[1].asks != 2 || st.servers[2].loggedIn {
		t.Fatalf("server rows: %+v", st.servers)
	}

	c.NoServer = true
	stopped := u.buildTrayPanel(c)
	if stopped.localOn || stopped.localStatus != "已停止" {
		t.Fatalf("stopped local state: localOn=%v status=%q", stopped.localOn, stopped.localStatus)
	}
}
