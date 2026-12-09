package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/folder"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

var errNoExecutors = errors.New("no executors here")

// folder is the files at app (its name or ID, placeRef) for c: this computer's for "" (or one of
// this node's names, isSelf), a connected computer's through its executor, another Iridium's
// linked here (what it shares) over the sessions connection, a computer of the Iridium
// that called c's turn over its file routes (callerFiles). The one place that tells them apart.
func (s *Server) folder(ctx context.Context, c caller, app string) (folder.Folder, error) {
	id, kind, err := s.placeID(c, app)
	switch {
	case err != nil:
		return nil, err
	case kind == placeHere:
		return s.localFolder("")
	case kind == placeNode:
		return s.nodeFolder(ctx, id)
	case kind == placeCaller:
		ir := s.calledAt(c)
		there, err := s.callerPlace(ctx, c, ir, id) // as written there
		if err != nil {
			return nil, err
		}
		return folder.Node(id, callerFiles{s: s, ir: ir, session: c.session, name: there}, nil), nil
	}
	return s.localFolder(id)
}

// localFolder is the files at a place of this Iridium's own by its app ID: "" this computer's,
// else a connected computer's through its executor.
func (s *Server) localFolder(id string) (folder.Folder, error) {
	if id == "" {
		return folder.Host(s.files), nil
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
	name := s.nodeName(node)
	for i, r := range roots {
		roots[i] = nodeNamed(r, name)
	}
	return folder.Node(node, nodeNames{rm, name}, roots), nil
}

// nodeNames is a node's files as this one writes their paths: one at a computer there, which it
// writes <computer>@<its own name>:<path>, as <computer>@<its name here>:<path> (nodeNamed).
// What goes there is taken there by its computer alone (linkPeer.share).
type nodeNames struct {
	folder.Far
	name string
}

func (n nodeNames) FolderList(ctx context.Context, path string) (api.DirListing, error) {
	l, err := n.Far.FolderList(ctx, path)
	l.Path = nodeNamed(l.Path, n.name)
	return l, err
}

// nodeNamed is path, as another Iridium writes it, with name its node: one at a computer there
// <computer>@<name>:<path>; its host's (a bare path) as it is.
func nodeNamed(path, name string) string {
	pre, rest, ok := place.Split(path)
	if !ok {
		return path
	}
	if comp, _, at := place.Ref(pre); at {
		return place.At(comp, name) + ":" + rest
	}
	return path
}

// nodePath is path at the place name (<computer>@<node>) resolved to app, as app's folder takes
// it: at another Iridium's computer whole (<computer>@<node>:<path>, folder.Node's), else path.
func (s *Server) nodePath(app, name, path string) string {
	comp, _, at := place.Ref(name)
	if !at || place.IsHost(comp) || !s.isNodeApp(app) {
		return path
	}
	return place.At(comp, s.nodeName(app)) + ":" + path
}

// folderFor is the folder at app (its name or ID, placeRef) for c, one c may use: one at the
// Iridium that called c's turn as that one says (as the person its turn is for); here as
// usesComputer says (another node's, one not a guest), but c's own place (own: it is there).
func (s *Server) folderFor(ctx context.Context, c caller, app string, own bool) (folder.Folder, error) {
	id, kind, err := s.placeID(c, app)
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
// (<computer>@<node>:<path>).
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

// pathAt is p as a whole path at fold (<computer>@<node>:p too, fold's): ~ and ~/… its home, a
// relative one from the caller's session's folder when that runs at fold, else from its home
// (kumo, #4457). At another Iridium's, a path at a computer there stays whole (nodePath).
func (s *Server) pathAt(c caller, fold folder.Folder, p string) (string, error) {
	if name, path, ok := place.Split(p); ok {
		app, _, err := s.placeID(c, name)
		switch {
		case err != nil:
			return "", err
		case app != fold.App():
			return "", fmt.Errorf("%w: %s is at %s, not here", session.ErrBadRequest, p, name)
		}
		p = s.nodePath(app, name, path)
	}
	p = fold.Native(p)
	if fold.IsAbs(p) {
		return p, nil
	}
	if bm, cwd, ok := s.base(c); ok && bm == fold.App() {
		return fold.Join(cwd, p), nil
	}
	if p == "" || p == "." {
		p = "~"
	} else {
		p = fold.Native("~/" + p)
	}
	if p = fold.Native(p); fold.IsAbs(p) {
		return p, nil
	}
	return "", errWhole(p)
}

// placeOut is path at computer ("" this node's host) as an answer to c writes it: whole
// (placePrefix), so that what is answered is asked again as it is.
func (s *Server) placeOut(c caller, computer, path string) string {
	if path == "" {
		return path
	}
	// One at another Iridium's computer is whole already (nodeNames).
	if pre, _, ok := place.Split(path); ok && strings.Contains(pre, "@") && s.isNodeApp(computer) {
		return path
	}
	return place.Format(place.Place{App: computer, Path: path}, s.placePrefix)
}

// placePrefix is how a place at app id is prefixed (place.Format): "" this node's host
// host@<its name>, a node's host@<its name>, a computer here <its name>@<this node>; else id as
// it is (a place at the Iridium that called a turn: <computer>@<node>).
func (s *Server) placePrefix(id string) string {
	if id == "" {
		return place.At("", s.ownName())
	}
	if info, ok := s.gate().Endpoint(id); ok {
		if isNode(info) {
			return place.At("", cmp.Or(info.Name, id))
		}
		return place.At(cmp.Or(info.Name, id), s.ownName())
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
