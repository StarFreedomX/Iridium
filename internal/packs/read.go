// Package packs reads and keeps appearance packs (docs/packs.md): a folder of a pack.json and
// images, each named by the place it is drawn at. A pack changes the places it has files for, and
// no other.
package packs

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/png" // registers the PNG decoder
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	_ "golang.org/x/image/webp" // registers the WebP decoder

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
)

const (
	nameMax  = 16
	metaMax  = 16 << 10
	largeMax = 1 << 20   // a picture behind a whole part of the page
	smallMax = 200 << 10 // one drawn small, many at a time
	// sideMax: a side of an image in pixels. A small file can hold a picture that takes gigabytes drawn.
	sideMax = 4096
)

// large and small are the names an image may have, by how large its file may be.
var (
	large = []string{"scene", "brow", "channel", "side", "settings"}
	small = []string{"mini", "bubble", "fall", "frame", "left", "right"}
	exts  = []string{".svg", ".png", ".webp"}
)

// slots are the places of a pack, in the order they are said, with the files each is drawn from.
var slots = []struct {
	name  string
	files []string
}{
	{"frame", []string{"frame"}},
	{"bubble", []string{"bubble", "mini"}},
	{"brow", []string{"brow", "scene"}},
	{"channel", []string{"channel", "scene"}},
	{"side", []string{"side", "scene"}},
	{"settings", []string{"settings", "brow", "scene"}},
	{"trim", []string{"left", "right"}},
	{"fall", []string{"fall", "mini"}},
	{"accent", nil},
}

// colored are the places that have a colour.
var colored = []string{"bubble", "brow", "channel", "side", "settings", "accent"}

var (
	idRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	hexRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	artRE = regexp.MustCompile(`^[a-z-]+\.(svg|png|webp)\?v=[0-9a-f]+$`)
)

// ID reports whether id is one a pack may have.
func ID(id string) bool { return idRE.MatchString(id) }

// Sound reports whether p, as another Iridium says it, is made as one read here is: what of it goes
// into a page's styles has nothing else in it.
func Sound(p api.Pack) bool {
	for _, f := range p.Files {
		if !artRE.MatchString(f) {
			return false
		}
	}
	for _, c := range p.Colors {
		if !hexRE.MatchString(c) {
			return false
		}
	}
	return ID(p.ID)
}

// File is an image of a pack.
type File struct {
	Data    []byte
	Type    string
	Version string
}

// Read is a pack as read: what is said of it, its images by file name ("frame.svg"), its pack.json.
type Read struct {
	api.Pack
	Images  map[string]File
	Meta    []byte
	Ignored []api.PackIgnored
}

// bad is a pack that is none: no pack.json, or one that does not say what it is.
func bad(format string, a ...any) error {
	return fault.New(fault.BadPack, "not a pack: "+fmt.Sprintf(format, a...))
}

// From reads the pack id in fsys, at its top or in the one folder there. An image that does not do
// is left out and said (Ignored), the rest taken.
func From(id string, fsys fs.FS) (*Read, error) {
	if !ID(id) {
		return nil, bad("id %q: a-z, 0-9 and -, a letter or digit first, at most 32", id)
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == "pack.json" }) {
		var dirs []string
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "__MACOSX" {
				dirs = append(dirs, e.Name())
			}
		}
		if len(dirs) != 1 {
			return nil, bad("no pack.json at the top")
		}
		if fsys, err = fs.Sub(fsys, dirs[0]); err != nil {
			return nil, err
		}
		if entries, err = fs.ReadDir(fsys, "."); err != nil {
			return nil, err
		}
	}
	out := &Read{Pack: api.Pack{ID: id, Files: map[string]string{}}, Images: map[string]File{}, Ignored: []api.PackIgnored{}}
	if out.Meta, err = read(fsys, "pack.json", metaMax); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, bad("no pack.json at the top")
		}
		return nil, bad("pack.json: %v", err)
	}
	if err := out.meta(); err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if name == "pack.json" || strings.HasPrefix(name, ".") {
			continue
		}
		if why := out.take(fsys, e); why != "" {
			out.Ignored = append(out.Ignored, api.PackIgnored{File: name, Reason: why})
		}
	}
	for _, s := range slots {
		has := out.Colors[s.name] != ""
		for _, f := range s.files {
			_, day := out.Files[f]
			_, night := out.Files[f+"-dark"]
			has = has || day || night
		}
		if has {
			out.Slots = append(out.Slots, s.name)
		}
	}
	if len(out.Slots) == 0 {
		why := "it changes nothing: no image and no color"
		if len(out.Ignored) > 0 {
			why = fmt.Sprintf("no image of it does (%s: %s)", out.Ignored[0].File, out.Ignored[0].Reason)
		}
		return nil, bad("%s", why)
	}
	return out, nil
}

// meta takes what pack.json says.
func (r *Read) meta() error {
	var m struct {
		Name  string          `json:"name"`
		Color json.RawMessage `json:"color"`
		Drift string          `json:"drift"`
	}
	if err := json.Unmarshal(r.Meta, &m); err != nil {
		return bad("pack.json: %v", err)
	}
	r.Name = strings.Join(strings.Fields(m.Name), " ")
	if n := utf8.RuneCountInString(r.Name); n == 0 || n > nameMax {
		return bad("pack.json: name: 1 to %d characters", nameMax)
	}
	if m.Drift != "" && m.Drift != "down" && m.Drift != "up" {
		return bad(`pack.json: drift: "down" or "up"`)
	}
	r.Drift = m.Drift
	if len(m.Color) == 0 {
		return nil
	}
	r.Colors = map[string]string{}
	var one string
	if json.Unmarshal(m.Color, &one) == nil {
		for _, p := range colored {
			r.Colors[p] = one
		}
	} else if err := json.Unmarshal(m.Color, &r.Colors); err != nil {
		return bad(`pack.json: color: "#rrggbb", or one by place`)
	}
	for p, c := range r.Colors {
		if !slices.Contains(colored, p) {
			return bad("pack.json: color: no place %q (%s)", p, strings.Join(colored, ", "))
		}
		if !hexRE.MatchString(c) {
			return bad("pack.json: color: %q is not #rrggbb", c)
		}
	}
	return nil
}

// take takes file e as an image of the pack, or says why not.
func (r *Read) take(fsys fs.FS, e fs.DirEntry) string {
	name := e.Name()
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	place := strings.TrimSuffix(stem, "-dark")
	most := 0
	switch {
	case slices.Contains(large, place):
		most = largeMax
	case slices.Contains(small, place):
		most = smallMax
	}
	if e.IsDir() || most == 0 {
		return "not a name of a pack's image"
	}
	if !slices.Contains(exts, ext) {
		return "not .svg, .png or .webp"
	}
	if _, ok := r.Files[stem]; ok {
		return "another file has this name already"
	}
	data, err := read(fsys, name, most)
	if err != nil {
		return err.Error()
	}
	f := File{Data: data, Type: "image/" + strings.TrimPrefix(ext, ".")}
	if ext == ".svg" {
		f.Type = "image/svg+xml"
		err = still(data)
	} else {
		cfg, format, derr := image.DecodeConfig(bytes.NewReader(data))
		switch {
		case derr != nil || "."+format != ext:
			err = fmt.Errorf("not a %s image", ext[1:])
		case cfg.Width > sideMax || cfg.Height > sideMax:
			err = fmt.Errorf("over %d px a side", sideMax)
		}
	}
	if err != nil {
		return err.Error()
	}
	sum := sha256.Sum256(data)
	f.Version = hex.EncodeToString(sum[:8])
	r.Images[name] = f
	r.Files[stem] = name + "?v=" + f.Version
	return ""
}

// read is file name of fsys, at most most bytes.
func read(fsys fs.FS, name string, most int) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(most)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > most {
		return nil, fmt.Errorf("over %d KB", most>>10)
	}
	return data, nil
}

// still: an SVG that is a picture alone. One is drawn as an image, where no script runs and
// nothing is fetched; one that needs either would come out wrong, one that moves would cost every
// screen it is on.
func still(data []byte) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	root, style := false, false
	for {
		t, err := d.Token()
		if err == io.EOF {
			if !root {
				return errors.New("not an SVG")
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("not well-formed XML: %v", err)
		}
		switch t := t.(type) {
		case xml.StartElement:
			n := strings.ToLower(t.Name.Local)
			style = n == "style"
			if !root {
				if n != "svg" || t.Name.Space != "http://www.w3.org/2000/svg" {
					return errors.New(`not an SVG (its root is <svg xmlns="http://www.w3.org/2000/svg" viewBox="…">)`)
				}
				if !slices.ContainsFunc(t.Attr, func(a xml.Attr) bool { return a.Name.Local == "viewBox" }) {
					return errors.New("its <svg> has no viewBox")
				}
				root = true
			}
			switch n {
			case "script", "foreignobject":
				return fmt.Errorf("<%s> in it", t.Name.Local)
			case "animate", "animatetransform", "animatemotion", "set":
				return errors.New("it is animated")
			}
			for _, a := range t.Attr {
				k, v := strings.ToLower(a.Name.Local), strings.TrimSpace(a.Value)
				if strings.HasPrefix(k, "on") {
					return errors.New("a script in it")
				}
				if k == "href" && !strings.HasPrefix(v, "#") && !strings.HasPrefix(v, "data:image/") {
					return errors.New("a link out of it")
				}
				if k == "style" {
					if err := css(v); err != nil {
						return err
					}
				}
			}
		case xml.CharData:
			if style {
				if err := css(string(t)); err != nil {
					return err
				}
			}
		case xml.EndElement:
			style = false
		}
	}
}

var (
	moves = regexp.MustCompile(`(?i)@keyframes|\banimation(-name)?\s*:`)
	links = regexp.MustCompile(`(?i)@import|url\(\s*['"]?\s*(https?:|//)`)
)

func css(s string) error {
	if moves.MatchString(s) {
		return errors.New("it is animated")
	}
	if links.MatchString(s) {
		return errors.New("a link out of it")
	}
	return nil
}
