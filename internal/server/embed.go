package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/pathsafe"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/satori"
)

// The files an agent's words show by path, ![caption](/path/to/file), linked as they are said
// (files.Service.Embed; docs/api.md "文件链接").

// embedWait is how long the files of one message are waited for, read from elsewhere.
const embedWait = 20 * time.Second

// embedded is what the words an agent last said became: told twice (as a message, then as its
// turn's reply), they are the same words, whatever became of the file between.
type embedded struct{ text, out string }

// embedSaid is text, said by session's agent in its turn, with its files linked here. ir: the
// Iridium (a link's ID) the turn was called from, whose places its words may name; "" this one.
func (s *Server) embedSaid(session, ir, text string) string {
	if !strings.Contains(text, "![") {
		return text
	}
	if last, ok := s.embeds.Load(session); ok {
		if e := last.(embedded); e.text == text || e.out == text {
			return e.out
		}
	}
	c := caller{Identity: gate.HostIdentity, agent: true, session: session, calledBy: ir}
	if o, ok := s.actsAs(session); ok {
		c.Identity = o
	}
	out := s.embedFor(context.Background(), c, text)
	s.embeds.Store(session, embedded{text, out})
	return out
}

// embedFor is text, said by the agent of session c.session, with its files linked here: a path
// with no place is at the computer the session runs at. Of a session another Iridium runs, that
// one linked them (sessions.Peer.Embed, embedBody there): its links are read from there. Words it
// wrote while it told none (its restart) are in its record by path: it links them now.
func (s *Server) embedFor(ctx context.Context, c caller, text string) string {
	ctx, cancel := context.WithTimeout(ctx, embedWait)
	defer cancel()
	if s.farRuns(c.session) {
		if files.ShowsPath(text) {
			out, err := s.far.Remote(s.far.Far(c.session)).EmbedSaid(ctx, c.session, text)
			if err != nil {
				s.logf("server: %s shows files by path, not linked there: %v", c.session, err)
			} else {
				text = out
			}
		}
		for _, ref := range files.Links(text) {
			if _, here := s.files.LinkSession(ref); here {
				continue
			}
			l, err := s.linkOfFar(ctx, c.session, ref)
			if err != nil {
				s.logf("server: %s shows ir:%s: %v", c.session, ref, err)
				continue
			}
			text = strings.ReplaceAll(text, "ir:"+ref, l.Link)
		}
		return text
	}
	out, failed := s.files.EmbedWith(c.session, text, func(p string) (api.FileLink, error) {
		if _, _, whole := place.Split(p); whole {
			return s.linkPlace(ctx, c, p)
		}
		pa := localAt(s.ownPlace(c))
		if pa.Kind == placeHere {
			return s.linkEmbedHere(c, p)
		}
		return s.linkAt(ctx, c, pa, p)
	})
	if len(failed) > 0 && c.session != "" && s.relay != nil {
		s.noteEmbedFailed(c.session, failed)
	}
	return out
}

func (s *Server) linkEmbedHere(c caller, path string) (api.FileLink, error) {
	if s.ownPlace(c) != "" {
		if err := s.usesComputer(c, gate.HostID); err != nil {
			return api.FileLink{}, err
		}
	}
	hp, err := s.hostPath(c, path)
	if err != nil {
		return api.FileLink{}, err
	}
	return s.files.LinkEmbed(c.session, hp)
}

func (s *Server) noteEmbedFailed(session string, failed []files.EmbedFailure) {
	seen := make(map[string]bool, len(failed))
	var parts []string
	for _, f := range failed {
		if seen[f.Path] {
			continue
		}
		seen[f.Path] = true
		parts = append(parts, f.Path+" ("+embedErrReason(f.Err)+")")
		if len(parts) == 4 {
			break
		}
	}
	if len(parts) > 0 {
		s.relay.Note(session, assemble.EmbedFailed(parts))
	}
}

func embedErrReason(err error) string {
	switch {
	case errors.Is(err, pathsafe.ErrDenied), errors.Is(err, pathsafe.ErrOutside):
		return "path blocked"
	case errors.Is(err, os.ErrNotExist):
		return "file not found"
	case errors.Is(err, files.ErrTooLarge):
		return "file too large"
	case errors.Is(err, files.ErrNotFile):
		return "not a regular file"
	default:
		return "unavailable"
	}
}

// embedBody has the words r sends, an agent's ir's message.create or message.update, with their
// files linked (embedFor), before it is served here or sent on to the Iridium its channel is at.
func (s *Server) embedBody(r *http.Request) {
	c := callerOf(r)
	if c.session == "" || r.Method != http.MethodPost || r.Body == nil || r.URL.Path != "/v1/message.create" && r.URL.Path != "/v1/message.update" {
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, satori.MaxBody))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(b), r.Body)) // past MaxBody: for its handler to refuse
	var m, d map[string]json.RawMessage
	if err != nil || !bytes.Contains(b, []byte("![")) || json.Unmarshal(b, &m) != nil {
		return
	}
	embed := func(o map[string]json.RawMessage, key string) {
		var text string
		if json.Unmarshal(o[key], &text) == nil && text != "" {
			o[key], _ = json.Marshal(s.embedFor(r.Context(), c, text))
		}
	}
	embed(m, "content")
	if json.Unmarshal(m["_data"], &d) == nil && d != nil {
		embed(d, "text")
		m["_data"], _ = json.Marshal(d)
	}
	setJSON(r, m)
}
