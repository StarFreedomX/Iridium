package server

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
)

// What of another Iridium's channels is read here through its link (docs/link.md "重新设计"):
// the faces of its users and channels, the files its messages name. Each is asked of it with this
// one's TOKEN there (link.Client), by one here who reads what it shares (manager).

// ---- faces ----

// nodeFacePath is a face another Iridium names by a path of its own: a person's (gate.AvatarPrefix),
// a channel's or an agent's, an app's login's, a role's, its own; nothing else of it is asked.
var nodeFacePath = regexp.MustCompile(`^(?:/_ir/avatar/[^/]+|/v1/internal/channels/[^/]+/avatar|/v1/internal/apps/[^/]+/logins/[^/]+/avatar|/v1/internal/roles/[^/]+/avatar|/v1/internal/face)$`)

// nodeFaceURL is face src, a path at Iridium app, as an address here (GET internal/nodes/{app}/
// avatar?src=…, nodeAvatarGet), src's version (v) its own; any other face (none, a data: URL, a
// glyph) as it is.
func nodeFaceURL(app, src string) string {
	if !strings.HasPrefix(src, "/") || strings.HasPrefix(src, "//") {
		return src
	}
	u, err := url.Parse(src)
	if err != nil {
		return src
	}
	q := url.Values{"src": {src}}
	if v := u.Query().Get("v"); v != "" {
		q.Set("v", v)
	}
	return "/v1/internal/nodes/" + url.PathEscape(app) + "/avatar?" + q.Encode()
}

// faces makes each face in v (an "avatar" field) of Iridium app one here (nodeFaceURL).
func (n nodeIDs) faces(v any) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			n.faces(e)
		}
	case map[string]any:
		for k, e := range x {
			if t, ok := e.(string); ok && k == "avatar" {
				x[k] = nodeFaceURL(n.app, t)
				continue
			}
			n.faces(e)
		}
	}
}

// nodeAvatarGet is GET internal/nodes/{node}/avatar?src=: face src (a path of its, nodeFacePath)
// of Iridium node (its name, an old name or its app ID), read there and kept here (nodeFace).
func (s *Server) nodeAvatarGet(w http.ResponseWriter, r *http.Request) {
	if !s.manager(callerOf(r)) {
		forbid(w, errSharedGuest)
		return
	}
	app, err := s.nodeRef(r.PathValue("node"))
	if err == nil && app == "" {
		err = errNoNode
	}
	if placeError(w, err) {
		return
	}
	s.nodeAvatar(w, r, app, r.URL.Query().Get("src"))
}

// nodeAvatar serves face src of Iridium app to one who reads what it shares.
func (s *Server) nodeAvatar(w http.ResponseWriter, r *http.Request, app, src string) {
	if !s.manager(callerOf(r)) {
		forbid(w, errSharedGuest)
		return
	}
	img, v, ok := s.nodeFace(r.Context(), app, src)
	if !ok {
		refuse(w, http.StatusNotFound, "not_found", "no avatar")
		return
	}
	serveFace(w, r, img, v)
}

// nodeFace is face src of Iridium app (a path of its, nodeFacePath): kept here by its path, read
// there again when its version (src's v) is another, or none is given; not connected, the one
// kept. ok false: none (there, or here as it is not connected).
func (s *Server) nodeFace(ctx context.Context, app, src string) (img []byte, v string, ok bool) {
	u, err := url.Parse(src)
	if err != nil || !nodeFacePath.MatchString(u.EscapedPath()) || slices.ContainsFunc(strings.Split(u.Path, "/"), func(p string) bool { return p == "." || p == ".." }) {
		return nil, "", false
	}
	q := u.Query()
	want, of := q.Get("v"), q.Get("of")
	ask := url.Values{}
	if of != "" {
		ask.Set("of", of)
	}
	if want != "" {
		ask.Set("v", want)
	}
	there := u.EscapedPath()
	if e := ask.Encode(); e != "" {
		there += "?" + e
	}
	key := "nodeface:" + app + ":" + u.EscapedPath() + "?of=" + of
	had, hv, found, _ := s.st.Avatar(key)
	if found && want != "" && hv == want {
		return had, hv, true
	}
	if id, linked := s.linkc.Of(app); linked && s.linkc.Online(id) {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		got, err := s.linkc.Image(cctx, id, there)
		cancel()
		switch {
		case err == nil && got == nil:
			if found {
				_ = s.st.DeleteAvatar(key)
			}
			return nil, "", false
		case err == nil && isFace(got):
			sum := sha256.Sum256(got)
			v := cmp.Or(want, hex.EncodeToString(sum[:6]))
			if err := s.st.PutAvatar(key, got, v); err != nil {
				s.logf("server: a face of %s: %v", app, err)
			}
			return got, v, true
		}
	}
	return had, hv, found
}

// isFace: img is a picture (an SVG one too).
func isFace(img []byte) bool {
	return strings.HasPrefix(http.DetectContentType(img), "image/") || bytes.HasPrefix(bytes.TrimSpace(img), []byte("<svg"))
}

// ---- files ----

// nodeRefOK is a file's ref another Iridium may name (a link's id, a file's ref there): nothing of
// a path in it.
var nodeRefOK = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// nodeFile serves file {ref} ("<node>/<ref>": a file link a message of another Iridium's channel
// names, ir:<node>/<link>, or a file a message of it carries, uploaded there) of channel {id}
// ("<node>/<channel>") as that Iridium gives it
// (sub: "", the file; "thumb"; "info"): read there by this one's link, to one who reads what it
// shares. False: {id} is no other Iridium's channel.
func (s *Server) nodeFile(w http.ResponseWriter, r *http.Request, sub string) bool {
	app, ch, ok := s.remoteID(r.PathValue("id"))
	if !ok {
		return false
	}
	if !s.manager(callerOf(r)) {
		forbid(w, errSharedGuest)
		return true
	}
	ref := r.PathValue("ref")
	at, link, cut := strings.Cut(ref, "/")
	if !cut || at != app || !nodeRefOK.MatchString(link) {
		s.fileError(w, files.ErrNoRef)
		return true
	}
	id, linked := s.linkc.Of(app)
	if !linked {
		placeError(w, errNoNode)
		return true
	}
	path := "/v1/internal/sessions/" + url.PathEscape(ch) + "/files/" + link
	if sub != "" {
		path += "/" + sub
	}
	if r.URL.RawQuery != "" {
		path += "?" + r.URL.RawQuery
	}
	resp, err := s.linkc.Fetch(r.Context(), id, path, r.Header)
	if errors.Is(err, serverlink.ErrOffline) {
		placeError(w, errOffline)
		return true
	}
	if err != nil {
		s.error(w, err)
		return true
	}
	defer resp.Body.Close()
	if sub == "info" && resp.StatusCode == http.StatusOK {
		var f api.FileRef
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&f); err != nil {
			s.error(w, err)
			return true
		}
		// As named here.
		f = nodeFileHere(app, f)
		f.Ref = ref
		if files.IsLink(link) {
			f.Path = "ir:" + ref
		}
		reply(w, http.StatusOK, f)
		return true
	}
	h := w.Header()
	for _, k := range []string{"Content-Type", "Content-Length", "Content-Range", "Content-Disposition", "Content-Security-Policy",
		"Accept-Ranges", "Last-Modified", "ETag", "Cache-Control", "X-Content-Type-Options"} {
		if v := resp.Header.Values(k); len(v) > 0 {
			h[k] = v
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
	return true
}

// ---- an agent's state ----

// nodeSession serves GET internal/sessions/{id} (sub "") or …/{id}/quota (sub "quota") of {id},
// "<node>/<session>": an agent of a channel another Iridium shares with this one, as that one gives
// it to another Iridium (linkReads: its state as a guest of the channel sees it, the quota of
// the account it runs under), read there by this one's link, to one who reads what it shares;
// a state's id and node as named here. False: {id} is of no node.
func (s *Server) nodeSession(w http.ResponseWriter, r *http.Request, sub string) bool {
	app, sid, ok := s.remoteID(r.PathValue("id"))
	if !ok {
		return false
	}
	if !s.manager(callerOf(r)) {
		forbid(w, errSharedGuest)
		return true
	}
	id, linked := s.linkc.Of(app)
	if !linked {
		placeError(w, errNoNode)
		return true
	}
	path := "/v1/internal/sessions/" + url.PathEscape(sid)
	if sub != "" {
		path += "/" + sub
	}
	if r.URL.RawQuery != "" {
		path += "?" + r.URL.RawQuery
	}
	resp, err := s.linkc.Fetch(r.Context(), id, path, nil)
	if errors.Is(err, serverlink.ErrOffline) {
		placeError(w, errOffline)
		return true
	}
	if err != nil {
		s.error(w, err)
		return true
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		s.error(w, err)
		return true
	}
	if sub == "" && resp.StatusCode == http.StatusOK {
		var st api.SessionState
		if err := json.Unmarshal(body, &st); err != nil {
			s.error(w, err)
			return true
		}
		// As named here: its id, the node it is on; nothing of a place there.
		st.ID, st.Node, st.Computer, st.Cwd, st.WorkChannel = r.PathValue("id"), app, "", "", ""
		reply(w, http.StatusOK, st)
		return true
	}
	w.Header().Set("Content-Type", cmp.Or(resp.Header.Get("Content-Type"), "application/json"))
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
	return true
}
