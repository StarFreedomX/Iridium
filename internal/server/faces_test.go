package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	_ "image/jpeg"
	pngpkg "image/png"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/store"
)

// A face asked for under its own version (the state "faces") is kept for good; under none or
// another, asked again each time. Another picture is another version; the faces of the channels
// a login does not see are not in its state.
func TestFacesKeptForGood(t *testing.T) {
	t.Parallel()
	l := start(t)
	a := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Cwd: atHost(l.work), Text: "first"})
	l.waitReply("web", a, "ok: first")
	picture := func(c uint8) string {
		var b bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		img.Set(0, 0, color.RGBA{c, 0, 0, 255})
		_ = pngpkg.Encode(&b, img)
		return base64.StdEncoding.EncodeToString(b.Bytes())
	}
	faces := func() map[string]string {
		var m map[string]string
		_ = json.Unmarshal(l.s.hub.Get(facesKey), &m)
		return m
	}
	// The version of a's face once the state has it, other than was.
	versionOf := func(key, was string) string {
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if v := faces()[key]; v != "" && v != was {
				return v
			}
			if time.Now().After(deadline) {
				t.Fatalf("no new version of %s in the state: %v", key, faces())
			}
		}
	}
	cache := func(q string) string {
		req, _ := http.NewRequest("GET", l.base+"/v1/internal/channels/"+a+"/avatar"+q, nil)
		resp, err := l.web.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("avatar%s: %d", q, resp.StatusCode)
		}
		return resp.Header.Get("Cache-Control")
	}
	const forGood, again = "private, max-age=31536000, immutable", "private, no-cache"

	l.want(200, "web", "PUT", "/v1/internal/channels/"+a+"/avatar", map[string]string{"avatar": picture(1)}, nil)
	v := versionOf(a, "")
	if got := cache("?v=" + v); got != forGood {
		t.Errorf("under its version: %q", got)
	}
	if got := cache("?of=channel&v=" + faces()["c:"+a]); got != forGood {
		t.Errorf("as a channel, under its version: %q", got)
	}
	if got := cache(""); got != again {
		t.Errorf("under none: %q", got)
	}
	if got := cache("?v=7"); got != again {
		t.Errorf("under the count: %q", got)
	}

	l.want(200, "web", "PUT", "/v1/internal/channels/"+a+"/avatar", map[string]string{"avatar": picture(2)}, nil)
	v2 := versionOf(a, v)
	if got := cache("?v=" + v); got != again {
		t.Errorf("under the version before: %q", got)
	}
	if got := cache("?v=" + v2); got != forGood {
		t.Errorf("under the new version: %q", got)
	}

	// A guest given no channel sees none of the faces.
	u1 := caller{Identity: l.s.webWho(l.addGuest("u1"), "")}
	if got := string(l.s.streamFilter(u1)(facesKey, l.s.hub.Get(facesKey))); got != "{}" {
		t.Errorf("a login that sees nothing: %s", got)
	}
	// One in a channel sees its face alone, though another was made since the list was built.
	u2 := l.addGuest("u2")
	l.nameLogin(a, u2)
	c := l.create(200, "web", api.NewSession{Cwd: atHost(l.work)})
	var mine map[string]string
	_ = json.Unmarshal(l.s.facesFor(caller{Identity: l.s.webWho(u2, "")}, []byte(`{"`+a+`":"1","c:`+a+`":"1","`+c+`":"2","c:`+c+`":"2"}`)), &mine)
	if len(mine) != 2 || mine[a] != "1" || mine["c:"+a] != "1" {
		t.Errorf("a login in one channel sees the faces %v", mine)
	}
	if got := string(l.s.streamFilter(caller{Identity: localIdentity})(facesKey, l.s.hub.Get(facesKey))); got == "{}" {
		t.Errorf("the host sees no faces")
	}
}

func makeTestPNG(t *testing.T, w, h int, c color.RGBA) string {
	t.Helper()
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	if err := pngpkg.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func avatarDims(t *testing.T, l *live, path string) (int, int) {
	t.Helper()
	req, _ := http.NewRequest("GET", l.base+path, nil)
	resp, err := l.web.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %d", path, resp.StatusCode)
	}
	img, _, err := image.Decode(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	return b.Dx(), b.Dy()
}

func TestTemplateDefaultAvatar(t *testing.T) {
	t.Parallel()
	l := start(t)
	const templates = "/v1/internal/templates"
	const appearances = "/v1/internal/appearances"
	var tpl api.Template
	var a api.Appearance
	l.want(200, "web", "POST", templates, api.NewTemplate{Name: "Writer", Persona: "Write", Avatar: makeTestPNG(t, 650, 650, color.RGBA{R: 155, A: 255})}, &tpl)
	if w, h := avatarDims(t, l, tpl.Avatar+"&size=large"); w != 512 || h != 512 {
		t.Fatalf("large template avatar %dx%d", w, h)
	}
	id := l.agentOf(l.create(200, "web", api.NewSession{Agent: "claude", Cwd: atHost(l.work), Template: tpl.ID}))
	path := "/v1/internal/members/" + url.PathEscape(ident.AgentOf(l.s.self, id))
	check := func(from api.FaceFrom, template, appearance string) {
		t.Helper()
		var card api.MemberCard
		l.want(200, "web", "GET", path, nil, &card)
		if card.Face == nil || card.Face.From != from || card.Face.Template != template || card.Face.Appearance != appearance {
			t.Fatalf("got %+v, want %s (%s,%s)", card.Face, from, template, appearance)
		}
	}
	check(api.FaceFromTemplate, tpl.ID, "")
	l.want(200, "web", "POST", appearances, api.NewAppearance{Session: id}, &a)
	if w, h := avatarDims(t, l, a.Avatar+"&size=large"); w != 512 || h != 512 {
		t.Fatalf("saved avatar %dx%d", w, h)
	}
	l.want(200, "web", "PATCH", path, api.ProfilePatch{Appearance: &a.ID, Avatar: new("🎵")}, nil)
	check(api.FaceFromOwn, tpl.ID, a.ID)
	var own api.Template
	l.want(200, "web", "POST", templates, api.NewTemplate{Session: id}, &own)
	if l.s.st.Profile(store.TemplateProfileKey(own.ID)).Avatar != "🎵" {
		t.Fatal("missing own portrait")
	}
	l.want(200, "web", "PATCH", path, api.ProfilePatch{Avatar: new("")}, nil)
	check(api.FaceFromAppearance, tpl.ID, a.ID)
	var saved api.Template
	l.want(200, "web", "POST", templates, api.NewTemplate{Session: id}, &saved)
	if saved.Avatar != "" {
		t.Fatal("an appearance leaked into a template")
	}
	l.want(200, "web", "POST", templates, api.NewTemplate{Session: id, Over: own.ID}, nil)
	if l.s.st.Profile(store.TemplateProfileKey(own.ID)).Avatar != "🎵" {
		t.Fatal("overwritten template lost its own portrait")
	}

	l.want(200, "web", "PATCH", templates+"/"+tpl.ID, api.TemplatePatch{Avatar: new("🎨")}, nil)
	l.want(200, "web", "DELETE", appearances+"/"+a.ID, nil, nil)
	check(api.FaceFromTemplate, tpl.ID, "")
	l.want(200, "web", "POST", templates, api.NewTemplate{Session: id}, &saved)
	if l.s.st.Profile(store.TemplateProfileKey(saved.ID)).Avatar != "🎨" {
		t.Fatal("template glyph not copied")
	}
	l.want(200, "web", "PATCH", templates+"/"+tpl.ID, api.TemplatePatch{Avatar: new("")}, nil)
	check(api.FaceFromNone, tpl.ID, "")
	l.want(200, "web", "PATCH", path, api.ProfilePatch{Template: &saved.ID}, nil)
	check(api.FaceFromTemplate, saved.ID, "")
	l.want(200, "web", "DELETE", templates+"/"+saved.ID, nil, nil)
	check(api.FaceFromNone, "", "")
	if l.s.st.Profile(store.TemplateProfileKey(saved.ID)).Avatar != "" || l.s.selfText(id).Persona != "Write" {
		t.Fatal("deleting the template must remove its face and keep the session prompt")
	}
}

func TestAgentAvatarLayersAndCards(t *testing.T) {
	t.Parallel()
	l := start(t)
	model := "fake-model"
	picOwn := makeTestPNG(t, 600, 600, color.RGBA{220, 40, 40, 255})
	picRole := makeTestPNG(t, 600, 600, color.RGBA{40, 180, 40, 255})
	picRole2 := makeTestPNG(t, 600, 600, color.RGBA{180, 180, 40, 255})
	picModel := makeTestPNG(t, 600, 600, color.RGBA{40, 80, 220, 255})

	var role1, role2 api.Appearance
	l.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "R1", Avatar: picRole}, &role1)
	l.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Name: "R2", Avatar: picRole2}, &role2)

	// Set model default avatar and verify 128px and 512px responses.
	l.want(200, "web", "PUT", "/v1/internal/agents/claude/avatar?model="+url.QueryEscape(model), map[string]string{"avatar": picModel}, nil)
	if w, h := avatarDims(t, l, "/v1/internal/agents/claude/avatar?model="+url.QueryEscape(model)); w != 128 || h != 128 {
		t.Fatalf("model small avatar = %dx%d, want 128x128", w, h)
	}
	if w, h := avatarDims(t, l, "/v1/internal/agents/claude/avatar?model="+url.QueryEscape(model)+"&size=large"); w != 512 || h != 512 {
		t.Fatalf("model large avatar = %dx%d, want 512x512", w, h)
	}
	l.want(400, "web", "PUT", "/v1/internal/agents/claude/avatar?model=default", map[string]string{"avatar": picModel}, nil)

	agentOf := func(ch string) string {
		ms, err := l.s.ch.Named(ch)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ms {
			if m.Agent() {
				return m.Session
			}
		}
		t.Fatalf("no agent in channel %s", ch)
		return ""
	}
	// Agent started bare uses model default.
	bareCh := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Model: model, Cwd: atHost(l.work), Text: "hi"})
	l.waitReply("web", bareCh, "ok: hi")
	bare := agentOf(bareCh)
	var card api.MemberCard
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, bare)), nil, &card)
	if card.Face == nil || card.Face.From != "model" || card.Face.Appearance != "" || card.Face.Model != model {
		t.Fatalf("bare face = %+v, want from=model role=\"\" model=%s", card.Face, model)
	}

	_, origRoleVer, _, _ := l.s.st.Avatar(store.AppearanceProfileKey(role1.ID))
	// A model default is a fallback, never copied into the appearance library.
	l.want(400, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Session: bare}, nil)

	// Agent started with role1 follows role1 (face_appearance set, no own avatar copied).
	sessCh := l.create(200, "web", api.NewSession{Agent: api.AgentClaude, Model: model, Appearance: role1.ID, Cwd: atHost(l.work), Text: "hi"})
	l.waitReply("web", sessCh, "ok: hi")
	sess := agentOf(sessCh)
	card = api.MemberCard{}
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), nil, &card)
	if card.Face == nil || card.Face.From != "appearance" || card.Face.Appearance != role1.ID {
		t.Fatalf("role session face = %+v, want from=role role=%s", card.Face, role1.ID)
	}
	if _, _, ownOK, _ := l.s.st.Avatar(store.ChannelProfileKey(sess)); ownOK {
		t.Fatalf("CopyRole must not copy role avatar into session own avatars")
	}

	var saved api.Appearance
	l.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Session: sess}, &saved)
	if small, large, _, ok, _ := l.s.st.AvatarPair(store.AppearanceProfileKey(saved.ID)); !ok || len(small) == 0 || len(large) == 0 {
		t.Fatal("saved appearance lost an avatar size")
	}

	// Kept over the very card it follows, the card keeps its avatar.
	l.want(200, "web", "POST", "/v1/internal/appearances", api.NewAppearance{Session: sess, Over: role1.ID}, nil)
	if _, large, v, ok, _ := l.s.st.AvatarPair(store.AppearanceProfileKey(role1.ID)); !ok || v != origRoleVer || len(large) == 0 {
		t.Fatalf("role kept over from an agent following it: avatar %q (ok=%v, large %d), want %q", v, ok, len(large), origRoleVer)
	}

	// Setting own avatar via PUT channels/{id}/avatar sets 128+512 and does NOT change model default.
	_, modelVerBefore, _, _ := l.s.st.Avatar("m:claude:" + model)
	l.want(200, "web", "PUT", "/v1/internal/channels/"+sess+"/avatar", map[string]string{"avatar": picOwn}, nil)
	_, modelVerAfter, _, _ := l.s.st.Avatar("m:claude:" + model)
	if modelVerBefore != modelVerAfter {
		t.Fatalf("setting agent own avatar mutated model default: %q -> %q", modelVerBefore, modelVerAfter)
	}
	if w, h := avatarDims(t, l, "/v1/internal/channels/"+sess+"/avatar?size=large"); w != 512 || h != 512 {
		t.Fatalf("agent large avatar = %dx%d, want 512x512", w, h)
	}
	card = api.MemberCard{}
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), nil, &card)
	if card.Face == nil || card.Face.From != "own" || card.Face.Appearance != role1.ID {
		t.Fatalf("own face = %+v, want from=own role=%s", card.Face, role1.ID)
	}

	// PATCH role= switches face_appearance without dropping own avatar.
	l.want(200, "web", "PATCH", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), api.ProfilePatch{Appearance: &role2.ID}, nil)
	card = api.MemberCard{}
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), nil, &card)
	if card.Face == nil || card.Face.From != "own" || card.Face.Appearance != role2.ID {
		t.Fatalf("after PATCH role=role2 face = %+v, want from=own role=%s", card.Face, role2.ID)
	}

	// Deleting own avatar reveals role2.
	l.want(200, "web", "DELETE", "/v1/internal/channels/"+sess+"/avatar", nil, nil)
	card = api.MemberCard{}
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), nil, &card)
	if card.Face == nil || card.Face.From != "appearance" || card.Face.Appearance != role2.ID {
		t.Fatalf("after clear own face = %+v, want from=role role=%s", card.Face, role2.ID)
	}

	// Deleting role2's avatar reveals model default while keeping face_appearance == role2.ID.
	empty := ""
	l.want(200, "web", "PATCH", "/v1/internal/appearances/"+role2.ID, api.AppearancePatch{Avatar: &empty}, nil)
	card = api.MemberCard{}
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), nil, &card)
	if card.Face == nil || card.Face.From != "model" || card.Face.Appearance != role2.ID {
		t.Fatalf("after clear role2 avatar face = %+v, want from=model role=%s", card.Face, role2.ID)
	}

	// Deleting role2 clears face_appearance in the same transaction.
	l.want(200, "web", "DELETE", "/v1/internal/appearances/"+role2.ID, nil, nil)
	card = api.MemberCard{}
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), nil, &card)
	if card.Face == nil || card.Face.From != "model" || card.Face.Appearance != "" {
		t.Fatalf("after delete role2 face = %+v, want from=model role=\"\"", card.Face)
	}

	// Deleting model default falls all the way back to empty (logo).
	l.want(200, "web", "DELETE", "/v1/internal/agents/claude/avatar?model="+url.QueryEscape(model), nil, nil)
	card = api.MemberCard{}
	l.want(200, "web", "GET", "/v1/internal/members/"+url.PathEscape(ident.AgentOf(l.s.self, sess)), nil, &card)
	if card.Face == nil || card.Face.From != "" || card.Face.Appearance != "" || card.Face.Model != model {
		t.Fatalf("after delete model avatar face = %+v, want from=\"\" role=\"\" model=%s", card.Face, model)
	}
}
