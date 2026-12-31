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
	invite := func(nick string, member api.NewMember) string {
		t.Helper()
		member.Agent, member.Nick, member.Node = api.AgentClaude, nick, model
		entry.want(200, "web", "POST", path, member, &ms)
		for _, m := range ms.Members {
			if m.Name == nick || m.Shown == nick {
				return m.Session
			}
		}
		t.Fatalf("missing %s: %+v", nick, ms.Members)
		return ""
	}
	add := func(nick, face, node string) string {
		t.Helper()
		return invite(nick, api.NewMember{Template: tpl.ID, TemplateNode: source, Appearance: face, AppearanceNode: node})
	}
	// Both a third-party library and the channel host send snapshots. A later
	// appearance can cover either snapshot, and clearing a layer reveals the next.
	checkSnapshot := func(id, glyph string) {
		t.Helper()
		member := "/v1/internal/members/" + url.PathEscape(runtime.s.self+"/agent:"+id)
		check := func(from api.FaceFrom, want string) {
			t.Helper()
			card, err := runtime.s.ss.Card(t.Context(), id)
			if err != nil || card.FaceInfo == nil || card.FaceInfo.From != from || card.FaceInfo.Template != "" || card.FaceGlyph != want {
				t.Fatalf("want %s %q, got %+v %q (%v)", from, want, card.FaceInfo, card.FaceGlyph, err)
			}
		}
		patch := func(p api.ProfilePatch) {
			t.Helper()
			runtime.want(200, "web", "PATCH", member, p, nil)
		}
		check(api.FaceFromTemplate, glyph)
		patch(api.ProfilePatch{Appearance: &follow.ID})
		check(api.FaceFromAppearance, "🧁")
		patch(api.ProfilePatch{Avatar: new("🌟")})
		check(api.FaceFromOwn, "🌟")
		patch(api.ProfilePatch{Avatar: new("")})
		check(api.FaceFromAppearance, "🧁")
		patch(api.ProfilePatch{Appearance: new("")})
		check(api.FaceFromTemplate, glyph)
		if glyph == "" {
			img, _, err := runtime.s.ss.Face(t.Context(), id, "large")
			cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(img))
			if err != nil || decodeErr != nil || cfg.Width != 512 || cfg.Height != 512 {
				t.Fatalf("restored template image: %dx%d, %v %v", cfg.Width, cfg.Height, err, decodeErr)
			}
		}
		patch(api.ProfilePatch{Template: new("")})
		check(api.FaceFromNone, "")
	}
	checkSnapshot(add("Rui", "", ""), "📚")
	var hostTemplate api.Template
	entry.want(200, "web", "POST", "/v1/internal/templates", api.NewTemplate{Name: "Writer", Persona: "Draft", Avatar: makeTestPNG(t, 600, 600, color.RGBA{B: 200, A: 255})}, &hostTemplate)
	sid := invite("Yui", api.NewMember{Template: hostTemplate.ID})
	entry.want(200, "web", "PATCH", "/v1/internal/templates/"+hostTemplate.ID, api.TemplatePatch{Avatar: new("✏️")}, nil)
	checkSnapshot(sid, "")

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
	runtime.want(200, "web", "PATCH", "/v1/internal/members/"+url.PathEscape(runtime.s.self+"/agent:"+sid), api.ProfilePatch{Appearance: new("")}, nil)
	if card, err := runtime.s.ss.Card(t.Context(), sid); err != nil || card.FaceGlyph != "📚" {
		t.Fatalf("template covered at invitation: %q, %v", card.FaceGlyph, err)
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
// replaces card IDs with full-size PNGs for the channel host.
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
	portrait := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	var tpl api.Template
	entry.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "Cloud", Avatar: portrait}, &face)
	entry.want(200, "web", "POST", "/v1/internal/templates", api.NewTemplate{Name: "Writer", Persona: "Draft", Avatar: portrait}, &tpl)
	// The entry expands both pictures for one invitation, taking it over 1 MiB.
	// The copied appearance covers the template until the agent's own face is cleared.
	path := "/v1/internal/channels/" + url.PathEscape(node+"/"+ch) + "/members"
	entry.want(200, "web", "POST", path, api.NewMember{Agent: api.AgentClaude, Nick: "Yui", Template: tpl.ID, Appearance: face.ID}, nil)
	id := host.agentOf(ch)
	checkFace := func(want api.FaceFrom) {
		t.Helper()
		card, err := host.s.ss.Card(t.Context(), id)
		if err != nil || card.FaceInfo == nil || card.FaceInfo.From != want {
			t.Fatalf("want %s, got %+v (%v)", want, card.FaceInfo, err)
		}
	}
	checkFace(api.FaceFromOwn)
	host.want(200, "web", "PATCH", "/v1/internal/members/"+url.PathEscape(host.s.self+"/agent:"+id), api.ProfilePatch{Avatar: new("")}, nil)
	checkFace(api.FaceFromTemplate)

	var hand api.ChannelSetup
	for i, name := range []string{"Mio", "Sora", "Kaze", "Rin"} {
		m := api.NewMember{Agent: api.AgentClaude, Nick: name}
		if i%2 == 0 {
			m.Appearance = face.ID
		} else {
			m.Template = tpl.ID
		}
		hand.Agents = append(hand.Agents, m)
	}
	entry.wantSat(200, "web", "message.create", map[string]any{
		"channel_id": node + "/" + ch, "content": "hello", "_data": map[string]any{"members": hand},
	}, nil)
	ids := host.memberIDs(ch)
	if len(ids) != len(hand.Agents)+1 {
		t.Fatalf("agents: %v", ids)
	}
	for _, id := range ids {
		large, _, err := host.s.ss.Face(t.Context(), id, "large")
		if err != nil {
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
