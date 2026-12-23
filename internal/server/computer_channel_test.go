package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
	"github.com/kumoSleeping/iridium/internal/testagent"
)

// atPC makes a channel in folder dir of the connected computer app names.
func (l *live) atPC(name, dir string) string {
	l.t.Helper()
	var made satori.Channel
	l.wantSat(http.StatusOK, "web", "channel.create", createBody(api.NewSession{Cwd: atComputer(name, dir)}), &made)
	if st, err := l.s.ss.State(made.ID); err != nil || st.Computer == "" {
		l.t.Fatalf("not a computer's channel: %v %+v", err, st)
	}
	return made.ID
}

// A channel whose folder is on a connected computer is this Iridium's: named, marked, moved and
// given a face as any other, by whoever its access lets.
func TestComputerChannel(t *testing.T) {
	t.Parallel()
	l := startWith(t, withStartedDiscover(t))
	app, _, err := l.s.gate().CreateApp("remote-pc", api.TypeComputer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.gate().SetOwner(app.ID, l.s.meID()); err != nil {
		t.Fatal(err)
	}
	group, err := l.s.m.CreateWorkspace(l.work, "local-proj", "")
	if err != nil {
		t.Fatal(err)
	}
	ch := l.atPC("remote-pc", "/work")
	agent := l.agentOf(l.create(http.StatusOK, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work)}))
	l.want(http.StatusOK, "web", "POST", "/v1/internal/channels/"+ch+"/members", api.NewMember{Session: agent}, nil)

	for _, body := range []map[string]any{
		{"channel_id": ch, "data": map[string]any{"name": "hall"}},
		{"channel_id": ch, "_data": map[string]any{"color": "red"}},
		{"channel_id": ch, "_data": map[string]any{"pinned": true}},
		{"channel_id": ch, "_data": map[string]any{"order": 5}},
		{"channel_id": ch, "_data": map[string]any{"workspace": group.ID}},
		{"channel_id": ch, "_data": map[string]any{"archived": true}},
		{"channel_id": ch, "_data": map[string]any{"archived": false}},
	} {
		l.wantSat(http.StatusOK, "web", "channel.update", body, nil)
	}
	st, err := l.s.ss.State(ch)
	if err != nil || st.Title != "hall" || !st.Pinned || st.Color != api.ColorRed || st.Workspace != group.ID || st.Computer != app.ID || st.Cwd != "/work" {
		t.Fatalf("after its changes: %v %+v", err, st)
	}

	img := testagent.TinyPNG
	l.want(http.StatusOK, "web", "PATCH", "/v1/internal/channels/"+ch, api.ChannelPatch{Name: new("lobby")}, nil)
	if got := l.s.channelName(ch); got != "lobby" {
		t.Fatalf("its name: %q", got)
	}
	l.want(http.StatusOK, "web", "PUT", "/v1/internal/channels/"+ch+"/avatar", map[string]string{"avatar": img}, nil)
	l.want(http.StatusOK, "web", "DELETE", "/v1/internal/channels/"+ch+"/avatar", nil, nil)
	l.want(http.StatusOK, "web", "PATCH", "/v1/internal/channels/"+ch+"/members/"+ident.AgentOf(l.s.self, agent), api.MemberPatch{Nick: new("pal")}, nil)
}

// One given the channel's group, and an agent working for them there, name a computer's channel
// though the computer is not shared with them; not one of another group.
func TestComputerChannelNamedByMember(t *testing.T) {
	t.Parallel()
	w := newAccessWorldAs(t, true)
	l := w.l
	if _, err := l.s.gate().SetOwner(w.pc.App.ID, l.s.meID()); err != nil {
		t.Fatal(err)
	}
	name := func(k byte, ch, name string) int {
		return w.sat(k, "channel.update", map[string]any{"channel_id": ch, "data": map[string]any{"name": name}}, nil)
	}
	in := func(group int64) string {
		var made satori.Channel
		l.wantSat(http.StatusOK, "socket", "channel.create", createBody(api.NewSession{Cwd: atComputer("pc", "/work")}), &made)
		if err := l.s.st.Assign(made.ID, group, true); err != nil {
			t.Fatal(err)
		}
		return made.ID
	}
	mine, other := in(w.groupA), in(w.groupB)
	l.want(http.StatusOK, "socket", "POST", "/v1/internal/channels/"+mine+"/members", api.NewMember{Session: w.helperA}, nil)
	for _, k := range []byte{'G', 'A'} {
		if code := name(k, mine, "by "+string(k)); code != http.StatusOK {
			t.Errorf("%c names it: %d", k, code)
		}
		if got := l.s.channelName(mine); got != "by "+string(k) {
			t.Errorf("%c named it: %q", k, got)
		}
		if code := name(k, other, "no"); code < 400 {
			t.Errorf("%c names one of another group: %d", k, code)
		}
	}
}

// A group bound to a folder on a connected computer is this Iridium's too.
func TestComputerGroup(t *testing.T) {
	t.Parallel()
	l := startWith(t, withStartedDiscover(t))
	app, _, err := l.s.gate().CreateApp("remote-pc", api.TypeComputer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.gate().SetOwner(app.ID, l.s.meID()); err != nil {
		t.Fatal(err)
	}
	root := place.Key(place.Place{App: app.ID, Path: "/work"})
	group, err := l.s.m.CreateWorkspace(root, "remote-proj", "")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := l.s.m.CreateWorkspace(l.work, "local-proj", "")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/v1/internal/guilds/%d", group.ID)
	for _, p := range []api.GuildPatch{{Name: new("renamed")}, {Color: new(api.ColorGreen)}, {Parent: &parent.ID}, {Position: new(0)}} {
		l.want(http.StatusOK, "web", "PATCH", path, p, nil)
	}
	var ws store.Workspace
	if ws, err = l.s.st.Workspace(group.ID); err != nil || ws.Name != "renamed" || ws.Color != string(api.ColorGreen) || ws.Parent != parent.ID || ws.Path != root {
		t.Fatalf("after its changes: %v %+v", err, ws)
	}
	img := testagent.TinyPNG
	l.want(http.StatusOK, "web", "PUT", path+"/avatar", map[string]string{"avatar": img}, nil)
	l.want(http.StatusOK, "web", "DELETE", path+"/avatar", nil, nil)
	l.atPC("remote-pc", "/work/sub")
	for _, data := range []map[string]any{{"pinned": true}, {"order": 1}} {
		l.wantSat(http.StatusOK, "web", "channel.update", map[string]any{"channel_id": satori.FolderPrefix + root + "/sub", "_data": data}, nil)
	}
}
