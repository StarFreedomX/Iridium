package packs

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96"><path d="M0 0h9v9z"/></svg>`

func files(kv ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = &fstest.MapFile{Data: []byte(kv[i+1])}
	}
	return m
}

func pngOf(w, h int) string {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
	return b.String()
}

// A pack changes the places it has files or a colour for, and no other; a file that does not do is
// said, the rest taken.
func TestFrom(t *testing.T) {
	head := func(inner string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9">` + inner + `</svg>`
	}
	p, err := From("sakura", files(
		"sakura/pack.json", `{"name":" 樱 ","color":{"accent":"#e8718f"},"drift":"up","later":1}`,
		"sakura/mini.svg", svg,
		"sakura/scene-dark.png", pngOf(20, 10),
		"sakura/fall.svg", head(`<animate attributeName="x"/>`),
		"sakura/bubble.svg", head(`<image href="https://example.com/a.png"/>`),
		"sakura/frame.svg", head(`<style>g{animation: spin 1s}</style>`),
		"sakura/left.svg", head(`<script>1</script>`),
		"sakura/right.png", svg,
		"sakura/brow.png", pngOf(5000, 10),
		"sakura/channel.svg", head(strings.Repeat(" ", largeMax)),
		"sakura/notes.txt", "x",
	))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"bubble", "brow", "channel", "side", "settings", "fall", "accent"}; !slices.Equal(p.Slots, want) || p.Name != "樱" || p.Drift != "up" {
		t.Errorf("slots %v, name %q, drift %q", p.Slots, p.Name, p.Drift)
	}
	if len(p.Files) != 2 || len(p.Ignored) != 8 {
		t.Errorf("files %v, ignored %+v", p.Files, p.Ignored)
	}

	for name, f := range map[string]fstest.MapFS{
		"no pack.json":   files("mini.svg", svg),
		"no name":        files("pack.json", `{}`, "mini.svg", svg),
		"changes none":   files("pack.json", `{"name":"x"}`),
		"a bad colour":   files("pack.json", `{"name":"x","color":"red"}`),
		"no such place":  files("pack.json", `{"name":"x","color":{"text":"#ffffff"}}`),
		"two in one zip": files("a/pack.json", `{"name":"x"}`, "b/pack.json", `{"name":"y"}`),
	} {
		if _, err := From("x", f); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if _, err := From("../x", files("pack.json", `{"name":"x"}`, "mini.svg", svg)); err == nil {
		t.Error("an id that is a path: taken")
	}
}

// Iridium's own packs are all taken whole.
func TestBuiltin(t *testing.T) {
	dirs, _ := os.ReadDir("builtin")
	for _, d := range dirs {
		p, err := From(d.Name(), os.DirFS(filepath.Join("builtin", d.Name())))
		if err != nil || len(p.Ignored) > 0 {
			t.Errorf("%s: %v %+v", d.Name(), err, p)
		}
	}
	if s := Open(""); len(s.List()) != len(dirs) {
		t.Errorf("%d of %d", len(s.List()), len(dirs))
	}
}

// The folder is the truth: a pack put there by hand, changed or taken away is so at the next look;
// one imported over another replaces it whole.
func TestShelf(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "packs")
	s := Open(dir)
	own := len(s.List())
	put := func(kv ...string) {
		r, err := From("a", files(kv...))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Keep(r); err != nil {
			t.Fatal(err)
		}
	}
	put("pack.json", `{"name":"a"}`, "mini.svg", svg, "frame.svg", svg)
	put("pack.json", `{"name":"b"}`, "frame.svg", svg)
	if l := s.List(); len(l) != own+1 || l[own].Name != "b" || len(l[own].Files) != 1 {
		t.Fatalf("%+v", l[own:])
	}
	if _, err := os.Stat(filepath.Join(dir, "a", "mini.svg")); err == nil {
		t.Error("a file of the one before is left")
	}
	hand := filepath.Join(dir, "by-hand")
	_ = os.MkdirAll(hand, 0o755)
	_ = os.WriteFile(filepath.Join(hand, "pack.json"), []byte(`{"name":"c"}`), 0o644)
	_ = os.WriteFile(filepath.Join(hand, "mini.svg"), []byte(svg), 0o644)
	if l := s.List(); len(l) != own+2 || !s.Has("by-hand") {
		t.Fatalf("%+v", l)
	}
	_ = os.RemoveAll(hand)
	if ok, err := s.Drop("a"); !ok || err != nil || len(s.List()) != own || s.Has("by-hand") {
		t.Errorf("%v %v %+v", ok, err, s.List())
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}
