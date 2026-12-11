package server

import (
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// A channel message schedules listSoon (debounced 200ms before PublishList): channel.list called
// during that window must read live instead of returning the stale published list.
func TestPublishedSessionsListSoon(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Text: "first"})

	// Settle the initial publish and clear any initial debounce timer so m.Listed() holds "first".
	l.s.listMu.Lock()
	if l.s.listTimer != nil {
		l.s.listTimer.Stop()
		l.s.listTimer = nil
	}
	l.s.listMu.Unlock()
	l.s.m.PublishList()
	l.s.m.SettleList()
	if l.s.listPending() {
		t.Fatal("listPending before new message")
	}

	// Post a new message: channelAdded triggers listSoon(), leaving listPending() true during
	// the debounce window before PublishList() runs.
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "fresh words"}, nil)
	if !l.s.listPending() {
		t.Fatal("expected listSoon timer to be pending")
	}

	var cl satori.List[satori.Channel]
	l.wantSat(200, "web", "channel.list", nil, &cl)
	i := slices.IndexFunc(cl.Data, func(c satori.Channel) bool { return c.ID == ch })
	if i < 0 || cl.Data[i].Data == nil || cl.Data[i].Data.Last == nil || cl.Data[i].Data.Last.Text != "fresh words" {
		t.Fatalf("channel.list during listSoon debounce returned stale row: %+v", cl.Data)
	}
}
