package files

import (
	"cmp"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Codex's own visualizations: a reply's line \ue200visualize\ue202{"path":…,"title":…}\ue201 names an
// HTML file Codex wrote under <its home>/visualizations/<date>/<thread>/. Read, the line is an
// inline file link, ![title](ir:id), to a snapshot of the file (links.go: copied once, its id the
// same after a restart); the transcript is not changed. Only the session's own thread's files are
// taken. links/visualizations/<ref> keeps the snapshot last taken of a session's path: given once
// the file is gone. A line that gives nothing is a link to nothing (struck, "文件不可用"): the
// marker and its path never show, nor a line still being written.

const visualizationMarker = "\ue200visualize\ue202"

// visualizationFresh is how long a file found is taken as unchanged: a message is read on every
// update while it is written, and pages of history again and again.
const visualizationFresh = 2 * time.Second

// noLink is an id no link has: a marker that gives nothing links to it.
const noLink = "aaaaaaaaaa"

var (
	visualizationLine = regexp.MustCompile(`(?m)^[\t ]*` + visualizationMarker + `([^\r\n]*)\r?$`)
	visualizationPath = regexp.MustCompile(`^\d{4}/\d{2}/\d{2}/([0-9a-fA-F-]{36})/[^/\\:]+(?i:\.html?)$`)
)

// seenVisualization is what a session's marker of a path gave, and when the file was looked at.
type seenVisualization struct {
	id          string // "" none
	size, mtime int64  // the file's then; size -1: it was gone
	at          time.Time
}

// snapshotJob is a snapshot being taken: those who want the same one wait for it, not for others.
type snapshotJob struct {
	done chan struct{}
	l    link
	err  error
}

// VisualizationText is text with its Codex visualization markers, outside fenced code, as inline
// file links.
func (s *Service) VisualizationText(session, text string) string {
	if !strings.Contains(text, visualizationMarker) {
		return text
	}
	var out strings.Builder
	at := 0
	for _, span := range fence.FindAllStringIndex(text, -1) {
		out.WriteString(s.visualizationLines(session, text[at:span[0]], false))
		out.WriteString(text[span[0]:span[1]])
		at = span[1]
	}
	out.WriteString(s.visualizationLines(session, text[at:], true))
	return out.String()
}

// visualizationLines is prose with its marker lines as links; last: prose ends the text, and a
// marker line at its end not yet closed is still being written.
func (s *Service) visualizationLines(session, prose string, last bool) string {
	var out strings.Builder
	at := 0
	for _, m := range visualizationLine.FindAllStringSubmatchIndex(prose, -1) {
		out.WriteString(prose[at:m[0]])
		at = m[1]
		body := strings.TrimRight(prose[m[2]:m[3]], "\t ")
		closed := strings.HasSuffix(body, "\ue201")
		if !closed && last && m[1] == len(prose) {
			continue
		}
		var ref struct{ Path, Title string }
		if len(body) > 4096 || json.Unmarshal([]byte(strings.TrimSuffix(body, "\ue201")), &ref) != nil {
			ref.Path, ref.Title = "", ""
		}
		title := strings.Join(strings.Fields(ref.Title), " ")
		if title == "" && ref.Path != "" {
			title = strings.TrimSuffix(filepath.Base(ref.Path), filepath.Ext(ref.Path))
		}
		title = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(cmp.Or(title, "visualization"))
		out.WriteString("\n![" + title + "](ir:" + cmp.Or(s.visualization(session, ref.Path), noLink) + ")\n")
	}
	out.WriteString(prose[at:])
	return out.String()
}

// visualization is the id of the snapshot of the file at path, a marker's in session; "" none.
func (s *Service) visualization(session, path string) string {
	if s.o.CodexThread == nil || !filepath.IsAbs(path) {
		return ""
	}
	home, thread := s.o.CodexThread(session)
	if home == "" || thread == "" {
		return ""
	}
	root := filepath.Join(home, "visualizations")
	path = filepath.Clean(path)
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return ""
	}
	if m := visualizationPath.FindStringSubmatch(filepath.ToSlash(rel)); m == nil || !strings.EqualFold(m[1], thread) {
		return ""
	}
	key := session + "\x00" + path
	s.mu.Lock()
	seen, ok := s.seenViz[key]
	s.mu.Unlock()
	if ok && time.Since(seen.at) < visualizationFresh {
		return seen.id
	}
	now := seenVisualization{size: -1, at: time.Now()}
	if f, info, err := openVisualization(root, rel); err != nil {
		now.id = s.lastVisualization(session, path)
	} else {
		now.size, now.mtime = info.Size(), info.ModTime().UnixNano()
		if ok && seen.id != "" && seen.size == now.size && seen.mtime == now.mtime {
			now.id = seen.id
		} else if l, err := s.snapshot(session, path, info, f); err == nil {
			now.id = l.ID
		} else {
			s.o.Logf("files: visualization snapshot: %v", err)
		}
		f.Close()
	}
	s.mu.Lock()
	s.seenViz[key] = now
	s.mu.Unlock()
	return now.id
}

// openVisualization opens rel under root, no part of it a link, a regular file of at most
// maxHTMLPreview.
func openVisualization(root, rel string) (*os.File, os.FileInfo, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil, err
	}
	defer r.Close()
	dir := filepath.Dir(rel)
	// No linked date or thread directory, even to another in-scope thread.
	for p := dir; p != "."; p = filepath.Dir(p) {
		if info, err := r.Lstat(p); err != nil || !info.IsDir() {
			return nil, nil, ErrNoRef
		}
	}
	scope, err := r.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer scope.Close()
	name := filepath.Base(rel)
	if info, err := scope.Lstat(name); err != nil || !info.Mode().IsRegular() {
		return nil, nil, ErrNotFile
	}
	f, err := scope.Open(name)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxHTMLPreview {
		f.Close()
		return nil, nil, ErrNotFile
	}
	return f, info, nil
}

// snapshot is the link of the file at path as info has it, read from f: the one taken already, or
// taken now, under no lock; only those who want the same snapshot wait for it.
func (s *Service) snapshot(session, path string, info os.FileInfo, f io.Reader) (link, error) {
	if l, ok := s.sameLink(session, path, info.Size(), info.ModTime().UnixNano()); ok {
		return l, nil
	}
	id := s.linkIDOf(session, path, info.Size(), info.ModTime().UnixNano())
	s.mu.Lock()
	if j := s.snapshots[id]; j != nil {
		s.mu.Unlock()
		<-j.done
		return j.l, j.err
	}
	j := &snapshotJob{done: make(chan struct{})}
	s.snapshots[id] = j
	s.mu.Unlock()
	j.l, j.err = s.newLink(session, path, filepath.Base(path), info.Size(), info.ModTime().UnixNano(), io.LimitReader(f, info.Size()))
	if j.err == nil {
		j.err = s.keepVisualization(session, path, j.l.ID)
	}
	s.mu.Lock()
	delete(s.snapshots, id)
	s.mu.Unlock()
	close(j.done)
	return j.l, j.err
}

func (s *Service) visualizationIndex(session, path string) string {
	return filepath.Join(s.linkDir(), "visualizations", s.ref(session, path))
}

// keepVisualization records id as the snapshot last taken of path in session.
func (s *Service) keepVisualization(session, path, id string) error {
	p := s.visualizationIndex(session, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return writeAtomic(p, []byte(id))
}

// lastVisualization is the snapshot last taken of path in session, if it is still given; "" none.
func (s *Service) lastVisualization(session, path string) string {
	b, err := os.ReadFile(s.visualizationIndex(session, path))
	if err != nil {
		return ""
	}
	l, err := s.linkOf(strings.TrimSpace(string(b)))
	if err != nil || l.Session != session || l.Path != path {
		return ""
	}
	if _, err := s.given(l); err != nil {
		return ""
	}
	return l.ID
}
