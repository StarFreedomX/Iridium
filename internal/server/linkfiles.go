package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"strconv"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/folder"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

// The files of the folders a link shares, as its Iridium (B) reads them over the sessions
// connection (sessions.PeerFolders; docs/node.md "目标"): held at one check (linkFolder), by the
// link as it is now, its groups changed since B connected too. B's paths are whole, as this one
// writes them ('/' for a separator here too, ~ this one's home); its answers' are '/'-separated.

// now is B's link as kept now; taken away, one that shares nothing.
func (p linkPeer) now() serverlink.Link {
	if p.s.links != nil {
		if l, ok := p.s.links.Get(p.l.ID); ok {
			return l
		}
	}
	return serverlink.Link{ID: p.l.ID}
}

// at is the folder B reads and path as a whole path there.
func (p linkPeer) at(_ context.Context, path string) (folder.Folder, string, error) {
	fold, _, err := p.s.linkFolder(p.now())
	if err != nil {
		return nil, "", err
	}
	path = fold.Native(path)
	if !fold.IsAbs(path) {
		return nil, "", fmt.Errorf("%w: %q: a whole path", session.ErrBadRequest, path)
	}
	return fold, path, nil
}

// Folders: the shared groups' folders here.
func (p linkPeer) Folders(ctx context.Context) ([]string, error) {
	_, dirs, err := p.s.linkFolder(p.now())
	if err != nil {
		return []string{}, nil
	}
	for i, d := range dirs {
		dirs[i] = filepath.ToSlash(d)
	}
	return dirs, nil
}

// FolderList: one level of a shared folder, or of one above it, the names on the way to the
// shared ones alone (files.Browse).
func (p linkPeer) FolderList(ctx context.Context, path string) (api.DirListing, error) {
	l, err := folderWire{p.at}.FolderList(ctx, path)
	if err != nil {
		return api.DirListing{}, err
	}
	l.Path, l.ReadOnly = filepath.ToSlash(l.Path), true
	return l, nil
}

// FolderStat: what is at path, in a shared folder.
func (p linkPeer) FolderStat(ctx context.Context, path string) (api.DirEntry, error) {
	return folderWire{p.at}.FolderStat(ctx, path)
}

// FolderRead: a piece of a file in a shared folder.
func (p linkPeer) FolderRead(ctx context.Context, path string, offset, length int64) ([]byte, error) {
	return folderWire{p.at}.FolderRead(ctx, path, offset, length)
}

// folderWire is a folder served over the wire, the one server of it: at resolves a path asked to
// a folder and the whole path there. Behind linkPeer (the folders a link shares, read over the
// sessions connection: linkFolder's) and the file routes an agent another Iridium runs reaches the
// computers here by (overWire: placeFolder's, as for that agent; its callerFiles there).
type folderWire struct {
	at func(ctx context.Context, path string) (folder.Folder, string, error)
}

func (x folderWire) FolderList(ctx context.Context, path string) (api.DirListing, error) {
	fold, path, err := x.at(ctx, path)
	if err != nil {
		return api.DirListing{}, err
	}
	return fold.List(ctx, path)
}

func (x folderWire) FolderStat(ctx context.Context, path string) (api.DirEntry, error) {
	fold, path, err := x.at(ctx, path)
	if err != nil {
		return api.DirEntry{}, err
	}
	return fold.Stat(ctx, path)
}

// FolderRead: length bytes (at most sessions.MaxFolderRead) of the file at path from offset,
// fewer at its end.
func (x folderWire) FolderRead(ctx context.Context, path string, offset, length int64) ([]byte, error) {
	if offset < 0 || length < 0 {
		return nil, fmt.Errorf("%w: offset, length: not below 0", session.ErrBadRequest)
	}
	fold, path, err := x.at(ctx, path)
	if err != nil {
		return nil, err
	}
	f, err := fold.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, min(length, sessions.MaxFolderRead))
	n, err := f.ReadAt(b, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return b[:n], nil
}

// FolderWrite: a new file at path of r's size bytes, never over one (folder.Folder's Write).
func (x folderWire) FolderWrite(ctx context.Context, path string, r io.Reader, size int64) error {
	if size < 0 {
		return fmt.Errorf("%w: size: not below 0", session.ErrBadRequest)
	}
	fold, path, err := x.at(ctx, path)
	if err != nil {
		return err
	}
	if most := fold.WriteMax(); most > 0 && size > most {
		return fmt.Errorf("%w: %d bytes: to that computer at most %d (its Iridium is older)", files.ErrTooLarge, size, most)
	}
	return fold.Write(ctx, path, r, size)
}

// FolderMkdir: a folder made at path, its parent there.
func (x folderWire) FolderMkdir(ctx context.Context, path string) error {
	fold, path, err := x.at(ctx, path)
	if err != nil {
		return err
	}
	return fold.Mkdir(ctx, path)
}

// overWire is GET files/stat, GET files/read?offset&length, PUT files/write?size (the body) and
// POST files/mkdir, each ?path a place: the folder over the wire on HTTP, its places as for the
// caller (placeFolder).
func (s *Server) overWire(w http.ResponseWriter, r *http.Request) {
	q, ctx, c := r.URL.Query(), r.Context(), callerOf(r)
	x := folderWire{func(ctx context.Context, p string) (folder.Folder, string, error) { return s.placeFolder(ctx, c, p) }}
	num := func(k string) int64 {
		n, err := strconv.ParseInt(q.Get(k), 10, 64)
		if err != nil {
			return -1
		}
		return n
	}
	var err error
	switch p := q.Get("path"); path.Base(r.URL.Path) {
	case "stat":
		var e api.DirEntry
		if e, err = x.FolderStat(ctx, p); err == nil {
			reply(w, http.StatusOK, e)
			return
		}
	case "read":
		var b []byte
		if b, err = x.FolderRead(ctx, p, num("offset"), num("length")); err == nil {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(b)
			return
		}
	case "write":
		if err = x.FolderWrite(ctx, p, r.Body, num("size")); err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	case "mkdir":
		if err = x.FolderMkdir(ctx, p); err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	s.folderFault(w, err)
}

// linkCwd is folder dir, which B asks a session of it opened in (sessions.Open's Cwd): a folder
// in a shared one, as a whole path here.
func (p linkPeer) linkCwd(ctx context.Context, dir string) (string, error) {
	fold, path, err := p.at(ctx, dir)
	if err != nil {
		return "", fmt.Errorf("%w: cwd %q: not in a folder shared with it (%v)", session.ErrBadRequest, dir, err)
	}
	st, err := fold.Stat(ctx, path)
	if err != nil {
		return "", fmt.Errorf("%w: cwd %q: not in a folder shared with it (%v)", session.ErrBadRequest, dir, err)
	}
	if st.Type != "dir" {
		return "", fmt.Errorf("%w: cwd %q: no folder", session.ErrBadRequest, dir)
	}
	return path, nil
}
