package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/store"
)

// attachedFiles writes a picture and an HTML page in dir: their paths and the picture's bytes.
func attachedFiles(t *testing.T, dir string) (pic, page string, img []byte) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 6, 4))); err != nil {
		t.Fatal(err)
	}
	pic, page = filepath.Join(dir, "shot.png"), filepath.Join(dir, "page.html")
	if err := os.WriteFile(pic, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, []byte("<!doctype html><p>hello page</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	return pic, page, b.Bytes()
}

// fileSrc is the ref of each file the message of ch with words carries, as as reads it, by its
// title.
func fileSrc(t *testing.T, l *live, as, ch, words string) map[string]string {
	t.Helper()
	var ml satori.BidiList[satori.Message]
	l.wantSat(200, as, "message.list", map[string]any{"channel_id": ch}, &ml)
	for _, m := range ml.Data {
		if !strings.Contains(m.Content, words) {
			continue
		}
		out := map[string]string{}
		for _, e := range satori.Parse(m.Content) {
			src, title := e.Attr("src"), e.Attr("title")
			if i := strings.LastIndex(src, "/"); strings.HasPrefix(src, "internal:") && i > 0 {
				out[title] = src[i+1:]
			}
		}
		return out
	}
	t.Fatalf("no message %q in %s: %+v", words, ch, ml.Data)
	return nil
}

// A file sent by its path (ir on the socket, _data.paths) into a channel, which has no record of
// its own to find it in again, is shown after a restart: whole, as a thumbnail, an HTML page as
// its preview; its copy once the file there is gone.
func TestAttachedFilesOutliveRestart(t *testing.T) {
	t.Parallel()
	r := newRestartRig(t)
	l, stop := r.up()
	ch := l.create(200, "socket", api.NewSession{Cwd: r.work})
	pic, page, img := attachedFiles(t, r.work)
	l.wantSat(200, "socket", "message.create", map[string]any{"channel_id": ch, "_data": map[string]any{"text": "look", "paths": []string{pic, page}}}, nil)
	refs := fileSrc(t, l, "socket", ch, "look")
	if len(refs) != 2 || !files.IsLink(refs["shot.png"]) || !files.IsLink(refs["page.html"]) {
		t.Fatalf("refs: %v", refs)
	}
	stop()

	check := func(l *live) {
		t.Helper()
		base := "/v1/internal/sessions/" + ch + "/files/"
		var got string
		if code := l.do("socket", "GET", base+refs["shot.png"], nil, &got); code != 200 || got != string(img) {
			t.Fatalf("the picture: %d %d bytes", code, len(got))
		}
		if code := l.do("socket", "GET", base+refs["shot.png"]+"/thumb?size=64", nil, nil); code != 200 {
			t.Fatalf("its thumbnail: %d", code)
		}
		if code := l.do("socket", "GET", base+refs["page.html"]+"?preview=html", nil, &got); code != 200 || !strings.Contains(got, "hello page") {
			t.Fatalf("the page's preview: %d %q", code, got)
		}
	}
	l, stop = r.up()
	defer stop()
	if again := fileSrc(t, l, "socket", ch, "look"); again["shot.png"] != refs["shot.png"] {
		t.Fatalf("named anew: %v", again)
	}
	check(l)
	os.Remove(pic)
	os.Remove(page)
	check(l)
}

// oldRef is the ref a file attached by its path had before 0.2.121, kept in memory alone: the
// files key's HMAC of the session and the path (files.Service.ref).
func oldRef(t *testing.T, l *live, session, path string) string {
	t.Helper()
	key, err := os.ReadFile(filepath.Join(l.cfg.StatePath(), "files.key"))
	if err != nil {
		t.Fatal(err)
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(session))
	m.Write([]byte{0})
	m.Write([]byte(path))
	return base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding).EncodeToString(m.Sum(nil)[:10])
}

// uploadInto uploads data as name into session id on l: its file.
func uploadInto(t *testing.T, l *live, id, name string, data []byte) api.FileRef {
	t.Helper()
	var u api.Upload
	l.want(200, "web", "POST", "/v1/internal/sessions/"+id+"/uploads", api.NewUpload{Name: name, Size: int64(len(data))}, &u)
	if _, err := l.s.files.Put(u.ID, 0, bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	l.want(200, "web", "POST", "/v1/internal/uploads/"+u.ID+"/complete", api.CompleteUpload{Sha256: hex.EncodeToString(sum[:])}, &u)
	if u.File == nil {
		t.Fatalf("upload: %+v", u)
	}
	return *u.File
}

// A message of a channel with a file attached by its path before 0.2.121 (a ref lost at a
// restart) names it by a link after the upgrade, where the file is still there; one gone stays
// as it was.
func TestUpgradeAttachedLinks(t *testing.T) {
	t.Parallel()
	b := start(t)
	ch := b.create(200, "socket", api.NewSession{Cwd: b.work})
	// The formula is the one the files service has.
	up := uploadInto(t, b, ch, "up.txt", []byte("up"))
	if got := oldRef(t, b, ch, up.Path); got != up.Ref {
		t.Fatalf("oldRef %s, the service's %s", got, up.Ref)
	}
	pic, page, _ := attachedFiles(t, b.work)
	gone := filepath.Join(b.work, "gone.txt")
	var fs []api.FileRef
	for _, p := range []string{pic, page, gone} {
		fs = append(fs, api.FileRef{Ref: oldRef(t, b, ch, p), Name: filepath.Base(p), Path: p, Kind: api.FileKindFile})
	}
	for _, f := range fs {
		if b.s.knownRef(ch, f.Ref) {
			t.Fatalf("%s known before", f.Name)
		}
	}
	// An upload's, still known: left as it is.
	fs = append(fs, up)
	d, _ := json.Marshal(channel.Data{Sent: true, Files: fs})
	seq, _, err := b.s.st.AddChannelMessage(store.ChannelMessage{Channel: ch, Kind: channel.KindSaid, Text: "look", Data: string(d)})
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range upgrades {
		_ = b.s.st.Keep(upgradePrefix+u.name, "")
	}
	b.s.upgrade(upgrades)
	m, _, err := b.s.st.ChannelMessage(ch, seq)
	if err != nil {
		t.Fatal(err)
	}
	var got channel.Data
	if json.Unmarshal([]byte(m.Data), &got) != nil || len(got.Files) != 4 {
		t.Fatalf("data: %s", m.Data)
	}
	for i, f := range got.Files[:2] {
		if !files.IsLink(f.Ref) || f.Path != fs[i].Path {
			t.Fatalf("%s: %+v", fs[i].Name, f)
		}
		if p, err := b.s.files.Lookup(ch, f.Ref); err != nil || filepath.Base(p) != fs[i].Name {
			t.Fatalf("%s: %q %v", fs[i].Name, p, err)
		}
	}
	if got.Files[2].Ref != fs[2].Ref || got.Files[3].Ref != up.Ref {
		t.Fatalf("gone or an upload's, named anew: %+v", got.Files[2:])
	}
	// Shown on the page by the channel's file route.
	refs := fileSrc(t, b, "web", ch, "look")
	if code := b.do("web", "GET", "/v1/internal/sessions/"+ch+"/files/"+refs["page.html"]+"?preview=html", nil, nil); code != 200 {
		t.Fatalf("the page: %d", code)
	}
}

// A file attached by its path into A's channel shared with B is shown at B (linknode.go
// nodeFile): whole, its thumbnail, an HTML page's preview; after either restarts (their files
// services made again over the same state: nothing of them in memory) and once the file at A is
// gone.
func TestLinkAttachedFiles(t *testing.T) {
	t.Parallel()
	b, a := start(t), start(t)
	node, room, _ := remoteRoom(t, a, b)
	here := node + "/" + room
	esc := url.PathEscape
	pic, page, img := attachedFiles(t, a.work)
	a.wantSat(200, "socket", "message.create", map[string]any{"channel_id": room, "_data": map[string]any{"text": "attached", "paths": []string{pic, page}}}, nil)
	refs := fileSrc(t, b, "web", here, "attached")
	if len(refs) != 2 {
		t.Fatalf("at B: %v", refs)
	}
	check := func() {
		t.Helper()
		var f api.FileRef
		ref := refs["shot.png"]
		if !strings.HasPrefix(ref, node+"/") {
			ref = node + "/" + ref
		}
		base := "/v1/internal/sessions/" + esc(here) + "/files/" + esc(ref)
		var got string
		if code := b.do("web", "GET", base, nil, &got); code != 200 || got != string(img) {
			t.Fatalf("the picture at B: %d %q", code, got[:min(len(got), 80)])
		}
		if code := b.do("web", "GET", base+"/thumb?size=64", nil, nil); code != 200 {
			t.Fatalf("its thumbnail at B: %d", code)
		}
		b.want(200, "web", "GET", base+"/info", nil, &f)
		if f.Name != "shot.png" || f.Ref != ref {
			t.Fatalf("its info at B: %+v", f)
		}
		ref = refs["page.html"]
		if !strings.HasPrefix(ref, node+"/") {
			ref = node + "/" + ref
		}
		if code := b.do("web", "GET", "/v1/internal/sessions/"+esc(here)+"/files/"+esc(ref)+"?preview=html", nil, &got); code != 200 || !strings.Contains(got, "hello page") {
			t.Fatalf("the page's preview at B: %d %q", code, got)
		}
	}
	check()
	a.s.files = newFiles(a.cfg, a.s.ss, a.s.m.Visualizations, t.Logf)
	b.s.files = newFiles(b.cfg, b.s.ss, b.s.m.Visualizations, t.Logf)
	check()
	os.Remove(pic)
	os.Remove(page)
	check()
	// A ref no message there carries: none.
	if code := b.do("web", "GET", "/v1/internal/sessions/"+esc(here)+"/files/"+esc(node+"/abcdefghij"), nil, nil); code == 200 {
		t.Fatal("a ref no message carries read")
	}
}
