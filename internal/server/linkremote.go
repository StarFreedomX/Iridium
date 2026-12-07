package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/relay"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Channels across a Link (docs/node.md "目标", docs/link.md "共享"): the Iridium that shares
// folder groups (A) answers the other's (B's) Satori calls of them over the link's sessions
// connection, and sends it their events; at B their ids are "<node>/<id>" (node: A's app ID
// there), its lists have them after its own, and it keeps their rows and its people's read
// places.

// ---- A: what another Iridium asks of what is shared with it ----

// linkSatoriMay are the Satori methods another Iridium may call here: reading the channels and
// groups shared with it, words and reactions in them. No channel made, changed or taken away, no
// member's change. Every other is refused.
var linkSatoriMay = map[string]bool{
	"channel.get": true, "channel.list": true, "guild.get": true, "guild.list": true,
	"guild.member.get": true, "guild.member.list": true,
	"message.create": true, "message.get": true, "message.list": true, "message.update": true, "message.delete": true,
	"reaction.create": true, "reaction.delete": true, "reaction.clear": true, "reaction.list": true,
}

// linkWrites are those of them that say or change something: the first makes its caller's row
// (linkUser); reading makes none.
var linkWrites = map[string]bool{
	"message.create": true, "message.update": true, "message.delete": true,
	"reaction.create": true, "reaction.delete": true, "reaction.clear": true,
}

// linkShares: link shares the folder group guild says (caller.link's one check, enters).
func (s *Server) linkShares(link string, guild func() (int64, bool)) bool {
	if s.links == nil {
		return false
	}
	l, ok := s.links.Get(link)
	if !ok {
		return false
	}
	g, ok := guild()
	return ok && l.Shares(g)
}

// Satori answers call as this Iridium's Satori would, for the link: its one check at the entry
// (a channel or group it names is in a group shared with B), then the method as any caller's,
// that caller one who sees only what the link shares (caller.link). Refused, as Satori refuses.
func (p linkPeer) Satori(ctx context.Context, call sessions.SatoriCall) (sessions.SatoriReply, error) {
	if p.s.sat == nil {
		return sessions.SatoriReply{}, fmt.Errorf("%w: no Satori here", session.ErrNotLive)
	}
	r, err := p.satori(ctx, call)
	if err != nil {
		r.Status, r.Code, r.Message = p.s.sat.Refusal(err)
		r.Body = nil
	}
	return r, nil
}

func (p linkPeer) satori(ctx context.Context, call sessions.SatoriCall) (sessions.SatoriReply, error) {
	s := p.s
	var out sessions.SatoriReply
	if !linkSatoriMay[call.Method] {
		return out, &satori.Error{Status: http.StatusForbidden, Code: "no_permission", Message: call.Method + ": not for another Iridium"}
	}
	if !linkLogin(call.Login) || strings.TrimSpace(call.Who) == "" {
		return out, fmt.Errorf("%w: who calls: a login and a name", session.ErrBadRequest)
	}
	body := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(call.Body)) > 0 && json.Unmarshal(call.Body, &body) != nil {
		return out, fmt.Errorf("%w: the body: a JSON object", session.ErrBadRequest)
	}
	str := func(k string) (string, bool) {
		raw, ok := body[k]
		var v string
		return v, ok && json.Unmarshal(raw, &v) == nil
	}
	ch := ""
	if id, ok := str("channel_id"); ok {
		found, err := p.sharedChannel(ctx, id)
		if err != nil {
			return out, err
		}
		ch = found
		body["channel_id"], _ = json.Marshal(found)
	}
	if id, ok := str("guild_id"); ok {
		g, err := strconv.ParseInt(id, 10, 64)
		if err != nil || !p.sharedLink().Shares(g) {
			return out, &satori.Error{Status: http.StatusUnprocessableEntity, Code: "no_such_guild", Message: "no guild " + id}
		}
	}
	u, err := p.linkUser(call, linkWrites[call.Method])
	if err != nil {
		return out, err
	}
	c := p.caller(u, ch)
	out.Member, out.Name = u.Member, c.Name
	// Only its own words, changed or taken back: its member's.
	if call.Method == "message.update" || call.Method == "message.delete" {
		if id, _ := str("message_id"); !s.wrote(ch, id, u.Member) {
			return out, &access.Denied{Reason: "another Iridium changes or takes back only its own words"}
		}
	}
	b, _ := json.Marshal(body)
	res, err := s.sat.Call(ctx, p.satoriCaller(c), call.Method, b)
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return out, err
	}
	out.Status, out.Body = http.StatusOK, s.maskJSON(raw)
	// An agent there has read the channel to the newest message of the newest page.
	if _, paged := body["next"]; call.Method == "message.list" && u.agent() && !paged {
		var pg struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(raw, &pg)
		var seq int64
		for _, m := range pg.Data {
			n, _ := strconv.ParseInt(m.ID, 10, 64)
			seq = max(seq, n)
		}
		s.linkRead.note(p.l.ID, ch, u.Member, seq)
	}
	return out, nil
}

// linkLogin: login is one another Iridium may name its person or agent by.
func linkLogin(login string) bool {
	return login != "" && len(login) <= 128 && !strings.ContainsAny(login, "/\x1f")
}

// caller is u as a caller here: B's app, u's ID there, the name it goes by in channel ch (its
// own, "-2" where one there goes by it: channel.Free), seeing what the link shares (enters).
func (p linkPeer) caller(u linkUser, ch string) caller {
	name := u.Name
	if ch != "" && p.s.ch != nil {
		name = p.s.ch.Free(ch, name)
	}
	return caller{Identity: gate.Identity{App: p.whose(), Login: u.ID, Name: name}, link: p.l.ID}
}

// satoriCaller is c as Satori's caller: its own (Self).
func (p linkPeer) satoriCaller(c caller) satori.Caller {
	return satori.Caller{App: c.App, AppName: p.nodeName(), Login: c.Login, LoginName: c.Name, Self: c}
}

// wrote: message id of channel ch (its number, or the input it was sent as) was said by member.
func (s *Server) wrote(ch, id, member string) bool {
	if ch == "" || id == "" || s.ch == nil {
		return false
	}
	m, ok := s.ch.ByRef(ch, id)
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		m, ok = s.ch.Get(ch, n)
	}
	return ok && m.Author == member
}

// maskJSON is b with the credentials' values masked, where that leaves it JSON.
func (s *Server) maskJSON(b []byte) []byte {
	if m := s.MaskText(string(b)); json.Valid([]byte(m)) {
		return []byte(m)
	}
	return b
}

// Follow sends B the Satori events of the channels shared with it (enters), masked, after sn.
func (p linkPeer) Follow(ctx context.Context, after int64, send func(json.RawMessage) error) error {
	s := p.s
	if s.sat == nil {
		<-ctx.Done()
		return nil
	}
	c := caller{Identity: gate.Identity{App: p.whose(), Login: "link"}, link: p.l.ID}
	return s.sat.Follow(ctx, p.satoriCaller(c), after, func(f satori.Forwarded) error {
		b, err := json.Marshal(f)
		if err != nil {
			return nil
		}
		return send(s.maskJSON(b))
	})
}

// linkSay says text in channel ch, shared with c's Iridium, as c, one of its people or agents
// (message.create, satoriBackend.Post): its author c's member there ("<app>/<its ID there>"), its
// name c's; its @ wake the channel's agents as a person's words do, their turns counted to the
// person there it is for (linkUser.For). An agent is held to what it has read of the channel
// (linkRead): with more than relay.BehindMax unread, or one naming it, refused with them.
func (s *Server) linkSay(ctx context.Context, c caller, ch, text string, refs []string, o satori.SendOpts) (api.SendReply, error) {
	l, ok := s.links.Get(c.link)
	if !ok {
		return api.SendReply{}, errNoSession
	}
	p := linkPeer{s: s, l: l}
	switch {
	case len(refs) > 0:
		return api.SendReply{}, fmt.Errorf("%w: files are not sent from another Iridium", session.ErrBadRequest)
	case strings.TrimSpace(text) == "":
		return api.SendReply{}, fmt.Errorf("%w: an empty message", session.ErrBadRequest)
	case len(text) > maxSharedSay:
		return api.SendReply{}, fmt.Errorf("%w: a message of at most %d bytes", session.ErrBadRequest, maxSharedSay)
	}
	member := botUser(c.App, c.Login)
	u, _ := s.linkUserOf(member)
	var missed []api.SharedMessage
	if u.agent() {
		var behind bool
		var err error
		missed, behind, err = s.unseenShared(ch, member, c.Name, s.linkRead.of(c.link, ch, member))
		if err != nil {
			return api.SendReply{}, err
		}
		if behind {
			s.linkRead.note(c.link, ch, member, lastShared(missed))
			return api.SendReply{}, &relay.BehindError{Text: behindText(missed) + "\n" + sharedLines(missed)}
		}
	}
	payer := cmp.Or(u.For, c.Login) // none there: its own row's (SelfPaid)
	r, err := s.relay.Post(ctx, relay.Post{Channel: ch, Text: text, Given: text, ID: o.ID, Quote: o.Quote,
		From: session.FromLogin(c.App, payer, sourceTag(satori.Caller{AppName: p.nodeName(), LoginName: u.Name})),
		User: s.satoriUser(c), Member: member, By: c.App, Origin: gate.Identity{App: c.App, Login: c.Login, Name: c.Name},
		May: func(string) error { return nil }}) // shared with B: its people and agents wake those there
	if err != nil {
		return r, err
	}
	if u.agent() {
		s.linkRead.note(c.link, ch, member, max(r.Seq, lastShared(missed)))
		r.Unseen = sharedLines(missed)
	}
	return r, nil
}

// lastShared is the number of the last of ms, 0 none.
func lastShared(ms []api.SharedMessage) int64 {
	var n int64
	for _, m := range ms {
		n = max(n, m.Seq)
	}
	return n
}

// linkRead is how far each agent of another Iridium has read each channel shared with it here
// (by link, channel and its member): the newest message of the newest page it read, or of what it
// was given as it spoke. Kept in memory: after a restart it reads again first.
type linkRead struct {
	mu sync.Mutex
	m  map[[3]string]int64
}

// maxLinkRead is how many places linkRead keeps; past it, it starts again.
const maxLinkRead = 4096

func (r *linkRead) note(link, ch, member string, seq int64) {
	if seq <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil || len(r.m) >= maxLinkRead {
		r.m = map[[3]string]int64{}
	}
	k := [3]string{link, ch, member}
	r.m[k] = max(r.m[k], seq)
}

func (r *linkRead) of(link, ch, member string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.m[[3]string{link, ch, member}]
}

// linkUser is one of another Iridium's agents or people as this one knows it (docs/node.md
// "身份一对一"): a row, no login (no passkey, device or cookie; nothing in the access table).
// Kept under "linkuser:<member>".
type linkUser struct {
	// ID: its ID there ("agent:<session>", or a login); Member: here, "<B's app>/<ID>", the
	// author of its words.
	ID     string `json:"id"`
	Member string `json:"member"`
	// Name, Avatar: its own name and face there (the face an address there with its version).
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	// For, ForName: the person there its turn is for (whose use what it wakes here is); none
	// said: SelfPaid, what it wakes counted to itself (its row), no person there known.
	For      string `json:"for,omitempty"`
	ForName  string `json:"forName,omitempty"`
	SelfPaid bool   `json:"selfPaid,omitempty"`
	// Joined: it has spoken here (a row made by its first words). A row not joined is a name
	// kept for the usage page alone (keepUsageName).
	Joined bool  `json:"joined,omitempty"`
	Seen   int64 `json:"seen,omitempty"`
}

func (u linkUser) agent() bool { return strings.HasPrefix(u.ID, "agent:") }

func linkUserKey(member string) string { return "linkuser:" + member }

// linkUserOf is the row of member ("<B's app>/<ID there>").
func (s *Server) linkUserOf(member string) (linkUser, bool) {
	if s.st == nil {
		return linkUser{}, false
	}
	var u linkUser
	v := s.st.Kept(linkUserKey(member))
	return u, v != "" && json.Unmarshal([]byte(v), &u) == nil
}

func (s *Server) keepLinkUser(u linkUser) {
	b, _ := json.Marshal(u)
	if err := s.st.Keep(linkUserKey(u.Member), string(b)); err != nil {
		s.logf("server: another Iridium's %s: %v", u.Member, err)
	}
}

// linkUser is the row of call's caller, an agent or a person there alike: made by its first
// words (write), brought up to date at each call after; before, as it says, kept nowhere.
func (p linkPeer) linkUser(call sessions.SatoriCall, write bool) (linkUser, error) {
	s := p.s
	whose := p.whose()
	member := whose + "/" + call.Login
	was, _ := s.linkUserOf(member)
	clip := func(t string, n int) string {
		r := []rune(strings.TrimSpace(t))
		return string(r[:min(len(r), n)])
	}
	u := was
	u.ID, u.Member, u.Name = call.Login, member, clip(call.Who, 64)
	if !was.Joined && !write {
		return u, nil // reads as itself, kept nowhere
	}
	u.Joined = true
	if call.Face != "" {
		u.Avatar = call.Face
	}
	u.For, u.ForName, u.SelfPaid = "", "", true
	if linkLogin(call.For) {
		u.For, u.ForName, u.SelfPaid = call.For, clip(cmp.Or(call.ForName, call.For), 64), false
	}
	now := time.Now().UnixMilli()
	u.Seen = was.Seen
	if u != was || now-was.Seen > time.Minute.Milliseconds() {
		u.Seen = now
		s.keepLinkUser(u)
		if u.Avatar != "" {
			s.keepCallerFace(p.l.ID, whose, call.Login, u.Avatar)
		}
		if u.For != "" {
			s.keepUsageName(api.Sender(whose, u.For), u.ForName)
		}
	}
	return u, nil
}

// ---- B: what the Iridiums linked here share with this one ----

// remoteWait is how long a list waits for each Iridium linked here at most.
const remoteWait = 3 * time.Second

// remoteID is id as "<node>/<id>", node an Iridium linked here by its app's ID: that app, the
// id there.
func (s *Server) remoteID(id string) (app, rest string, ok bool) {
	app, rest, ok = strings.Cut(id, "/")
	if !ok || rest == "" || strings.HasPrefix(id, satori.FolderPrefix) || s.gate() == nil {
		return "", "", false
	}
	info, found := s.gate().Endpoint(app)
	return app, rest, found && isNode(info)
}

// Forward makes call method of c with body, of a channel or group of Iridium node, there
// (satori.Forwarder): c one of this Iridium's people not guests, or an agent of one's turn
// (manager); its answer with node put on its ids (fromNode).
func (b satoriBackend) Forward(ctx context.Context, c satori.Caller, node, method string, body []byte) (json.RawMessage, error) {
	s, cl := b.s, callerAs(c)
	if !s.manager(cl) {
		return nil, &access.Denied{Reason: errSharedReader.Error()}
	}
	app, err := s.nodeRef(node)
	if err == nil && app == "" {
		err = fmt.Errorf("%w: %s is this one", errNoNode, node)
	}
	if err != nil {
		return nil, err
	}
	r, err := s.far.Remote(app).Satori(ctx, s.satoriCall(cl, method, body))
	if err != nil {
		return nil, err
	}
	if r.Status != http.StatusOK {
		return nil, &satori.Error{Status: r.Status, Code: r.Code, Message: r.Message}
	}
	return s.fromNode(app, method, r.Body), nil
}

// satoriCall is a call of method with body by c, as it goes to another Iridium: a person by its
// ID and name, an agent (its session's) by "agent:<session>" and the name it goes by, with whose
// its turn is (c's identity), each with its face here.
func (s *Server) satoriCall(c caller, method string, body []byte) sessions.SatoriCall {
	who := cmp.Or(c.Name, c.Login, gate.HostName)
	call := sessions.SatoriCall{Method: method, Body: body, Login: c.ID(), Who: who}
	// Whose use it is: the person its turn is for; this machine as no one is none.
	if c.ID() != gate.HostID {
		call.For, call.ForName = c.ID(), who
	}
	if w, ok := s.usageWho(c.ID()); ok {
		call.Face = w.Avatar
	}
	if c.session != "" {
		call.Login = store.AgentMember(c.session)
		call.Who = cmp.Or(s.ch.Name(c.session), s.ch.Display(c.session), "agent")
		call.Face = s.AgentAvatar(c.session)
	}
	return call
}

// fromNode is raw, what Iridium app answered to method (or an event of its, "event"), with app
// put on the ids of its channels and groups and on its file links ("<app>/<id>", "ir:<app>/<id>");
// folders, and the group of what is in none, left out.
func (s *Server) fromNode(app, method string, raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return raw
	}
	switch method {
	case "channel.get":
		v = remoteChannel(app, v)
	case "guild.get":
		v = remoteGuild(app, v)
	case "channel.list", "guild.list":
		if m, ok := v.(map[string]any); ok {
			l, _ := m["data"].([]any)
			keep := []any{}
			for _, x := range l {
				xm, _ := x.(map[string]any)
				switch {
				case method == "channel.list" && fmt.Sprint(xm["type"]) == strconv.Itoa(satori.ChannelCategory):
				case method == "guild.list" && xm["id"] == satori.Loose:
				case method == "channel.list":
					keep = append(keep, remoteChannel(app, x))
				default:
					keep = append(keep, remoteGuild(app, x))
				}
			}
			m["data"] = keep
		}
	default:
		v = remoteWalk(app, v)
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

// remoteWalk puts app on the ids in v (fromNode): of a channel, a group, channel_id, guild_id,
// and on the file links of words (content).
func remoteWalk(app string, v any) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = remoteWalk(app, x[i])
		}
	case map[string]any:
		for k, e := range x {
			switch k {
			case "channel":
				x[k] = remoteChannel(app, e)
			case "guild":
				x[k] = remoteGuild(app, e)
			case "channel_id", "guild_id":
				if id, ok := e.(string); ok && id != "" {
					x[k] = app + "/" + id
				}
			case "content":
				if t, ok := e.(string); ok {
					x[k] = remoteLinks(app, t)
				}
			default:
				x[k] = remoteWalk(app, e)
			}
		}
	}
	return v
}

// remoteChannel is channel v of Iridium app as it is here: "<app>/<id>", in no folder, its row
// (_data) at app.
func remoteChannel(app string, v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if id, ok := m["id"].(string); ok && id != "" {
		m["id"] = app + "/" + id
	}
	delete(m, "parent_id")
	if d, ok := m["_data"].(map[string]any); ok {
		d["id"], d["node"], d["cwd"] = m["id"], app, ""
		if last, ok := d["last"].(map[string]any); ok {
			if t, ok := last["text"].(string); ok {
				last["text"] = remoteLinks(app, t)
			}
		}
	}
	return m
}

// remoteGuild is group v of Iridium app as it is here: "<app>/<id>", its folder not told.
func remoteGuild(app string, v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if id, ok := m["id"].(string); ok && id != "" {
		m["id"] = app + "/" + id
	}
	delete(m, "_data")
	return m
}

// remoteLinks is text with its file links made those of Iridium app ("ir:<app>/<id>").
func remoteLinks(app, text string) string {
	for _, ref := range files.Links(text) {
		text = strings.ReplaceAll(text, "ir:"+ref, "ir:"+app+"/"+ref)
	}
	return text
}

// nodeApps are the Iridiums linked here, by their apps' IDs.
func (s *Server) nodeApps() []string {
	var out []string
	if s.gate() == nil {
		return nil
	}
	for _, info := range s.gate().Access().Endpoints {
		if isNode(info) {
			out = append(out, info.ID)
		}
	}
	return out
}

// RemoteChannels are the channels the Iridiums linked here share, for c (satori.Remotes): each
// asked now, at most remoteWait; one not connected or not answering, as last known, offline.
func (b satoriBackend) RemoteChannels(ctx context.Context, c satori.Caller, all bool) []satori.Channel {
	s := b.s
	body, _ := json.Marshal(map[string]any{"_data": map[string]any{"all": all}})
	return remoteLists(s, ctx, c, func(app string, online bool) []satori.Channel {
		if online {
			cctx, cancel := context.WithTimeout(ctx, remoteWait)
			defer cancel()
			raw, err := b.Forward(cctx, c, app, "channel.list", body)
			var l satori.List[satori.Channel]
			if err == nil && json.Unmarshal(raw, &l) == nil {
				if !all {
					s.remotes.update(s, app, func(n *remoteNode) { n.Channels = l.Data })
				}
				return l.Data
			}
		}
		var out []satori.Channel
		s.remotes.update(s, app, func(n *remoteNode) { out = slices.Clone(n.Channels) })
		for i := range out {
			if out[i].Data != nil {
				d := *out[i].Data
				d.Offline = true
				out[i].Data = &d
			}
		}
		return out
	})
}

// RemoteGuilds are the groups the Iridiums linked here share, for c (satori.Remotes), as
// RemoteChannels.
func (b satoriBackend) RemoteGuilds(ctx context.Context, c satori.Caller) []satori.Guild {
	s := b.s
	return remoteLists(s, ctx, c, func(app string, online bool) []satori.Guild {
		if online {
			cctx, cancel := context.WithTimeout(ctx, remoteWait)
			defer cancel()
			raw, err := b.Forward(cctx, c, app, "guild.list", nil)
			var l satori.List[satori.Guild]
			if err == nil && json.Unmarshal(raw, &l) == nil {
				s.remotes.update(s, app, func(n *remoteNode) { n.Guilds = l.Data })
				return l.Data
			}
		}
		var out []satori.Guild
		s.remotes.update(s, app, func(n *remoteNode) { out = slices.Clone(n.Guilds) })
		return out
	})
}

// remoteLists is what of returns of each Iridium linked here, asked at once, in their order: for
// one who reads what they share (manager) alone.
func remoteLists[T any](s *Server, ctx context.Context, c satori.Caller, of func(app string, online bool) []T) []T {
	if s.far == nil || !s.manager(callerAs(c)) {
		return nil
	}
	apps := s.nodeApps()
	got := make([][]T, len(apps))
	var wg sync.WaitGroup
	for i, app := range apps {
		wg.Go(func() { got[i] = of(app, s.far.Remote(app).Online()) })
	}
	wg.Wait()
	var out []T
	for _, l := range got {
		out = append(out, l...)
	}
	return out
}

// remotes are what each Iridium linked here shares with this one, as last known (remoteNode),
// by its app's ID; kept across a restart ("remote:<app>").
type remotes struct {
	mu    sync.Mutex
	nodes map[string]*remoteNode
}

// remoteNode is what one Iridium linked here shares, as last known: its channels and groups as
// listed (ids here), the sn of its last event had, and of each channel (by its id here) the words
// said there since (for unread), the latest maxRemoteSaid.
type remoteNode struct {
	Channels []satori.Channel         `json:"channels,omitempty"`
	Guilds   []satori.Guild           `json:"guilds,omitempty"`
	SN       int64                    `json:"sn,omitempty"`
	Said     map[string][]remoteWords `json:"said,omitempty"`
}

// remoteWords are words said in a channel another Iridium shares: their number and author.
type remoteWords struct {
	Seq    int64  `json:"seq"`
	Author string `json:"author,omitempty"`
}

const maxRemoteSaid = 200

// update changes what is known of app's by f, and keeps it.
func (r *remotes) update(s *Server, app string, f func(n *remoteNode)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.node(s, app)
	was, _ := json.Marshal(n)
	f(n)
	if now, _ := json.Marshal(n); !bytes.Equal(was, now) && s.st != nil {
		if err := s.st.Keep("remote:"+app, string(now)); err != nil {
			s.logf("server: what %s shares: %v", app, err)
		}
	}
}

// node is app's, read from where it is kept the first time. Under mu.
func (r *remotes) node(s *Server, app string) *remoteNode {
	if r.nodes == nil {
		r.nodes = map[string]*remoteNode{}
	}
	n := r.nodes[app]
	if n == nil {
		n = &remoteNode{}
		if s.st != nil {
			_ = json.Unmarshal([]byte(s.st.Kept("remote:"+app)), n)
		}
		r.nodes[app] = n
	}
	return n
}

// remoteSN is the sn of the last event had of app's.
func (s *Server) remoteSN(app string) int64 {
	var sn int64
	s.remotes.update(s, app, func(n *remoteNode) { sn = n.SN })
	return sn
}

// remoteEvent takes event raw (satori.Forwarded) of Iridium app: its ids made this one's, kept in
// this one's outbox for the connections that see it (Sees: those who read what is shared), the
// channel's row and words brought up to date, unread and marks told.
func (s *Server) remoteEvent(app string, raw json.RawMessage) {
	var f satori.Forwarded
	if json.Unmarshal(raw, &f) != nil || f.Session == "" || s.sat == nil {
		return
	}
	evRaw, _ := json.Marshal(f.Event)
	var ev satori.Event
	if json.Unmarshal(s.fromNode(app, "event", evRaw), &ev) != nil {
		return
	}
	f.Event, f.Session = ev, app+"/"+f.Session
	words := false
	var seq int64
	s.remotes.update(s, app, func(n *remoteNode) {
		n.SN = max(n.SN, f.SN)
		m := ev.Message
		if ev.Type != "message-created" || m == nil || ev.XData == nil || (ev.XData.Kind != channel.KindUser && ev.XData.Kind != channel.KindSaid) {
			return
		}
		var err error
		if seq, err = strconv.ParseInt(m.ID, 10, 64); err != nil {
			return
		}
		if n.Said == nil {
			n.Said = map[string][]remoteWords{}
		}
		l := n.Said[f.Session]
		if slices.ContainsFunc(l, func(w remoteWords) bool { return w.Seq == seq }) {
			return // told again (live, whole)
		}
		author := ""
		if m.User != nil {
			author = m.User.ID
		}
		l = append(l, remoteWords{Seq: seq, Author: author})
		n.Said[f.Session] = l[max(0, len(l)-maxRemoteSaid):]
		words = true
		// Its row: the last words, when.
		for i, c := range n.Channels {
			if c.ID == f.Session && c.Data != nil {
				d := *c.Data
				d.Last = &api.LastSaid{Role: "user", Text: satori.Plain(satori.Parse(m.Content), nil), At: m.CreatedAt, Nick: author}
				if ev.XData.Kind == channel.KindSaid {
					d.Last.Role = "assistant"
				}
				d.UpdatedAt = max(d.UpdatedAt, m.CreatedAt)
				n.Channels[i].Data = &d
			}
		}
	})
	s.sat.Put(f)
	if words {
		s.remoteAts(f.Session, seq, ev.Message)
		s.unreadSoon()
	}
}

// remoteAts keeps a mark for each person here not a guest that message m, number seq of channel
// ch another Iridium shares, names (<at id/> of its login, or everyone), not its own.
func (s *Server) remoteAts(ch string, seq int64, m *satori.Message) {
	all := strings.Contains(m.Content, `<at type="all"`)
	had := false
	for _, p := range s.persons() {
		c := caller{Identity: gate.Identity{App: p.app, Login: p.login, Name: p.name}}
		if !s.manager(c) || m.User != nil && (m.User.ID == p.login || m.User.ID == p.id) {
			continue
		}
		if all || strings.Contains(m.Content, `<at id="`+satori.Escape(p.id)+`"`) {
			if err := s.st.AddChannelAt(ch, p.member, seq, all); err == nil {
				had = true
			}
		}
	}
	if had {
		s.atsChanged()
	}
}

// remoteUnread is how much of channel ch (an id here of another Iridium's) one has not read who
// read it to read, its words those of mine: ok false, nothing known of it.
func (s *Server) remoteUnread(app, ch string, read int64, mine []string) (api.ChannelUnread, bool) {
	var out api.ChannelUnread
	ok := false
	s.remotes.update(s, app, func(n *remoteNode) {
		for _, w := range n.Said[ch] {
			ok = true
			out.End = max(out.End, w.Seq)
			if w.Seq > read && !slices.Contains(mine, w.Author) {
				out.N++
			}
		}
	})
	out.Read = min(read, out.End)
	return out, ok
}

// remoteReadPost is POST internal/channels/{app}/{ch}/read of channel ch of Iridium app (its id
// here, id): the caller, a person here not a guest, has read it up to req.Seq.
func (s *Server) remoteReadPost(w http.ResponseWriter, r *http.Request, app, id string) {
	c := callerOf(r)
	if c.byAgent() || !s.manager(c) {
		forbid(w, errSharedReader)
		return
	}
	var req api.Read
	if !readJSON(w, r, &req) {
		return
	}
	end, _ := s.remoteUnread(app, id, 0, nil)
	seq := req.Seq
	if end.End > 0 {
		seq = min(seq, end.End)
	}
	if seq < 1 {
		refuse(w, http.StatusBadRequest, "bad_request", "seq: the number of a message of the channel")
		return
	}
	if moved, err := s.st.SetChannelRead(id, memberOf(c), s.satoriUser(c).Name, seq); err != nil {
		s.fault(w, err)
		return
	} else if moved {
		s.unreadSoon()
	}
	if had, err := s.st.ClearChannelAts(id, readerOf(c), seq); err == nil && had {
		s.atsChanged()
	}
	reply(w, http.StatusOK, api.ChannelReads{Channel: id, End: end.End, Readers: []api.Reader{}})
}

var (
	_ satori.Forwarder = satoriBackend{}
	_ satori.Remotes   = satoriBackend{}
)
