package packs

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/kumoSleeping/iridium/internal/api"
)

//go:embed builtin
var builtin embed.FS

// Shelf is the packs of an Iridium: its own, and those in its folder.
type Shelf struct {
	dir string
	mu  sync.Mutex
	own map[string]*Read
	// in: those in the folder, as last read; stamps: each folder's as it was then.
	in     map[string]*Read
	stamps map[string]string
}

// Open is the shelf whose folder is dir, which need not be there yet.
func Open(dir string) *Shelf {
	s := &Shelf{dir: dir, own: map[string]*Read{}, in: map[string]*Read{}, stamps: map[string]string{}}
	entries, _ := builtin.ReadDir("builtin")
	for _, e := range entries {
		sub, err := fs.Sub(builtin, "builtin/"+e.Name())
		if err != nil {
			continue
		}
		if r, err := From(e.Name(), sub); err == nil {
			r.Builtin = true
			s.own[r.ID] = r
		}
	}
	return s
}

// Dir is the shelf's folder.
func (s *Shelf) Dir() string { return s.dir }

// List is every pack, Iridium's own first, each part by its name. The folder is looked at anew;
// only a pack whose files changed is read again.
func (s *Shelf) List() []api.Pack {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scan()
	out := make([]api.Pack, 0, len(s.own)+len(s.in))
	for _, m := range []map[string]*Read{s.own, s.in} {
		part := slices.SortedFunc(maps.Values(m), func(a, b *Read) int { return strings.Compare(a.Name+"\x00"+a.ID, b.Name+"\x00"+b.ID) })
		for _, r := range part {
			out = append(out, r.Pack)
		}
	}
	return out
}

func (s *Shelf) scan() {
	entries, _ := os.ReadDir(s.dir)
	seen := map[string]bool{}
	for _, e := range entries {
		id := e.Name()
		at := filepath.Join(s.dir, id)
		if !ID(id) || s.own[id] != nil {
			continue
		}
		if st, err := os.Stat(at); err != nil || !st.IsDir() {
			continue
		}
		seen[id] = true
		stamp := stampOf(at)
		if s.stamps[id] == stamp {
			continue
		}
		s.stamps[id] = stamp
		if r, err := From(id, os.DirFS(at)); err == nil {
			s.in[id] = r
		} else {
			delete(s.in, id)
		}
	}
	for id := range s.stamps {
		if !seen[id] {
			delete(s.stamps, id)
			delete(s.in, id)
		}
	}
}

// stampOf tells one state of folder dir from another: its files' names, sizes and times.
func stampOf(dir string) string {
	var b strings.Builder
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if i, err := e.Info(); err == nil && !e.IsDir() {
			fmt.Fprintf(&b, "%s\x00%d\x00%d\n", p, i.Size(), i.ModTime().UnixNano())
		}
		if e.IsDir() && strings.Count(strings.TrimPrefix(p, dir), string(filepath.Separator)) > 1 {
			return filepath.SkipDir
		}
		return nil
	})
	return b.String()
}

// Has reports whether there is a pack id, as last read.
func (s *Shelf) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.own[id] != nil || s.in[id] != nil
}

// Own reports whether pack id is one of Iridium's.
func (s *Shelf) Own(id string) bool { return s.own[id] != nil }

// Image is image name ("frame.svg") of pack id.
func (s *Shelf) Image(id, name string) (File, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.own[id]
	if r == nil {
		r = s.in[id]
	}
	if r == nil {
		return File{}, false
	}
	f, ok := r.Images[name]
	return f, ok
}

// Keep puts r in the folder, in place of the one of its ID: only what was read of it.
func (s *Shelf) Keep(r *Read) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	// Whole or not at all: written beside, then put in its place.
	tmp, err := os.MkdirTemp(s.dir, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "pack.json"), r.Meta, 0o644); err != nil {
		return err
	}
	for name, f := range r.Images {
		if err := os.WriteFile(filepath.Join(tmp, name), f.Data, 0o644); err != nil {
			return err
		}
	}
	at := filepath.Join(s.dir, r.ID)
	old := tmp + "-old"
	if err := os.Rename(at, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(tmp, at); err != nil {
		_ = os.Rename(old, at)
		return err
	}
	_ = os.RemoveAll(old)
	s.in[r.ID], s.stamps[r.ID] = r, stampOf(at)
	return nil
}

// Drop deletes pack id from the folder; false: it is not there.
func (s *Shelf) Drop(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.in[id] == nil {
		return false, nil
	}
	if err := os.RemoveAll(filepath.Join(s.dir, id)); err != nil {
		return false, err
	}
	delete(s.in, id)
	delete(s.stamps, id)
	return true, nil
}
