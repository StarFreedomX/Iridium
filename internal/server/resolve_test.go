package server

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// The channel list shows what was just said in a channel, a list published before it or not.
func TestChannelListShowsWhatWasJustSaid(t *testing.T) {
	t.Parallel()
	l := start(t)
	ch := l.create(200, "web", api.NewSession{Cwd: atHost(l.work), Text: "first"})
	l.s.m.PublishList()
	l.s.m.SettleList()
	l.wantSat(200, "web", "message.create", map[string]any{"channel_id": ch, "content": "fresh words"}, nil)

	var cl satori.List[satori.Channel]
	l.wantSat(200, "web", "channel.list", nil, &cl)
	i := slices.IndexFunc(cl.Data, func(c satori.Channel) bool { return c.ID == ch })
	if i < 0 || cl.Data[i].Data == nil || cl.Data[i].Data.Last == nil || cl.Data[i].Data.Last.Text != "fresh words" {
		t.Fatalf("listed right after it was said: %+v", cl.Data)
	}
}

// A channel moved out of the group shared with another Iridium is not listed to it any more, at
// once: its list is by the group a channel is in now, not when the list was last published.
func TestLinkListsChannelByItsGroupNow(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	node, room, _ := remoteRoom(t, a, b)
	link, ok := b.s.links.Of(node)
	if !ok {
		t.Fatal("no link to A")
	}
	reader := caller{Identity: b.s.webWho(b.addGuest("reader"), "reader")}
	listed := func() bool {
		t.Helper()
		raw, err := b.s.linkc.Call(t.Context(), link, b.s.linkLogin(reader, node), "channel.list", nil)
		if err != nil {
			t.Fatal(err)
		}
		var cl satori.List[satori.Channel]
		if err := json.Unmarshal(raw, &cl); err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(cl.Data, func(c satori.Channel) bool { return c.ID == room })
	}
	a.s.m.PublishList()
	a.s.m.SettleList()
	if !listed() {
		t.Fatal("the channel of the shared group is not listed to B")
	}

	other, err := a.s.st.AddWorkspace("other", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.s.st.Assign(room, other, true); err != nil {
		t.Fatal(err)
	}
	if listed() {
		t.Fatal("the channel moved to a group not shared is still listed to B")
	}
}
