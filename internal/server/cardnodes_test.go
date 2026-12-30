package server

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"net/url"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/store"
)

func TestCrossNodeCards(t *testing.T) {
	t.Parallel()
	entry, runtime, library := start(t), start(t), start(t)
	model := pairBothNamed(t, runtime, entry, "Entry", "Runtime")
	source := pairBothNamed(t, library, entry, "Entry", "Library")
	var tpl api.Template
	var picture, follow api.Appearance
	library.want(200, "web", "POST", "/v1/internal/templates", api.NewTemplate{Name: "Reviewer", Persona: "Check the draft", Avatar: "📚"}, &tpl)
	library.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "Cake", Avatar: makeTestPNG(t, 600, 600, color.RGBA{G: 155, A: 255})}, &picture)
	runtime.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "Cake", Avatar: "🧁"}, &follow)
	ch := entry.create(200, "web", api.NewSession{Cwd: atHost(entry.work)})
	path := "/v1/internal/channels/" + ch + "/members"
	var ms api.ChannelMembers
	add := func(nick, face, node string) string {
		t.Helper()
		entry.want(200, "web", "POST", path, api.NewMember{Agent: api.AgentClaude, Nick: nick, Node: model, Template: tpl.ID, TemplateNode: source, Appearance: face, AppearanceNode: node}, &ms)
		for _, m := range ms.Members {
			if m.Name == nick || m.Shown == nick {
				return m.Session
			}
		}
		t.Fatalf("missing %s: %+v", nick, ms.Members)
		return ""
	}
	// The model provider has no link to the library.
	sid := add("Rui", "", "")
	if p := runtime.s.st.Profile(store.ChannelProfileKey(sid)); p.Avatar != "📚" || p.FaceTemplate != "" {
		t.Fatalf("template snapshot: %+v", p)
	}
	// A cleared appearance on the channel host must not hide a remote template.
	var empty api.Appearance
	entry.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "Empty", Avatar: "🐱"}, &empty)
	entry.want(200, "web", "PATCH", "/v1/internal/appearances/"+empty.ID, api.AppearancePatch{Avatar: new("")}, nil)
	sid = add("Rin", empty.ID, "")
	if got, err := runtime.s.ss.Card(t.Context(), sid); err != nil || got.FaceGlyph != "📚" {
		t.Fatalf("template under cleared appearance: glyph %q, error %v", got.FaceGlyph, err)
	}

	sid = add("Mio", picture.ID, source)
	p := runtime.s.st.Profile(store.ChannelProfileKey(sid))
	if p.Role != "Reviewer" || p.Persona != tpl.Persona || p.FaceAppearance != "" {
		t.Fatalf("copied profile: %+v", p)
	}
	_, large, _, ok, err := runtime.s.st.AvatarPair(store.ChannelProfileKey(sid))
	if err != nil || !ok || len(large) == 0 {
		t.Fatalf("missing large picture: %v", err)
	}
	// A glyph crosses nodes as a glyph, not an SVG upload.
	entry.want(200, "web", "POST", path, api.NewMember{Agent: api.AgentClaude, Nick: "Aki", Appearance: follow.ID, AppearanceNode: entry.s.nodeName(model)}, &ms)
	var glyph string
	for _, m := range ms.Members {
		if m.Name == "Aki" || m.Shown == "Aki" {
			glyph = entry.s.st.Profile(store.ChannelProfileKey(m.Session)).Avatar
		}
	}
	if glyph != "🧁" {
		t.Fatalf("copied glyph: %q", glyph)
	}
	sid = add("Sora", follow.ID, model)
	if p := runtime.s.st.Profile(store.ChannelProfileKey(sid)); p.FaceAppearance != follow.ID || p.Avatar != "" {
		t.Fatalf("lost follow: %+v", p)
	}
	runtime.want(200, "web", "PATCH", "/v1/internal/appearances/"+follow.ID, api.AppearancePatch{Avatar: new("🎂")}, nil)
	var profile api.MemberCard
	runtime.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(runtime.s.self+"/agent:"+sid), nil, &profile)
	card, err := runtime.s.ss.Card(t.Context(), sid)
	if err != nil || card.FaceGlyph != "🎂" {
		t.Fatalf("followed face: %+v %v", card, err)
	}
	if profile.Face == nil || profile.Face.From != api.FaceFromAppearance || profile.Face.Appearance != follow.ID {
		t.Fatal(profile.Face)
	}
}

func TestCardsInSharedChannel(t *testing.T) {
	t.Parallel()
	entry, host, peer := start(t), start(t), start(t)
	node, ch, _ := remoteRoom(t, host, entry)
	other := pairBothNamed(t, peer, host, "Channel", "Library")
	var tpl, local api.Template
	peer.want(200, "web", "POST", "/v1/internal/templates", api.NewTemplate{Name: "Local", Persona: "Run here", Avatar: "🎨"}, &local)
	var face api.Appearance
	entry.want(200, "web", "POST", "/v1/internal/templates", api.NewTemplate{Name: "Writer", Persona: "Draft", Avatar: "📚"}, &tpl)
	entry.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "Cupcake", Avatar: "🧁"}, &face)
	remote := node + "/" + ch
	path := "/v1/internal/channels/" + url.PathEscape(remote) + "/members"
	var ms api.ChannelMembers
	entry.want(200, "web", "POST", path, api.NewMember{Agent: api.AgentClaude, Template: tpl.ID, Appearance: face.ID, Nick: "Kai"}, &ms)
	if p := host.s.st.Profile(store.ChannelProfileKey(host.agentOf(ch))); p.Persona != "Draft" || p.Avatar != "🧁" {
		t.Fatalf("entry cards: %+v", p)
	}
	peer.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "Cat", Avatar: makeTestPNG(t, 600, 600, color.RGBA{R: 168, A: 255})}, &face)
	msg := func(code int, id string) {
		t.Helper()
		entry.wantSat(code, "web", "message.create", map[string]any{"channel_id": remote, "content": "hello", "_data": map[string]any{"members": map[string]any{"agents": []any{map[string]any{"agent": "claude", "nick": "Mina", "template": id, "appearance": face.ID, "appearanceNode": node + "/" + other, "on": []api.Trigger{}}}}}}, nil)
	}
	end := host.s.ch.End(ch)
	msg(404, "missing")
	if host.s.ch.End(ch) != end {
		t.Fatal("a failed card lookup wrote a message")
	}
	msg(200, tpl.ID)
	entry.want(200, "web", "POST", path, api.NewMember{Agent: api.AgentClaude, Node: other, Template: local.ID, TemplateNode: node + "/" + other, Appearance: face.ID, AppearanceNode: node + "/" + other, Nick: "Ren"}, &ms)
	found := false
	for _, m := range ms.Members {
		if m.Name == "Ren" || m.Shown == "Ren" {
			found = true
			if p := peer.s.st.Profile(store.ChannelProfileKey(m.Session)); p.FaceAppearance != face.ID || p.FaceTemplate != local.ID {
				t.Fatalf("same peer appearance: %+v", p)
			}
		}
	}
	if !found {
		t.Fatal("missing remote model")
	}
	entry.want(200, "web", "GET", path, nil, &ms)
	for _, m := range ms.Members {
		if m.Name != "Mina" && m.Shown != "Mina" {
			continue
		}
		p := host.s.st.Profile(store.ChannelProfileKey(m.Session))
		_, large, _, ok, err := host.s.st.AvatarPair(store.ChannelProfileKey(m.Session))
		if p.Persona != "Draft" || len(m.On) != 0 || err != nil || !ok || len(large) == 0 {
			t.Fatalf("second hop: %+v %+v %v", p, m, err)
		}
		return
	}
	t.Fatal("missing agent", ms.Members)
}

// A single hand can exceed the ordinary message limit once the entry node
// replaces appearance IDs with full-size PNGs for the channel host.
func TestLinkedHandPortraits(t *testing.T) {
	t.Parallel()
	entry, host := start(t), start(t)
	node, ch, _ := remoteRoom(t, host, entry)
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	// An incompressible foreground and transparent background.
	_, _ = rand.New(rand.NewSource(42)).Read(img.Pix[:img.Stride*206])
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	var face api.Appearance
	entry.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "Cloud", Avatar: "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, &face)
	var hand api.ChannelSetup
	for _, name := range []string{"Mio", "Sora", "Kaze", "Rin"} {
		hand.Agents = append(hand.Agents, api.NewMember{Agent: api.AgentClaude, Nick: name, Appearance: face.ID})
	}
	entry.wantSat(200, "web", "message.create", map[string]any{
		"channel_id": node + "/" + ch, "content": "hello", "_data": map[string]any{"members": hand},
	}, nil)
	ids := host.memberIDs(ch)
	if len(ids) != len(hand.Agents) {
		t.Fatalf("agents: %v", ids)
	}
	for _, id := range ids {
		_, large, _, ok, err := host.s.st.AvatarPair(store.ChannelProfileKey(id))
		if err != nil || !ok {
			t.Fatalf("portrait for %s: %v", id, err)
		}
		got, err := png.Decode(bytes.NewReader(large))
		if err != nil || got.Bounds() != img.Bounds() {
			t.Fatalf("large PNG for %s: %v", id, err)
		}
		if _, _, _, a := got.At(0, 500).RGBA(); a != 0 {
			t.Fatalf("lost transparency for %s", id)
		}
	}
}
