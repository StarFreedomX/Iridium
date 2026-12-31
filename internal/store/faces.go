package store

import (
	"sync"
	"sync/atomic"
)

// Faces is what the faces are drawn by, read at once: the glyph (an emoji or a colour) and
// followed appearance and template IDs of each profile that has one, and the version of each image, by
// key. A session's state carries its face's version (the server's SetFaced), and a batch of states
// (a start's thousand sessions) asks it of each: read once, kept till a face or a profile changes
// here (facesChanged, after each write of profiles or avatars). Its maps are not to be changed.
type Faces struct {
	Glyphs      map[string]string
	Appearances map[string]string
	Templates   map[string]string
	Versions    map[string]string
}

// faceCache is Faces as last read, and the count of changes it was read at.
type faceCache struct {
	mu   sync.Mutex
	gen  atomic.Uint64
	read atomic.Pointer[facesAt]
}

type facesAt struct {
	gen uint64
	f   Faces
}

// facesChanged: a profile or a face was written; Faces reads them again. After the write: a read
// begun before it is never kept as the one after it.
func (s *Store) facesChanged() { s.faces.gen.Add(1) }

// Faces is the faces as they are now (Faces): two reads after a change, none else.
func (s *Store) Faces() (Faces, error) {
	c := &s.faces
	if r := c.read.Load(); r != nil && r.gen == c.gen.Load() {
		return r.f, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	gen := c.gen.Load()
	if r := c.read.Load(); r != nil && r.gen == gen {
		return r.f, nil
	}
	f := Faces{Glyphs: map[string]string{}, Appearances: map[string]string{}, Templates: map[string]string{}}
	rows, err := s.db.Query(`SELECT key, avatar, face_appearance, face_template FROM profiles WHERE avatar != '' OR face_appearance != '' OR face_template != ''`)
	if err != nil {
		return Faces{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, g, appearance, template string
		if err := rows.Scan(&k, &g, &appearance, &template); err != nil {
			return Faces{}, err
		}
		if g != "" {
			f.Glyphs[k] = g
		}
		if appearance != "" {
			f.Appearances[k] = appearance
		}
		if template != "" {
			f.Templates[k] = template
		}
	}
	if err := rows.Err(); err != nil {
		return Faces{}, err
	}
	if f.Versions, err = s.AvatarVersions(""); err != nil {
		return Faces{}, err
	}
	c.read.Store(&facesAt{gen, f})
	return f, nil
}
