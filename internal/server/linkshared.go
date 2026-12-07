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
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Folder groups shared over a Link (docs/link.md "共享"): the Iridium that shares them (A) keeps
// them with its link to the other (B) and holds B to them here, as it answers B over the
// sessions connection (linkPeer.Shared, ReadShared, SayShared); B asks for them for its pages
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

// SayShared: say, of one of B's people or agents, said in channel id if B's link shares its
// group (else session.ErrNotFound), as an app's login says it here: its author "<B>/<login>"
// (B the app it is here, whose), named "<who> · <B's name here>"; its @ wake the channel's
// agents as a person's words do, its turns counted to that login under B. Its words are kept as
// given. An agent is held to what it has read of the channel there (say.Seen, unseenShared).
func (p linkPeer) SayShared(ctx context.Context, id string, say api.SharedSay) (api.SharedSaid, error) {
	s := p.s
	found, err := p.sharedChannel(ctx, id)
	if err != nil {
		return api.SharedSaid{}, err
	}
	who := []rune(strings.TrimSpace(say.Who))
	switch {
	case strings.TrimSpace(say.Text) == "":
		return api.SharedSaid{}, fmt.Errorf("%w: an empty message", session.ErrBadRequest)
	case len(say.Text) > maxSharedSay:
		return api.SharedSaid{}, fmt.Errorf("%w: a message of at most %d bytes", session.ErrBadRequest, maxSharedSay)
	case say.Login == "" || len(say.Login) > 128 || strings.ContainsAny(say.Login, "/\x1f") || len(who) == 0:
		return api.SharedSaid{}, fmt.Errorf("%w: who says it: a login and a name", session.ErrBadRequest)
	}
	name := string(who[:min(len(who), 64)])
	whose := p.whose()
	author := whose + "/" + say.Login
	var missed []api.SharedMessage
	if say.Agent != "" {
		var behind bool
		missed, behind, err = s.unseenShared(found, author, name, say.Seen)
		if err != nil || behind {
			return api.SharedSaid{Behind: behind, Missed: missed}, err
		}
	}
	node := p.nodeName()
	u := satori.User{ID: author, Name: name + " · " + node}
	s.keepUsageName(api.Sender(whose, say.Login), u.Name)
	r, err := s.relay.Post(ctx, relay.Post{Channel: found, Text: say.Text, Given: say.Text, Quote: say.Quote,
		From: session.FromLogin(whose, say.Login, sourceTag(satori.Caller{AppName: node, LoginName: name})), User: u, Member: author,
		By: whose, Origin: gate.Identity{App: whose, Login: say.Login, Name: u.Name},
		May: func(string) error { return nil }}) // shared with B: its people and agents may wake those there
	if err != nil {
		return api.SharedSaid{}, err
	}
	return api.SharedSaid{Seq: r.Seq, Missed: missed}, nil
}

// maxSharedSay is the most a message said from another Iridium may hold.
const maxSharedSay = 256 << 10

// nodeName is what B is called here: its app's name, else the link's.
func (p linkPeer) nodeName() string {
	if p.l.App != "" {
		if info, ok := p.s.gate().Endpoint(p.l.App); ok && info.Name != "" {
			return info.Name
		}
	}
	return cmp.Or(p.sharedLink().Name, p.l.Name, "Iridium")
}

// unseenShared is what of channel ch, after message seen, an agent of B (author, named who) has
// not read as B reads it, not its own words (the newest page of them at most); behind: it may not
// speak before it has read them (docs/channels.md "发送检查"): more than relay.BehindMax, or one
// that names it.
func (s *Server) unseenShared(ch, author, who string, seen int64) (missed []api.SharedMessage, behind bool, err error) {
	rows, err := s.ch.Between(ch, seen, 0, 2000)
	if err != nil {
		return nil, false, err
	}
	rows = slices.DeleteFunc(rows, func(m channel.Message) bool { return !sharedShown(m) || m.Author == author })
	call := "@" + strings.ToLower(who)
	named := slices.ContainsFunc(rows, func(m channel.Message) bool {
		return strings.Contains(strings.ToLower(plainAts(m.Text)), call)
	})
	behind = named || len(rows) > relay.BehindMax
	missed = s.sharedMessages(rows[max(0, len(rows)-sharedPage):])
	return missed, behind, nil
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
	out.ID = id
	out.Messages = s.sharedMessages(ms)
	return out, nil
}

// sharedMessages are those of ms another Iridium reads (sharedShown), as it reads them.
func (s *Server) sharedMessages(ms []channel.Message) []api.SharedMessage {
	out := []api.SharedMessage{}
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
		out = append(out, sm)
	}
	return out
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
// channels; POST internal/shared/{node}/{id}, words said there. Who reads them and speaks there
// (sharedReader): the people not guests, and their agents (kumo, 2026-12-07); nothing there
// wakes them.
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
		// An agent has read it to the newest message: held to that as it speaks there.
		if c := callerOf(r); c.session != "" && before == 0 && len(pg.Messages) > 0 {
			s.sharedRead.note(c.session, node, cmp.Or(pg.ID, r.PathValue("id")), pg.Messages[len(pg.Messages)-1].Seq)
		}
		reply(w, http.StatusOK, pg)
	}))
	// Said there by one who reads it (kumo, 2026-12-07: a group shared is one to speak in too).
	mux.HandleFunc("POST /v1/internal/shared/{node}/{id}", s.sharedReader(s.sayShared))
	// A file a message of it names (SharedMessage.Files), as that Iridium gives it; thumb, the
	// same picture whole (none made here, as farFile).
	mux.HandleFunc("GET /v1/internal/shared/{node}/{id}/files/{ref}", s.sharedReader(s.sharedFile))
	mux.HandleFunc("GET /v1/internal/shared/{node}/{id}/files/{ref}/thumb", s.sharedReader(s.sharedFile))
}

// sayShared says {text, quote} in channel {id} of Iridium {node} (sayAt): an agent behind is
// refused 409 behind with what it missed (missed), which it has read then.
func (s *Server) sayShared(w http.ResponseWriter, r *http.Request) {
	var req api.SharedSend
	if !readJSON(w, r, &req) {
		return
	}
	said, err := s.sayAt(r.Context(), callerOf(r), r.PathValue("node"), r.PathValue("id"), req)
	if err != nil {
		s.error(w, err) // not shared: no_such_session, as for none there
		return
	}
	if said.Behind {
		reply(w, http.StatusConflict, struct {
			api.Error
			Missed []api.SharedMessage `json:"missed"`
		}{api.Error{Code: "behind", Message: behindText(said.Missed)}, said.Missed})
		return
	}
	reply(w, http.StatusOK, said)
}

// sayAt says req in channel id of Iridium ref (its name, an old name or its app ID) as c, one who
// reads what it shares (sharedReader): a person by its login and name; an agent (its session's)
// by "agent:<session>" and the name it goes by, held to what it has read there (sharedRead),
// which then counts all it was given with the answer as read.
func (s *Server) sayAt(ctx context.Context, c caller, ref, id string, req api.SharedSend) (api.SharedSaid, error) {
	node, err := s.nodeRef(ref)
	if err == nil && node == "" {
		err = fmt.Errorf("%w: %s is this one, which shares nothing with itself (GET internal/shared)", errNoNode, ref)
	}
	if err != nil {
		return api.SharedSaid{}, err
	}
	if strings.TrimSpace(req.Text) == "" {
		return api.SharedSaid{}, fmt.Errorf("%w: text: the words to say", session.ErrBadRequest)
	}
	say := api.SharedSay{Text: req.Text, Quote: req.Quote, Who: cmp.Or(c.Name, c.Login, gate.HostName), Login: c.ID()}
	if c.session != "" {
		say.Login, say.Agent = store.AgentMember(c.session), api.AgentClaude
		if row, ok := s.ss.Where(c.session); ok {
			say.Agent = cmp.Or(row.Agent, api.AgentClaude)
		}
		say.Who = cmp.Or(s.ch.Name(c.session), s.ch.Display(c.session), string(say.Agent))
		say.Seen = s.sharedRead.of(c.session, node, id)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	said, err := s.far.Remote(node).SayShared(ctx, id, say)
	if err != nil {
		return said, err
	}
	if c.session != "" {
		upTo := said.Seq
		for _, m := range said.Missed {
			upTo = max(upTo, m.Seq)
		}
		s.sharedRead.note(c.session, node, id, upTo)
	}
	return said, nil
}

// behindText tells an agent refused for what it has not read (missed) what to do.
func behindText(missed []api.SharedMessage) string {
	return fmt.Sprintf("not said: %d message(s) there you had not read, or one naming you (missed); read them, then say it again if it still fits", len(missed))
}

// sharedLines are messages ms as lines an agent reads: "#<seq> <who>: <words>".
func sharedLines(ms []api.SharedMessage) string {
	var b strings.Builder
	for _, m := range ms {
		fmt.Fprintf(&b, "#%d %s: %s\n", m.Seq, m.Who, m.Text)
	}
	return b.String()
}

// sharedRead is how far each agent here has read each channel another Iridium shares (by
// session, node and channel): the newest message of the last newest page it read there, or of
// what it was given as it spoke. Kept in memory: after a restart it reads again first.
type sharedRead struct {
	mu sync.Mutex
	m  map[sharedSpot]int64
}

type sharedSpot struct{ session, node, ch string }

// maxSharedRead is how many places sharedRead keeps; past it, it starts again.
const maxSharedRead = 4096

// note: session has read channel ch of node (as of) up to message seq.
func (r *sharedRead) note(session, node, ch string, seq int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil || len(r.m) >= maxSharedRead {
		r.m = map[sharedSpot]int64{}
	}
	k := r.spot(session, node, ch)
	r.m[k] = max(r.m[k], seq)
}

// of is how far session has read channel ch of node (ch its ID, or the unique start of one it
// read): 0, nothing.
func (r *sharedRead) of(session, node, ch string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.m[r.spot(session, node, ch)]
}

// spot is where session's reading of channel ch of node is kept: ch's own, else the one channel
// it read that ch is the start of.
func (r *sharedRead) spot(session, node, ch string) sharedSpot {
	k := sharedSpot{session, node, ch}
	if _, ok := r.m[k]; ok {
		return k
	}
	var found []sharedSpot
	for x := range r.m {
		if x.session == session && x.node == node && strings.HasPrefix(x.ch, ch) {
			found = append(found, x)
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return k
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
