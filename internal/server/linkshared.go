package server

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/gate"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Folder groups shared over a Link (docs/link.md "共享"): the Iridium that shares them (A) keeps
// them with its link to the other (B) and holds B to them here, as it answers B over the
// sessions connection (linkPeer.Shared, ReadShared); B asks for them for its pages
// (sharedRoutes). A group not shared is not there for B: not listed, and a channel of it read is
// one not found.

// sharedPage is how many messages a page of a shared channel has at most.
const sharedPage = 50

// checkGroups: each of gs is a folder group here.
func (s *Server) checkGroups(gs []int64) error {
	for _, g := range gs {
		if !s.guildThere(g) {
			return fmt.Errorf("groups: %d: no such folder group", g)
		}
	}
	return nil
}

// sharedLink is B's link as kept now (its groups changed since B connected).
func (p linkPeer) sharedLink() serverlink.Link {
	if l, ok := p.s.links.Get(p.l.ID); ok {
		return l
	}
	return serverlink.Link{ID: p.l.ID} // taken away: nothing shared
}

// sharedRows are the channels l shares, as listed here: not archived, in a folder group shared.
func (s *Server) sharedRows(ctx context.Context, l serverlink.Link) ([]api.Session, error) {
	if len(l.Groups) == 0 || s.m == nil {
		return nil, nil
	}
	list, err := s.m.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []api.Session
	for _, x := range list {
		if x.Channel && !x.Archived && x.Node == "" && l.Shares(x.Workspace) {
			out = append(out, x)
		}
	}
	return out, nil
}

// Shared: the folder groups B's link shares, there still, and the channels in them, each as
// much as B draws of it: its name, its kind of agent, when it last changed. Never a folder or an
// ID of another session here.
func (p linkPeer) Shared(ctx context.Context) (api.Shared, error) {
	s, l := p.s, p.sharedLink()
	out := api.Shared{Groups: []api.SharedGroup{}, Sessions: []api.Session{}}
	for _, g := range l.Groups {
		if w, err := s.st.Workspace(g); err == nil {
			out.Groups = append(out.Groups, api.SharedGroup{ID: g, Name: s.MaskText(w.Name)})
		}
	}
	rows, err := s.sharedRows(ctx, l)
	if err != nil {
		return out, err
	}
	for _, x := range rows {
		row := api.Session{ID: x.ID, Agent: x.Agent, Channel: true, Workspace: x.Workspace, Status: x.Status,
			Name: s.MaskText(x.Name), Title: s.MaskText(x.Title), UpdatedAt: x.UpdatedAt}
		for _, a := range x.Agents {
			row.Agents = append(row.Agents, api.ChannelAgent{Agent: a.Agent})
		}
		out.Sessions = append(out.Sessions, row)
	}
	return out, nil
}

// ReadShared: a page of channel id (its ID, or the unique start of one shared), if B's link
// shares its group; else as if there were none.
func (p linkPeer) ReadShared(ctx context.Context, id string, before int64) (api.SharedPage, error) {
	found, err := p.sharedChannel(ctx, id)
	if err != nil {
		return api.SharedPage{}, err
	}
	return p.s.sharedPage(found, before)
}

// sharedChannel is channel id (its ID, or the unique start of one) if B's link shares its group;
// else session.ErrNotFound, as for one not there.
func (p linkPeer) sharedChannel(ctx context.Context, id string) (string, error) {
	rows, err := p.s.sharedRows(ctx, p.sharedLink())
	if err != nil {
		return "", err
	}
	found := ""
	for _, x := range rows {
		if x.ID == id {
			return id, nil
		}
		if id != "" && strings.HasPrefix(x.ID, id) {
			if found != "" {
				return "", session.ErrNotFound // not one
			}
			found = x.ID
		}
	}
	if found == "" {
		return "", session.ErrNotFound
	}
	return found, nil
}

// SharedFile: file link ref, if channel id is shared with B and what was said there (as B reads
// it, sharedPage) names it; else as if there were none. No other file here is B's to read.
func (p linkPeer) SharedFile(ctx context.Context, id, ref string) (api.FileRef, []byte, error) {
	s := p.s
	found, err := p.sharedChannel(ctx, id)
	if err != nil || !files.IsLink(ref) || !s.namedIn(found, ref) {
		return api.FileRef{}, nil, cmp.Or(err, session.ErrNotFound)
	}
	return localSessions{s: s}.File(ctx, found, ref)
}

// namedIn: a message of channel ch as B reads it (sharedShown) names file link ref.
func (s *Server) namedIn(ch, ref string) bool {
	ms, err := s.ch.Search(ch, ref, 50)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(ms, func(m channel.Message) bool { return sharedShown(m) && slices.Contains(files.Links(m.Text), ref) })
}

// sharedShown: m is one B reads: what a person or an agent said, whole, not taken back.
func sharedShown(m channel.Message) bool {
	return (m.Kind == channel.KindUser || m.Kind == channel.KindSaid) && !m.D.Writing && !m.Gone
}

// sharedPage is a page of channel id's log as another Iridium reads it: what people and agents
// said there (not Iridium's own lines, asks, work, words still being written), the known values
// masked.
func (s *Server) sharedPage(id string, before int64) (api.SharedPage, error) {
	out := api.SharedPage{Messages: []api.SharedMessage{}}
	ms, err := s.ch.List(id, before, -1, sharedPage+1)
	if err != nil {
		return out, err
	}
	if len(ms) > sharedPage {
		ms, out.More = ms[1:], true
	}
	kinds := map[string]api.Agent{}
	for _, m := range ms {
		if !sharedShown(m) {
			continue
		}
		sm := api.SharedMessage{Seq: m.Seq, Who: s.MaskText(m.Name), Text: s.MaskText(plainAts(m.Text)), At: m.At, Files: s.files.LinkFiles(m.Text)}
		if sid, ok := store.SessionOfMember(m.Author); ok {
			k, seen := kinds[sid]
			if !seen {
				if row, ok := s.ss.Where(sid); ok {
					k = row.Agent
				}
				kinds[sid] = k
			}
			sm.Agent = cmp.Or(k, api.AgentClaude)
		}
		out.Messages = append(out.Messages, sm)
	}
	return out, nil
}

// plainAts is words with each <at …/> written in them as the name it calls (@name).
func plainAts(text string) string {
	parts := satori.SplitAts(text)
	for i := 1; i < len(parts); i += 2 {
		parts[i] = satori.Plain(satori.Parse(parts[i]), nil)
	}
	return strings.Join(parts, "")
}

// The reading side (B): what the Iridiums linked here share with it, for its pages.

// sharedRoutes: GET internal/shared, the Iridiums linked here that share any folder group with
// this one, each with what it shares; GET internal/shared/{node}/{id}, a page of one of their
// channels, read only. Who reads them (sharedReader): the people not guests, and their agents
// (kumo, 2026-12-07), which read only: they speak there only once A's people add them.
func (s *Server) sharedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/internal/shared", s.sharedReader(func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, s.sharedHere(r.Context()))
	}))
	// {node}: the Iridium by its name, an old name of it or its app ID (GET internal/nodes).
	mux.HandleFunc("GET /v1/internal/shared/{node}/{id}", s.sharedReader(func(w http.ResponseWriter, r *http.Request) {
		node, err := s.nodeRef(r.PathValue("node"))
		if err == nil && node == "" {
			err = fmt.Errorf("%w: %s is this one, which shares nothing with itself (GET internal/shared)", errNoNode, r.PathValue("node"))
		}
		if placeError(w, err) {
			return
		}
		var before int64
		if v := r.URL.Query().Get("before"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				refuse(w, http.StatusBadRequest, "bad_request", "before: a message's number")
				return
			}
			before = n
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		pg, err := s.far.Remote(node).ReadShared(ctx, r.PathValue("id"), before)
		if err != nil {
			s.error(w, err) // not shared: no_such_session, as for none there
			return
		}
		reply(w, http.StatusOK, pg)
	}))
	// A file a message of it names (SharedMessage.Files), as that Iridium gives it; thumb, the
	// same picture whole (none made here, as farFile).
	mux.HandleFunc("GET /v1/internal/shared/{node}/{id}/files/{ref}", s.sharedReader(s.sharedFile))
	mux.HandleFunc("GET /v1/internal/shared/{node}/{id}/files/{ref}/thumb", s.sharedReader(s.sharedFile))
}

// sharedFile serves file link {ref} that channel {id} of Iridium {node} names.
func (s *Server) sharedFile(w http.ResponseWriter, r *http.Request) {
	node, err := s.nodeRef(r.PathValue("node"))
	if err == nil && node == "" {
		err = fmt.Errorf("%w: %s is this one, which shares nothing with itself (GET internal/shared)", errNoNode, r.PathValue("node"))
	}
	if placeError(w, err) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	f, b, err := s.far.Remote(node).SharedFile(ctx, r.PathValue("id"), r.PathValue("ref"))
	if err != nil {
		s.fileError(w, err)
		return
	}
	if files.HTMLPreview(r) {
		files.ServeHTMLPreview(w, r, f.Name, bytes.NewReader(b))
		return
	}
	files.ServeGiven(w, r, f.Name, time.UnixMilli(f.Mtime), b)
}

// errSharedReader answers one that may not read what other Iridiums share.
var errSharedReader = errors.New("only the host and ir_web's logins not guests, and agents of their turns, read what linked Iridiums share")

// sharedReader lets through who reads what other Iridiums share with this one: what its people
// not guests see, they and their agents' ir (manager: an agent of a turn of theirs). Not a
// guest, an app, nor an agent of their turns.
func (s *Server) sharedReader(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.manager(callerOf(r)) {
			forbid(w, errSharedReader)
			return
		}
		h(w, r)
	}
}

// sharedHere is what each Iridium linked here (connected now) shares with this one, those that
// share nothing (or are older) left out; each asked at most a few seconds.
func (s *Server) sharedHere(ctx context.Context) []api.Shared {
	var apps []gate.EndpointInfo
	for _, info := range s.gate().Access().Endpoints {
		if isNode(info) {
			apps = append(apps, info)
		}
	}
	out := make([]*api.Shared, len(apps))
	var wg sync.WaitGroup
	for i, info := range apps {
		rm := s.far.Remote(info.ID)
		if !rm.Online() {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			sh, err := rm.Shared(cctx)
			if err != nil || len(sh.Groups) == 0 {
				return
			}
			sh.App, sh.Name, sh.Online = info.ID, info.Name, true
			if sh.Sessions == nil {
				sh.Sessions = []api.Session{}
			}
			out[i] = &sh
		}()
	}
	wg.Wait()
	list := []api.Shared{}
	for _, sh := range out {
		if sh != nil {
			list = append(list, *sh)
		}
	}
	return list
}
