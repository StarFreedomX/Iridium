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

// folder is the files at app (placeRef): this computer's for "" (or one of this node's names,
// isSelf), a connected computer's through its executor, another Iridium's linked here (what it
// shares, read only) over the sessions connection. The one place that tells them apart.
func (s *Server) folder(ctx context.Context, app string) (folder.Folder, error) {
	id, err := s.placeRef(app)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return folder.Host(s.files), nil
	}
	if info, ok := s.gate().Endpoint(id); ok && isNode(info) {
		return s.nodeFolder(ctx, id)
	}
	if s.Remote == nil {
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

// folderAt is the folder at app (its ID or name, placeRef; "" this node's) for the request's
// caller, one who may use it (usesComputer: another node's, one not a guest); it has answered
// when nil.
func (s *Server) folderAt(w http.ResponseWriter, r *http.Request, app string) folder.Folder {
	id, err := s.placeRef(app)
	if err == nil {
		err = s.usesComputer(callerOf(r), cmp.Or(id, gate.HostID))
	}
	if err != nil {
		s.error(w, err)
		return nil
	}
	fold, err := s.folder(r.Context(), id)
	switch {
	case errors.Is(err, errNoExecutors):
		refuse(w, http.StatusUnprocessableEntity, "not_here", err.Error())
	case err != nil:
		s.error(w, err)
	}
	return fold
}

// folderPlace is the folder at a request's place and the whole path there (pathAt): path as
// written (名字:路径; no prefix, the caller's own place). It has answered when the folder is nil.
func (s *Server) folderPlace(w http.ResponseWriter, r *http.Request, path string) (folder.Folder, string) {
	c := callerOf(r)
	// A computer of the Iridium that called an agent's turn: there (callerfiles.go).
	if name, p, ok := place.Split(path); ok {
		if fold, ok := s.callerFolder(c, name); ok {
			return fold, p
		}
	}
	computer, p, err := s.placeOf(c, path)
	if err != nil {
		s.error(w, err)
		return nil, ""
	}
	fold := s.folderAt(w, r, computer)
	if fold == nil {
		return nil, ""
	}
	if p, err = s.pathAt(c, fold, p); err != nil {
		s.error(w, err)
		return nil, ""
	}
	return fold, p
}

// pathAt is p as a whole path at fold (<name>:p too, fold's): ~ and ~/… its home, a relative one
// from the caller's session's folder when that is at fold.
func (s *Server) pathAt(c caller, fold folder.Folder, p string) (string, error) {
	if name, path, ok := place.Split(p); ok {
		app, err := s.placeRef(name)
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
// (ownPlace) bare, as c wrote it; elsewhere prefixed with that computer's name now (名字:路径;
// host: for this node), so that what is answered is asked again as it is.
func (s *Server) placeOut(c caller, computer, path string) string {
	if path == "" || computer == s.ownPlace(c) {
		return path
	}
	return place.Format(place.Place{App: computer, Path: path}, s.nodeName)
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
