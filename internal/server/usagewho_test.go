package server

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/gate"
)

// The usage page's people have their faces: an app's login its own, one who called at another
// Iridium linked the one taken from there, its ID with a slash in it too (a login of an app
// there).
func TestUsageWhoFaces(t *testing.T) {
	t.Parallel()
	l := start(t)
	app := l.newApp("qq")
	if ok, err := l.s.st.AddApprovedLogin(app.App.ID, "u1", "U1", time.Now()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	raw, _ := base64.StdEncoding.DecodeString(testFace(t))
	face, v, err := gate.MakeAvatar(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{loginAvatarKey(app.App.ID, "u1"), loginAvatarKey("link:x", "bot/u2")} {
		if err := l.s.st.PutAvatar(k, face, v); err != nil {
			t.Fatal(err)
		}
	}
	l.s.keepUsageName("link:x/bot/u2", "Far")
	for id, name := range map[string]string{app.App.ID + "/u1": "U1", "link:x/bot/u2": "Far"} {
		w, ok := l.s.usageWho(id)
		if !ok || w.Name != name || w.Avatar == "" {
			t.Fatalf("%s: %+v", id, w)
		}
		var img string
		if code := l.do("web", "GET", w.Avatar, nil, &img); code != 200 || img != string(face) {
			t.Fatalf("%s's face at %s: %d", id, w.Avatar, code)
		}
	}
	if w, ok := l.s.usageWho("link:x/nobody"); ok {
		t.Fatalf("one never named: %+v", w)
	}
}
