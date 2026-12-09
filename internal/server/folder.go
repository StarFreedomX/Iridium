package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/kumoSleeping/iridium/internal/folder"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

var errNoExecutors = errors.New("no executors here")

// folder is the files at app (its name or ID, placeRef) for c: this computer's for "" (or one of
// this node's names, isSelf), a connected computer's through its executor, another Iridium's
// linked here (what it shares, read only) over the sessions connection, a computer of the Iridium
// that called c's turn over its file routes (callerFiles). The one place that tells them apart.
func (s *Server) folder(ctx context.Context, c caller, app string) (folder.Folder, error) {
	id, kind, err := s.placeRef(c, app)
	switch {
	case err != nil:
		return nil, err
	case kind == placeHere:
		return folder.Host(s.files), nil
	case kind == placeNode:
		return s.nodeFolder(ctx, id)
	case kind == placeCaller:
		comp, _, _ := place.Ref(id) // as written there
		return folder.Node(id, callerFiles{s: s, ir: s.calledAt(c), session: c.session, name: place.At(comp, "")}, nil), nil
	case s.Remote == nil:
		return nil, errNoExecutors
	}
	mc := s.Remote.Find(id)
	if mc == nil {
		return nil, fmt.Errorf("%w: %s", errOffline, s.offlineText(id))
	}
	hi, ok := mc.Hello()
	if !ok {
		return nil, fmt.Errorf("%w: %s", errOffline, s.offlineText(id))
	}
	return folder.Computer(mc, hi), nil
}

// nodeFolder is the files node (another Iridium linked here, its app ID) shares with this one:
// those of the folders of the groups it shares (docs/node.md "目标"), as it says them now.
func (s *Server) nodeFolder(ctx context.Context, node string) (folder.Folder, error) {
	rm := s.far.Remote(node)
	if !rm.Online() {
		return nil, fmt.Errorf("%w: %s", errOffline, s.nodeName(node))
	}
	ctx, cancel := context.WithTimeout(ctx, folder.BrowseTimeout)
	defer cancel()
	roots, err := rm.Folders(ctx)
	if errors.Is(err, sessions.ErrOlder) {
		return nil, fmt.Errorf("%w: %s is of an older version, which shares no folder this way", errOffline, s.nodeName(node))
	}
	if err != nil {
		return nil, err
	}
	return folder.Node(node, rm, roots), nil
}

// folderFor is the folder at app (its name or ID, placeRef) for c, one c may use: one at the
// Iridium that called c's turn as that one says (as the person its turn is for); here as
// usesComputer says (another node's, one not a guest), but c's own place (own: it is there).
func (s *Server) folderFor(ctx context.Context, c caller, app string, own bool) (folder.Folder, error) {
	id, kind, err := s.placeRef(c, app)
	if err == nil && kind != placeCaller && !(own && id == s.ownPlace(c)) {
		err = s.usesComputer(c, cmp.Or(id, gate.HostID))
	}
	if err != nil {
		return nil, err
	}
	return s.folder(ctx, c, id)
}

// folderAt is folderFor's folder at app for the request's caller; it has answered when nil.
func (s *Server) folderAt(w http.ResponseWriter, r *http.Request, app string) folder.Folder {
	fold, err := s.folderFor(r.Context(), callerOf(r), app, false)
	if err != nil {
		s.folderFault(w, err)
	}
	return fold
}

// placeFolder is the folder at c's place and the whole path there (pathAt): path as written
// (名字:路径; no prefix, c's own place).
func (s *Server) placeFolder(ctx context.Context, c caller, path string) (folder.Folder, string, error) {
	computer, p, err := s.placeOf(c, path)
	if err != nil {
		return nil, "", err
	}
	fold, err := s.folderFor(ctx, c, computer, false)
	if err != nil {
		return nil, "", err
	}
	p, err = s.pathAt(c, fold, p)
	return fold, p, err
}

// folderPlace is placeFolder for a request; it has answered when the folder is nil.
func (s *Server) folderPlace(w http.ResponseWriter, r *http.Request, path string) (folder.Folder, string) {
	fold, p, err := s.placeFolder(r.Context(), callerOf(r), path)
	if err != nil {
		s.folderFault(w, err)
		return nil, ""
	}
	return fold, p
}

// pathAt is p as a whole path at fold (<name>:p too, fold's): ~ and ~/… its home, a relative one
// from the caller's session's folder when that is at fold.
func (s *Server) pathAt(c caller, fold folder.Folder, p string) (string, error) {
	if name, path, ok := place.Split(p); ok {
		app, _, err := s.placeRef(c, name)
		if err != nil {
			return "", err
		}
		if app != fold.App() {
			return "", fmt.Errorf("%w: %s is at %s, not here", session.ErrBadRequest, p, name)
		}
		p = path
	}
	p = fold.Native(p)
	if fold.IsAbs(p) {
		return p, nil
	}
	if bm, cwd, ok := s.base(c); ok && bm == fold.App() {
		return fold.Join(cwd, p), nil
	}
	return "", errWhole(p)
}

// placeOut is path at computer ("" this node's) as an answer to c writes it: at c's own place
// (ownPlace) bare, as c wrote it; elsewhere prefixed as a place is written now (placePrefix), so
// that what is answered is asked again as it is.
func (s *Server) placeOut(c caller, computer, path string) string {
	if path == "" || computer == s.ownPlace(c) {
		return path
	}
	return place.Format(place.Place{App: computer, Path: path}, s.placePrefix)
}

// placePrefix is how a place at app id is prefixed now (place.Format): "" this node's host
// @<its name>, a node @<its name>, a computer its name; else id as it is (a place at the Iridium
// that called a turn: <computer>@<node>).
func (s *Server) placePrefix(id string) string {
	if id == "" {
		return place.At("", s.ownName())
	}
	if info, ok := s.gate().Endpoint(id); ok {
		if isNode(info) {
			return place.At("", cmp.Or(info.Name, id))
		}
		return cmp.Or(info.Name, id)
	}
	return id
}

// folderError answers a Folder's error: a computer's as remoteFileError, this one's as fileError.
func (s *Server) folderError(w http.ResponseWriter, err error) {
	if callerRefused(w, err) {
		return
	}
	if folder.IsComputer(err) {
		s.remoteFileError(w, err)
		return
	}
	s.fileError(w, err)
}

// readAll is the file at path in fold, read up to a byte past limit.
func readAll(ctx context.Context, fold folder.Folder, path string, limit int64) ([]byte, error) {
	f, err := fold.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit+1))
}
