package desktop

import (
	"bytes"
	"testing"
)

// trayItem is the tray's item as apply's changes leave it.
type trayItem struct {
	trayTodoState
	icon  []byte
	title string
}

func newTrayItem(t *testing.T) *trayItem {
	t.Helper()
	icon, err := assets.ReadFile("assets/tray.png")
	if err != nil {
		t.Fatal(err)
	}
	return &trayItem{trayTodoState: trayTodoState{base: icon}, icon: icon}
}

// count has n things waiting: the text beside the icon, and whether the icon is marked.
func (i *trayItem) count(n int, mac bool) (title string, marked bool) {
	set, icon, _ := i.apply(n, mac, false)
	if set != nil {
		i.title = *set
	}
	if icon != nil {
		i.icon = icon
	}
	return i.title, !bytes.Equal(i.icon, i.base)
}

// What waits is counted beside a Mac's menu bar icon, marks the icon elsewhere, and leaves nothing
// once it is gone.
func TestTrayCount(t *testing.T) {
	mac, other := newTrayItem(t), newTrayItem(t)
	for _, x := range []struct {
		n     int
		title string
	}{{0, ""}, {3, " 3"}, {3, " 3"}, {100, " 99+"}, {120, " 99+"}, {5, " 5"}, {0, ""}} {
		if title, marked := mac.count(x.n, true); title != x.title || marked {
			t.Errorf("a Mac, %d: %q, marked %v", x.n, title, marked)
		}
		if title, marked := other.count(x.n, false); title != "" || marked != (x.n > 0) {
			t.Errorf("elsewhere, %d: %q, marked %v", x.n, title, marked)
		}
	}
}

// The menu bar's badge set another way with things waiting: nothing is left of the way before.
func TestMenuBarBadgeChanges(t *testing.T) {
	i := newTrayItem(t)
	for _, x := range []struct {
		badge  string
		n      int
		title  string
		marked bool
	}{{"", 2, " 2", false}, {"dot", 2, "", true}, {"off", 2, "", false}, {"dot", 1, "", true}, {"", 1, " 1", false}, {"dot", 1, "", true}, {"dot", 0, "", false}} {
		i.badge = x.badge
		if title, marked := i.count(x.n, true); title != x.title || marked != x.marked {
			t.Errorf("badge %q, %d: %q, marked %v", x.badge, x.n, title, marked)
		}
	}
}
