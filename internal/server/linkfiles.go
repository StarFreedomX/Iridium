package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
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
func (p linkPeer) at(path string) (folder.Folder, string, error) {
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
	fold, path, err := p.at(path)
	if err != nil {
		return api.DirListing{}, err
	}
	l, err := fold.List(ctx, path)
	if err != nil {
		return api.DirListing{}, err
	}
	l.Path, l.ReadOnly = filepath.ToSlash(l.Path), true
	return l, nil
}

// FolderStat: what is at path, in a shared folder.
func (p linkPeer) FolderStat(ctx context.Context, path string) (api.DirEntry, error) {
	fold, path, err := p.at(path)
	if err != nil {
		return api.DirEntry{}, err
	}
	return fold.Stat(ctx, path)
}

// FolderRead: a piece of a file in a shared folder.
func (p linkPeer) FolderRead(ctx context.Context, path string, offset, length int64) ([]byte, error) {
	if offset < 0 || length < 0 {
		return nil, fmt.Errorf("%w: offset, length: not below 0", session.ErrBadRequest)
	}
	fold, path, err := p.at(path)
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

// linkCwd is folder dir, which B asks a session of it opened in (sessions.Open's Cwd): a folder
// in a shared one, as a whole path here.
func (p linkPeer) linkCwd(ctx context.Context, dir string) (string, error) {
	fold, path, err := p.at(dir)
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

// nodeFolders is GET internal/folders at node (another Iridium linked here): the subfolders of a
// folder it shares, as the folder picker asks them.
func (s *Server) nodeFolders(w http.ResponseWriter, r *http.Request, node, path string) {
	fold := s.folderAt(w, r, node)
	if fold == nil {
		return
	}
	c := callerOf(r)
	p, err := s.pathAt(c, fold, cmp.Or(path, fold.Native("")))
	if err != nil {
		s.error(w, err)
		return
	}
	l, err := fold.List(r.Context(), p)
	if err != nil {
		s.folderError(w, err)
		return
	}
	out := api.Folders{Path: s.placeOut(c, node, l.Path), Folders: []string{}}
	for _, e := range l.Entries {
		if e.Type == "dir" {
			out.Folders = append(out.Folders, e.Name)
		}
	}
	slices.SortFunc(out.Folders, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	if i := strings.LastIndex(strings.TrimRight(l.Path, "/"), "/"); i >= 0 && strings.TrimRight(l.Path, "/") != "" {
		out.Parent = s.placeOut(c, node, cmp.Or(l.Path[:i], "/"))
	}
	reply(w, http.StatusOK, out)
}
