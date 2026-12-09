package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/folder"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/sessions"
)

// A computer of the Iridium that called an agent's turn (B), for ir cp between it and here (kumo,
// 2026-12-09: 远端和本地一样): at the Iridium that runs the agent (A), a folder over B's file
// routes, each call sent on as toCaller sends (irAt), so that B answers it as the person its
// turn is for (linkAgent, turnOf); at B, those routes, for such an agent alone, at a computer
// there alone (linkedAt).

// callerFolder is computer name at the Iridium that called c's turn, when that is another
// (route.Call.Ir) and name is that one's (elsewhere): a folder there, read and written through
// its file routes (callerFiles).
func (s *Server) callerFolder(c caller, name string) (folder.Folder, bool) {
	if c.session == "" || !c.byAgent() || s.ir == nil || !s.elsewhere(name) {
		return nil, false
	}
	call, ok := s.route.WorkChannel(c.session)
	if !ok || call.Ir == "" || !s.ir.Takes(call.Ir, sessions.TakesIr) {
		return nil, false
	}
	return folder.Node(name, callerFiles{s: s, ir: call.Ir, session: c.session, name: name}, nil), true
}

// callerFiles is computer name at the Iridium ir (a link here) as session's agent reaches it
// there: folder.Far and FarWriter over its routes.
type callerFiles struct {
	s       *Server
	ir      string
	session string
	name    string
}

// do asks route of that Iridium for the file at path there, with q and body (size bytes): its
// answer's body, or its refusal (callerAnswer).
func (x callerFiles) do(ctx context.Context, method, route, path string, q url.Values, body io.Reader, size int64) ([]byte, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("path", x.name+":"+path)
	req, err := http.NewRequestWithContext(ctx, method, "http://ir/v1/internal/"+route+"?"+q.Encode(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	w := &bufWriter{h: http.Header{}}
	if !x.s.ir.Serve(w, req, x.ir, x.session) {
		return nil, errors.New("the Iridium this turn was called from takes none of it now")
	}
	if w.code == 0 {
		w.code = http.StatusOK
	}
	if w.code >= 300 {
		return nil, callerRefusal(w.code, w.b.Bytes())
	}
	return w.b.Bytes(), nil
}

func (x callerFiles) FolderList(ctx context.Context, path string) (api.DirListing, error) {
	b, err := x.do(ctx, http.MethodGet, "files", path, nil, nil, 0)
	if err != nil {
		return api.DirListing{}, err
	}
	var l api.DirListing
	if err := json.Unmarshal(b, &l); err != nil {
		return api.DirListing{}, err
	}
	l.Path = strings.TrimPrefix(l.Path, x.name+":")
	return l, nil
}

func (x callerFiles) FolderStat(ctx context.Context, path string) (api.DirEntry, error) {
	b, err := x.do(ctx, http.MethodGet, "files/stat", path, nil, nil, 0)
	if err != nil {
		return api.DirEntry{}, err
	}
	var e api.DirEntry
	return e, json.Unmarshal(b, &e)
}

func (x callerFiles) FolderRead(ctx context.Context, path string, offset, length int64) ([]byte, error) {
	q := url.Values{"offset": {strconv.FormatInt(offset, 10)}, "length": {strconv.FormatInt(length, 10)}}
	return x.do(ctx, http.MethodGet, "files/read", path, q, nil, 0)
}

func (x callerFiles) FolderWrite(ctx context.Context, path string, r io.Reader, size int64) error {
	q := url.Values{"size": {strconv.FormatInt(size, 10)}}
	_, err := x.do(ctx, http.MethodPut, "files/write", path, q, r, size)
	return err
}

func (x callerFiles) FolderMkdir(ctx context.Context, path string) error {
	_, err := x.do(ctx, http.MethodPost, "files/mkdir", path, nil, nil, 0)
	return err
}

// bufWriter keeps an answer whole: its status and body.
type bufWriter struct {
	h    http.Header
	code int
	b    bytes.Buffer
}

func (w *bufWriter) Header() http.Header { return w.h }
func (w *bufWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
}
func (w *bufWriter) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.b.Write(p)
}
func (w *bufWriter) Flush() {}

// callerAnswer is a refusal of the Iridium that called the turn, given on as it said it
// (folderError): its status, its body; nothing there is fs.ErrNotExist.
type callerAnswer struct {
	code     int
	body     []byte
	msg      string
	notExist bool
}

func (e *callerAnswer) Error() string { return e.msg }
func (e *callerAnswer) Is(t error) bool {
	return t == fs.ErrNotExist && e.notExist
}

func callerRefusal(code int, body []byte) error {
	var a api.Error
	_ = json.Unmarshal(body, &a)
	msg := a.Message
	if msg == "" {
		msg = fmt.Sprintf("%d %s", code, strings.TrimSpace(string(body)))
	}
	return &callerAnswer{code: code, body: body, msg: msg, notExist: code == http.StatusUnprocessableEntity && (a.Code == "no_such_path" || a.Code == "no_such_file")}
}

// callerRefused answers err as the Iridium that called the turn did, if it is its refusal.
func callerRefused(w http.ResponseWriter, err error) bool {
	var a *callerAnswer
	if !errors.As(err, &a) {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(a.code)
	_, _ = w.Write(a.body)
	return true
}

// linkedAt lets h through for an agent another Iridium runs for this one, its ir sent on from
// there (linkAgent), at a computer here (its path's name:): what such an agent reaches of this
// one's files, as the person its turn is for (folderAt's usesComputer), never this one's own.
func (s *Server) linkedAt(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := callerOf(r)
		if c.linked == "" || c.session == "" {
			refuse(w, http.StatusForbidden, "no_permission", "for an agent another Iridium runs, sent on from there")
			return
		}
		p := r.URL.Query().Get("path")
		if !s.computerHere(p) {
			name, _, _ := place.Split(p)
			refuse(w, http.StatusUnprocessableEntity, "no_such_computer", fmt.Sprintf("no such computer here: %q (name:path). %s", name, s.termPlaces(c)))
			return
		}
		h(w, r)
	}
}

// fileStat is GET /v1/internal/files/stat?path: what is at a computer's path (linkedAt).
func (s *Server) fileStat(w http.ResponseWriter, r *http.Request) {
	fold, p := s.folderPlace(w, r, r.URL.Query().Get("path"))
	if fold == nil {
		return
	}
	e, err := fold.Stat(r.Context(), p)
	if err != nil {
		s.folderError(w, err)
		return
	}
	reply(w, http.StatusOK, e)
}

// fileRead is GET /v1/internal/files/read?path&offset&length: length bytes (at most
// sessions.MaxFolderRead) of a computer's file from offset, fewer at its end (linkedAt).
func (s *Server) fileRead(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, err1 := strconv.ParseInt(q.Get("offset"), 10, 64)
	length, err2 := strconv.ParseInt(q.Get("length"), 10, 64)
	if err1 != nil || err2 != nil || offset < 0 || length < 0 || length > sessions.MaxFolderRead {
		fail(w, http.StatusBadRequest, fmt.Sprintf("offset, and length up to %d", sessions.MaxFolderRead))
		return
	}
	fold, p := s.folderPlace(w, r, q.Get("path"))
	if fold == nil {
		return
	}
	f, err := fold.Open(r.Context(), p)
	if err != nil {
		s.folderError(w, err)
		return
	}
	defer f.Close()
	b := make([]byte, length)
	n, err := f.ReadAt(b, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		s.folderError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(b[:n])
}

// fileWrite is PUT /v1/internal/files/write?path&size: a new file at a computer's path, of the
// body's size bytes, never over one (folder.Folder's Write; linkedAt).
func (s *Server) fileWrite(w http.ResponseWriter, r *http.Request) {
	size, err := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	if err != nil || size < 0 {
		fail(w, http.StatusBadRequest, "size")
		return
	}
	fold, p := s.folderPlace(w, r, r.URL.Query().Get("path"))
	if fold == nil {
		return
	}
	if most := fold.WriteMax(); most > 0 && size > most {
		fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("%d bytes: to that computer at most %d (its Iridium is older)", size, most))
		return
	}
	if err := fold.Write(r.Context(), p, r.Body, size); err != nil {
		s.folderError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fileMkdir is POST /v1/internal/files/mkdir?path: a folder made at a computer's path, its
// parent there (linkedAt).
func (s *Server) fileMkdir(w http.ResponseWriter, r *http.Request) {
	fold, p := s.folderPlace(w, r, r.URL.Query().Get("path"))
	if fold == nil {
		return
	}
	if err := fold.Mkdir(r.Context(), p); err != nil {
		s.folderError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
