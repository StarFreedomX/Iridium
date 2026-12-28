package server

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/pathsafe"
	"github.com/kumoSleeping/iridium/internal/prochost"
	"github.com/kumoSleeping/iridium/internal/store"
)

var webPageIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

// webPageHolder is who a page's address was given to.
type webPageHolder struct {
	page                string
	app, login, session string
	agent, local        bool
}

type webPageGrant struct {
	holder   webPageHolder
	gen      int64
	exp      time.Time
	lastUsed time.Time
}

type webPageTokens struct {
	mu       sync.Mutex
	key      []byte
	gens     map[string]int64
	tokens   map[string]webPageGrant
	byHolder map[webPageHolder]string
}

const (
	webPageTokenTTL     = 12 * time.Hour
	webPageTokenCap     = 2048
	webPageTokenKeyMeta = "webpage_token_key"
	webPageGenMetaPref  = "wp_gen:"
	webPageShimVersion  = "2"
	webPageGzipMinBytes = 256
)

var webPageGzips = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return w
	},
}

func (t *webPageTokens) ensureKeyLocked(st *store.Store) []byte {
	if len(t.key) > 0 {
		return t.key
	}
	if st != nil {
		if raw := st.Kept(webPageTokenKeyMeta); raw != "" {
			if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == 32 {
				t.key = decoded
				return t.key
			}
		}
		var b [32]byte
		_, _ = rand.Read(b[:])
		_, _ = st.KeepFirst(webPageTokenKeyMeta, hex.EncodeToString(b[:]))
		if raw := st.Kept(webPageTokenKeyMeta); raw != "" {
			if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == 32 {
				t.key = decoded
				return t.key
			}
		}
		t.key = b[:]
		return t.key
	}
	var b [32]byte
	_, _ = rand.Read(b[:])
	t.key = b[:]
	return t.key
}

func (t *webPageTokens) genOfLocked(st *store.Store, pageID string) int64 {
	if t.gens != nil {
		if g, ok := t.gens[pageID]; ok {
			return g
		}
	}
	var g int64
	if st != nil {
		if raw := st.Kept(webPageGenMetaPref + pageID); raw != "" {
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
				g = n
			}
		}
	}
	if t.gens == nil {
		t.gens = make(map[string]int64)
	}
	t.gens[pageID] = g
	return g
}

func deriveWebPageToken(key []byte, h webPageHolder, gen int64) string {
	mac := hmac.New(sha256.New, key)
	writeField := func(s string) {
		_, _ = mac.Write([]byte(s))
		_, _ = mac.Write([]byte{0})
	}
	writeField(strconv.FormatInt(gen, 10))
	writeField(h.page)
	writeField(h.app)
	writeField(h.login)
	writeField(h.session)
	if h.agent {
		writeField("1")
	} else {
		writeField("0")
	}
	if h.local {
		writeField("1")
	} else {
		writeField("0")
	}
	sum := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString(sum[:18])
}

// issue gives h, just seen to be allowed the page, its address. The path token stays stable across
// list reads, entry file edits (signaled via query version), and server restarts until the page is
// revoked by re-mount, re-target, access change, or deletion.
func (t *webPageTokens) issue(h webPageHolder, gen int64) string {
	return t.issueWithStore(nil, h, &gen)
}

func (t *webPageTokens) issueForStore(st *store.Store, h webPageHolder) string {
	return t.issueWithStore(st, h, nil)
}

func (t *webPageTokens) issueWithStore(st *store.Store, h webPageHolder, explicitGen *int64) string {
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	var gen int64
	if explicitGen != nil {
		gen = *explicitGen
	} else {
		gen = t.genOfLocked(st, h.page)
	}
	if tok, ok := t.byHolder[h]; ok {
		if g, exists := t.tokens[tok]; exists && g.gen == gen {
			g.exp = now.Add(webPageTokenTTL)
			g.lastUsed = now
			t.tokens[tok] = g
			return tok
		}
		delete(t.tokens, tok)
		delete(t.byHolder, h)
	}
	key := t.ensureKeyLocked(st)
	tok := deriveWebPageToken(key, h, gen)
	if t.tokens == nil {
		t.tokens = make(map[string]webPageGrant)
	}
	if t.byHolder == nil {
		t.byHolder = make(map[webPageHolder]string)
	}
	if len(t.tokens) >= webPageTokenCap {
		for k, g := range t.tokens {
			if now.After(g.exp) {
				delete(t.tokens, k)
				if t.byHolder[g.holder] == k {
					delete(t.byHolder, g.holder)
				}
			}
		}
		if len(t.tokens) >= webPageTokenCap {
			type entry struct {
				tok      string
				holder   webPageHolder
				lastUsed time.Time
			}
			all := make([]entry, 0, len(t.tokens))
			for k, g := range t.tokens {
				all = append(all, entry{tok: k, holder: g.holder, lastUsed: g.lastUsed})
			}
			slices.SortFunc(all, func(a, b entry) int {
				if a.lastUsed.Before(b.lastUsed) {
					return -1
				}
				if a.lastUsed.After(b.lastUsed) {
					return 1
				}
				return cmp.Compare(a.tok, b.tok)
			})
			drop := min(webPageTokenCap/4, len(all))
			for i := 0; i < drop; i++ {
				delete(t.tokens, all[i].tok)
				if t.byHolder[all[i].holder] == all[i].tok {
					delete(t.byHolder, all[i].holder)
				}
			}
		}
	}
	t.tokens[tok] = webPageGrant{holder: h, gen: gen, exp: now.Add(webPageTokenTTL), lastUsed: now}
	t.byHolder[h] = tok
	return tok
}

func (t *webPageTokens) resolve(tok string) (string, bool) {
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	g, ok := t.tokens[tok]
	if !ok || now.After(g.exp) {
		return "", false
	}
	g.lastUsed = now
	g.exp = now.Add(webPageTokenTTL)
	t.tokens[tok] = g
	return g.holder.page, true
}

func (t *webPageTokens) revokePage(pageID string) {
	t.revokePageWithStore(nil, pageID)
}

func (t *webPageTokens) revokePageWithStore(st *store.Store, pageID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	nextGen := t.genOfLocked(st, pageID) + 1
	t.gens[pageID] = nextGen
	if st != nil {
		_ = st.Keep(webPageGenMetaPref+pageID, strconv.FormatInt(nextGen, 10))
	}
	for k, g := range t.tokens {
		if g.holder.page == pageID {
			delete(t.tokens, k)
			if t.byHolder[g.holder] == k {
				delete(t.byHolder, g.holder)
			}
		}
	}
}

func (s *Server) revokeWebPage(pageID string) {
	s.wpTokens.revokePageWithStore(s.st, pageID)
}

func (s *Server) webpageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/internal/webpages", s.webpagesList)
	mux.HandleFunc("POST /v1/internal/webpages", s.procsAccess(s.webpagesUpsert))
	mux.HandleFunc("PATCH /v1/internal/webpages/{id}", s.procsAccess(s.webpagesPatch))
	mux.HandleFunc("DELETE /v1/internal/webpages/{id}", s.procsAccess(s.webpagesDelete))
}

func (s *Server) guildOfChannel(ch string) string {
	if ch == "" {
		return ""
	}
	ws, err := s.st.ChannelWorkspace(ch)
	if err != nil || ws <= 0 {
		return ""
	}
	return strconv.FormatInt(ws, 10)
}

func (s *Server) channelsInGuild(guildID string) []string {
	gid, err := strconv.ParseInt(guildID, 10, 64)
	if err != nil || gid <= 0 {
		return nil
	}
	out, err := s.st.WorkspaceChannels(gid)
	if err != nil {
		return nil
	}
	return out
}

var errWebPageOwner = &access.Denied{
	What: "managing this webpage",
	Need: access.NeedRule,
	Rule: "its owner or the host Master",
}

func (s *Server) canManageWebPages(c caller) bool {
	return s.may(c, store.Host, access.NeedBash) == nil
}

// callerOwnerID returns the canonical login ID recorded as the creator/owner of
// webpages and managed services (bare local login ID where available, matching
// apps.logins and hostMasterLogin; "<node>/<login>" for unbound Link callers).
func (s *Server) callerOwnerID(c caller) string {
	if id, ok := s.turnIdentity(c); ok {
		if id.Host() {
			if id.Login != "" && id.Login != gate.HostID {
				return id.Login
			}
			return s.hostMasterLogin()
		}
		if id.Login != "" && id.Login != gate.HostID && !strings.HasPrefix(id.Login, ident.AgentPrefix) {
			if id.App != "" && id.App != s.self {
				if bound, ok := s.boundOf(ident.PersonOf(id.App, id.Login)); ok && bound.Here != "" {
					if _, localLogin, ok := ident.Login(bound.Here); ok {
						return localLogin
					}
					return bound.Here
				}
				return ident.PersonOf(id.App, id.Login)
			}
			return id.Login
		}
	}
	if c.Login != "" && c.Login != gate.HostID && !strings.HasPrefix(c.Login, ident.AgentPrefix) {
		return c.Login
	}
	if c.Host() {
		return s.hostMasterLogin()
	}
	return ""
}

// callerIDs returns all identifiers representing caller c (bare login, qualified
// <node>/<login>, bound local login, and agent session IDs) for allowlist and
// ownership matching.
func (s *Server) callerIDs(c caller) []string {
	var ids []string
	add := func(v string) {
		if v == "" || v == gate.HostID {
			return
		}
		if !slices.Contains(ids, v) {
			ids = append(ids, v)
		}
	}
	if owner := s.callerOwnerID(c); owner != "" {
		add(owner)
		if !strings.Contains(owner, "/") && s.self != "" {
			add(s.self + "/" + owner)
		}
	}
	if c.Login != "" && c.Login != gate.HostID {
		add(c.Login)
		if c.App != "" {
			add(c.App + "/" + c.Login)
		}
		if s.self != "" {
			add(s.self + "/" + c.Login)
		}
	}
	if id, ok := s.turnIdentity(c); ok && id.Login != "" && id.Login != gate.HostID {
		add(id.Login)
		if id.App != "" {
			add(id.App + "/" + id.Login)
			if bound, ok := s.boundOf(ident.PersonOf(id.App, id.Login)); ok && bound.Here != "" {
				add(bound.Here)
				if _, localLogin, ok := ident.Login(bound.Here); ok {
					add(localLogin)
				}
			}
		}
	}
	if c.session != "" {
		add(c.session)
		add("agent:" + c.session)
		if s.self != "" {
			add(s.self + "/agent:" + c.session)
		}
	}
	return ids
}

func (s *Server) callerMatchesOwner(c caller, owner string) bool {
	if owner == "" {
		return false
	}
	for _, id := range s.callerIDs(c) {
		if strings.EqualFold(id, owner) {
			return true
		}
	}
	return false
}

// isMasterOrHost reports whether c is the local host CLI, the host Master, an agent
// acting in Master's turn, or a bound Link login mapped to the host Master.
func (s *Server) isMasterOrHost(c caller) bool {
	if s.isMasterCaller(c) {
		return true
	}
	owner := s.callerOwnerID(c)
	if owner == "" {
		return false
	}
	who := owner
	if !strings.Contains(who, "/") {
		who = s.personID(who)
	}
	return s.hostMaster(who)
}

func (s *Server) ownerDisplayName(owner string) string {
	if owner == "" {
		return ""
	}
	who := owner
	if !strings.Contains(who, "/") {
		who = s.personID(who)
	}
	return cmp.Or(s.loginName(who), owner)
}

// canManageWebPage reports whether c may edit, overwrite, or delete webpage p.
// Master and the local host CLI can manage all webpages; ordinary Members can
// manage pages they created (and legacy ownerless non-selected pages), preventing
// non-whitelisted Members from self-granting access via PATCH or deleting Master's pages.
func (s *Server) canManageWebPage(c caller, p store.WebPage) bool {
	if !s.canManageWebPages(c) {
		return false
	}
	if s.isMasterOrHost(c) {
		return true
	}
	if p.CreatedBy != "" {
		return s.callerMatchesOwner(c, p.CreatedBy)
	}
	return p.Access != "selected"
}

func (s *Server) callerWebPageAllowed(c caller, p store.WebPage) bool {
	switch p.Access {
	case "", "all":
		return true
	case "members":
		return s.nonGuest(c) || c.byAgent() || s.canManageWebPages(c)
	case "selected":
		if c.Host() && !c.byAgent() {
			return true
		}
		if len(p.AllowUsers) == 0 {
			return false
		}
		ids := s.callerIDs(c)
		for _, allow := range p.AllowUsers {
			for _, id := range ids {
				if id != "" && strings.EqualFold(allow, id) {
					return true
				}
			}
		}
		return false
	default:
		return false
	}
}

func (s *Server) resolveWebPagePort(_ context.Context, p store.WebPage) (port int, procState string) {
	port = p.Port
	if p.ProcID != "" && s.Procs != nil {
		if entry, ok := s.Procs.Lookup(p.ProcID); ok {
			procState = entry.State
			if entry.Port > 0 {
				port = entry.Port
			}
		} else {
			procState = "missing"
		}
	}
	return port, procState
}

// webPageVersion tells one state of a static page's entry file from the next (its time of change):
// carried in serve_url's query string so an edited entry reloads without changing the /w/<tok>/
// path prefix and busting unchanged subresource caches. 0 for a service.
func webPageVersion(p store.WebPage) int64 {
	if p.Kind != "static" {
		return 0
	}
	st, err := os.Stat(p.Path)
	if err == nil && st.IsDir() {
		st, err = os.Stat(filepath.Join(p.Path, cmp.Or(p.Entry, "index.html")))
	}
	if err != nil {
		return 0
	}
	return st.ModTime().UnixNano()
}

func (s *Server) toAPIWebPage(ctx context.Context, c caller, p store.WebPage, issueToken bool) api.WebPage {
	allowed := s.callerWebPageAllowed(c, p)
	canManage := s.canManageWebPage(c, p)
	port, procState := s.resolveWebPagePort(ctx, p)
	out := api.WebPage{
		ID:         p.ID,
		Scope:      p.Scope,
		Target:     p.Target,
		Title:      p.Title,
		Kind:       p.Kind,
		Entry:      p.Entry,
		ProcID:     p.ProcID,
		Port:       port,
		ProcState:  procState,
		Access:     cmp.Or(p.Access, "all"),
		AllowUsers: p.AllowUsers,
		Allowed:    allowed,
		CanManage:  canManage,
		CreatedBy:  p.CreatedBy,
		CreatedAt:  p.CreatedAt,
		UpdatedAt:  p.UpdatedAt,
	}
	if canManage {
		out.Path = p.Path
	}
	if allowed && issueToken {
		tok := s.wpTokens.issueForStore(s.st, webPageHolder{page: p.ID, app: c.App, login: c.Login, session: c.session, agent: c.agent, local: c.Local})
		out.ServeURL = "/w/" + tok + "/"
		if ver := webPageVersion(p); ver != 0 {
			out.ServeURL += "?_v=" + strconv.FormatInt(ver, 36)
		}
	}
	return out
}

func (s *Server) notifyWebPages(scope, target string) {
	now := time.Now().UnixMilli()
	var channels []string
	if scope == "channel" && target != "" {
		channels = []string{target}
	} else if scope == "guild" && target != "" {
		channels = s.channelsInGuild(target)
	}
	for _, ch := range channels {
		pages := s.webPagesForChannel(ch)
		var latestID string
		var latestAt int64
		for _, p := range pages {
			if p.UpdatedAt > latestAt {
				latestAt = p.UpdatedAt
				latestID = p.ID
			}
		}
		s.hub.Set("webpages:"+ch, api.WebPageSignal{
			Rev:      now,
			Count:    len(pages),
			LatestID: latestID,
			LatestAt: latestAt,
		})
	}
}

func (s *Server) webPagesForChannel(ch string) []store.WebPage {
	var out []store.WebPage
	seen := make(map[string]struct{})
	if list, err := s.st.WebPagesByScope("channel", ch); err == nil {
		for _, p := range list {
			seen[p.ID] = struct{}{}
			out = append(out, p)
		}
	}
	if gid := s.guildOfChannel(ch); gid != "" {
		if list, err := s.st.WebPagesByScope("guild", gid); err == nil {
			for _, p := range list {
				if _, ok := seen[p.ID]; !ok {
					seen[p.ID] = struct{}{}
					out = append(out, p)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b store.WebPage) int {
		if a.UpdatedAt != b.UpdatedAt {
			if a.UpdatedAt > b.UpdatedAt {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func (s *Server) firstChannelOfSession(sessionID string) string {
	if sessionID == "" || s.ch == nil {
		return ""
	}
	if chs := s.ch.Of(sessionID); len(chs) > 0 {
		return chs[0]
	}
	return ""
}

func (s *Server) webpagesList(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	ch := strings.TrimSpace(r.URL.Query().Get("channel"))
	guild := strings.TrimSpace(r.URL.Query().Get("guild"))
	if ch == "" && guild == "" && c.session != "" {
		if ownCh := s.firstChannelOfSession(c.session); ownCh != "" {
			ch = ownCh
		}
	}

	var rows []store.WebPage
	switch {
	case ch != "":
		if !s.canManageWebPages(c) && !s.seesID(c, ch) {
			s.forbid(w, r, &access.Denied{What: "webpages", Rule: "caller cannot view channel"})
			return
		}
		rows = s.webPagesForChannel(ch)
	case guild != "":
		gid, err := strconv.ParseInt(guild, 10, 64)
		if err != nil || gid <= 0 {
			refuse(w, fault.BadRequest, "invalid guild id")
			return
		}
		if !s.canManageWebPages(c) && !s.seesGuild(c, gid) {
			s.forbid(w, r, &access.Denied{What: "webpages", Rule: "caller cannot view guild"})
			return
		}
		seen := make(map[string]struct{})
		if list, err := s.st.WebPagesByScope("guild", guild); err == nil {
			for _, p := range list {
				seen[p.ID] = struct{}{}
				rows = append(rows, p)
			}
		}
		for _, gch := range s.channelsInGuild(guild) {
			if !s.canManageWebPages(c) && !s.seesID(c, gch) {
				continue
			}
			if list, err := s.st.WebPagesByScope("channel", gch); err == nil {
				for _, p := range list {
					if _, ok := seen[p.ID]; !ok {
						seen[p.ID] = struct{}{}
						rows = append(rows, p)
					}
				}
			}
		}
	default:
		if !s.canManageWebPages(c) {
			refuse(w, fault.BadRequest, "channel or guild query parameter required")
			return
		}
		var err error
		rows, err = s.st.WebPagesByScope("", "")
		if err != nil {
			s.error(w, r, err)
			return
		}
	}

	out := make([]api.WebPage, 0, len(rows))
	for _, p := range rows {
		out = append(out, s.toAPIWebPage(r.Context(), c, p, true))
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, http.StatusOK, api.WebPageList{Pages: out})
}

func generateWebPageID() string {
	var raw [6]byte
	_, _ = rand.Read(raw[:])
	return "wp_" + strings.ToLower(base64.RawURLEncoding.EncodeToString(raw[:]))
}

func validateWebPageAccess(a string) (string, error) {
	a = strings.TrimSpace(strings.ToLower(a))
	if a == "" {
		return "all", nil
	}
	switch a {
	case "all", "members", "selected":
		return a, nil
	default:
		return "", fmt.Errorf("invalid access %q (want all, members, or selected)", a)
	}
}

func (s *Server) webpagesUpsert(w http.ResponseWriter, r *http.Request) {
	var req api.WebPageUpsert
	if !readJSON(w, r, &req) {
		return
	}
	c := callerOf(r)
	rec, err := s.upsertWebPage(r.Context(), c, req)
	if err != nil {
		s.error(w, r, err)
		return
	}
	reply(w, http.StatusOK, s.toAPIWebPage(r.Context(), c, rec, true))
}

// upsertWebPage is the single source of truth for validating and persisting a webpage
// (shared by POST /v1/internal/webpages and POST /v1/internal/procs mount).
func (s *Server) upsertWebPage(ctx context.Context, c caller, req api.WebPageUpsert) (store.WebPage, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = generateWebPageID()
	} else if !webPageIDRe.MatchString(id) {
		return store.WebPage{}, fault.New(fault.BadRequest, "invalid webpage id (want [a-z0-9][a-z0-9_-]{0,47})")
	}

	var scope, target string
	if g := strings.TrimSpace(req.Guild); g != "" {
		if gid, err := strconv.ParseInt(g, 10, 64); err != nil || gid <= 0 {
			return store.WebPage{}, fault.New(fault.BadRequest, "invalid guild id")
		}
		scope = "guild"
		target = g
	} else {
		ch := strings.TrimSpace(req.Channel)
		if ch == "" && c.session != "" {
			ch = cmp.Or(s.firstChannelOfSession(c.session), c.session)
		}
		if ch == "" {
			return store.WebPage{}, fault.New(fault.BadRequest, "channel or guild is required")
		}
		scope = "channel"
		target = ch
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		return store.WebPage{}, fault.New(fault.BadRequest, "title is required")
	}

	kind := strings.TrimSpace(strings.ToLower(req.Kind))
	if kind == "" {
		if strings.TrimSpace(req.ProcID) != "" || req.Port > 0 {
			kind = "service"
		} else {
			kind = "static"
		}
	}

	var resolvedPath, entry, procID string
	var port int
	switch kind {
	case "static":
		rawPath := strings.TrimSpace(req.Path)
		if rawPath == "" {
			return store.WebPage{}, fault.New(fault.BadRequest, "path is required for static webpage")
		}
		hp, err := s.hostPath(c, rawPath)
		if err != nil {
			return store.WebPage{}, fault.As(cmp.Or(fault.Of(err), fault.BadRequest), err)
		}
		checked, err := s.files.CheckPath(hp)
		if err != nil {
			return store.WebPage{}, err
		}
		st, err := os.Stat(checked)
		if err != nil {
			return store.WebPage{}, fault.New(fault.NoSuchPath, fmt.Sprintf("static path not found: %v", err))
		}
		resolvedPath = checked
		entry = strings.TrimSpace(req.Entry)
		if st.IsDir() {
			if entry == "" {
				entry = "index.html"
			}
			if strings.Contains(entry, "..") || strings.ContainsAny(entry, `/\`) {
				return store.WebPage{}, fault.New(fault.BadRequest, "entry must be a plain file name")
			}
			idxCand := filepath.Join(checked, entry)
			if _, err := s.files.CheckPath(idxCand); err != nil {
				return store.WebPage{}, err
			}
		} else {
			ext := strings.ToLower(filepath.Ext(checked))
			if ext != ".html" && ext != ".htm" {
				return store.WebPage{}, fault.New(fault.BadRequest, "static file must be .html or .htm (or a directory)")
			}
			entry = filepath.Base(checked)
		}
	case "service":
		procID = strings.TrimSpace(req.ProcID)
		port = req.Port
		if procID != "" {
			if s.Procs == nil {
				return store.WebPage{}, fault.New(fault.NoProcHost, "managed process host unavailable")
			}
			e, ok := s.Procs.Lookup(procID)
			if !ok {
				return store.WebPage{}, fault.New(fault.NoSuchProc, "prochost service not found: "+procID)
			}
			if e.Kind == prochost.KindService && !s.canManageProc(c, e) {
				return store.WebPage{}, errProcOwner
			}
			if port == 0 {
				port = e.Port
			}
		}
		if port < 1 || port > 65535 {
			return store.WebPage{}, fault.New(fault.BadRequest, "service webpage requires port 1..65535 (or a prochost service with port set)")
		}
		if s.isOwnHTTPPort(nil, port) {
			return store.WebPage{}, fault.New(fault.OwnPort, "cannot proxy to Iridium's own HTTP listen port")
		}
	default:
		return store.WebPage{}, fault.New(fault.BadRequest, "kind must be static or service")
	}

	acc, err := validateWebPageAccess(req.Access)
	if err != nil {
		return store.WebPage{}, fault.As(cmp.Or(fault.Of(err), fault.BadRequest), err)
	}

	now := time.Now().UnixMilli()
	prev, hadPrev, err := s.st.WebPage(id)
	if err != nil {
		return store.WebPage{}, err
	}
	if hadPrev && !s.canManageWebPage(c, prev) {
		return store.WebPage{}, errWebPageOwner
	}
	createdAt := now
	createdBy := cmp.Or(s.callerOwnerID(c), c.session)
	if hadPrev {
		createdAt = prev.CreatedAt
		createdBy = prev.CreatedBy
	}

	rec := store.WebPage{
		ID:         id,
		Scope:      scope,
		Target:     target,
		Title:      title,
		Kind:       kind,
		Path:       resolvedPath,
		Entry:      entry,
		ProcID:     procID,
		Port:       port,
		Access:     acc,
		AllowUsers: req.AllowUsers,
		CreatedBy:  createdBy,
		CreatedAt:  createdAt,
		UpdatedAt:  now,
	}
	if err := s.st.UpsertWebPage(rec); err != nil {
		return store.WebPage{}, err
	}
	s.revokeWebPage(id)
	if hadPrev && (prev.Scope != rec.Scope || prev.Target != rec.Target) {
		s.notifyWebPages(prev.Scope, prev.Target)
	}
	s.notifyWebPages(rec.Scope, rec.Target)
	return rec, nil
}

func (s *Server) webpagesPatch(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	rec, ok, err := s.st.WebPage(id)
	if err != nil {
		s.error(w, r, err)
		return
	}
	if !ok {
		refuse(w, fault.NoSuchWebpage, "webpage not found")
		return
	}
	if !s.canManageWebPage(callerOf(r), rec) {
		s.forbid(w, r, errWebPageOwner)
		return
	}
	var req api.WebPagePatch
	if !readJSON(w, r, &req) {
		return
	}
	c := callerOf(r)
	was := rec

	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" {
			refuse(w, fault.BadRequest, "title cannot be empty")
			return
		}
		rec.Title = t
	}
	if req.Path != nil {
		if rec.Kind != "static" {
			refuse(w, fault.BadRequest, "path applies only to static webpages")
			return
		}
		hp, err := s.hostPath(c, strings.TrimSpace(*req.Path))
		if err != nil {
			refuse(w, fault.BadRequest, err.Error())
			return
		}
		checked, err := s.files.CheckPath(hp)
		if err != nil {
			s.error(w, r, err)
			return
		}
		if _, err := os.Stat(checked); err != nil {
			refuse(w, fault.NoSuchPath, fmt.Sprintf("static path not found: %v", err))
			return
		}
		rec.Path = checked
	}
	if req.Entry != nil {
		e := strings.TrimSpace(*req.Entry)
		if strings.Contains(e, "..") || strings.ContainsAny(e, `/\`) {
			refuse(w, fault.BadRequest, "entry must be a plain file name")
			return
		}
		rec.Entry = e
	}
	if rec.Kind == "static" && rec.Path != "" {
		if st, err := os.Stat(rec.Path); err == nil && st.IsDir() {
			if _, err := s.files.CheckPath(filepath.Join(rec.Path, cmp.Or(rec.Entry, "index.html"))); err != nil {
				s.error(w, r, err)
				return
			}
		}
	}
	if req.ProcID != nil {
		if rec.Kind != "service" {
			refuse(w, fault.BadRequest, "proc_id applies only to service webpages")
			return
		}
		pid := strings.TrimSpace(*req.ProcID)
		if pid != "" {
			if s.Procs == nil {
				refuse(w, fault.NoProcHost, "managed process host unavailable")
				return
			}
			e, ok := s.Procs.Lookup(pid)
			if !ok {
				refuse(w, fault.NoSuchProc, "prochost service not found: "+pid)
				return
			}
			if e.Kind == prochost.KindService && !s.canManageProc(c, e) {
				s.forbid(w, r, errProcOwner)
				return
			}
			if e.Port > 0 && req.Port == nil {
				if s.isOwnHTTPPort(r, e.Port) {
					refuse(w, fault.OwnPort, "cannot proxy to Iridium's own HTTP listen port")
					return
				}
				rec.Port = e.Port
			}
		}
		rec.ProcID = pid
	}
	if req.Port != nil {
		if rec.Kind != "service" {
			refuse(w, fault.BadRequest, "port applies only to service webpages")
			return
		}
		if *req.Port < 1 || *req.Port > 65535 {
			refuse(w, fault.BadRequest, "port must be 1..65535")
			return
		}
		if s.isOwnHTTPPort(r, *req.Port) {
			refuse(w, fault.OwnPort, "cannot proxy to Iridium's own HTTP listen port")
			return
		}
		rec.Port = *req.Port
	}
	if req.Access != nil {
		acc, err := validateWebPageAccess(*req.Access)
		if err != nil {
			refuse(w, fault.BadRequest, err.Error())
			return
		}
		rec.Access = acc
	}
	if req.AllowUsers != nil {
		rec.AllowUsers = *req.AllowUsers
	}
	// The addresses given out end with what they were given for: another name alone ends none.
	served := rec.Path != was.Path || rec.Entry != was.Entry || rec.ProcID != was.ProcID || rec.Port != was.Port ||
		rec.Access != was.Access || !slices.Equal(rec.AllowUsers, was.AllowUsers)
	rec.UpdatedAt = time.Now().UnixMilli()

	if err := s.st.UpsertWebPage(rec); err != nil {
		s.error(w, r, err)
		return
	}
	if served {
		s.revokeWebPage(id)
	}
	s.notifyWebPages(rec.Scope, rec.Target)
	reply(w, http.StatusOK, s.toAPIWebPage(r.Context(), c, rec, true))
}

func (s *Server) webpagesDelete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	rec, ok, err := s.st.WebPage(id)
	if err != nil {
		s.error(w, r, err)
		return
	}
	if !ok {
		refuse(w, fault.NoSuchWebpage, "webpage not found")
		return
	}
	if !s.canManageWebPage(callerOf(r), rec) {
		s.forbid(w, r, errWebPageOwner)
		return
	}
	if _, err := s.st.DeleteWebPage(id); err != nil {
		s.error(w, r, err)
		return
	}
	s.revokeWebPage(id)
	s.notifyWebPages(rec.Scope, rec.Target)
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// serveWebPageProxy serves /w/{tok}/... for sandboxed interactive web pages (static file/dir or
// reverse-proxied local service) without exposing Iridium's cookies or /v1/internal APIs.
func (s *Server) serveWebPageProxy(w http.ResponseWriter, r *http.Request) {
	if _, ok := validWebPageHost(r.Host); !ok {
		http.Error(w, "invalid host header", http.StatusBadRequest)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/w/")
	tok, sub, hasSlash := strings.Cut(rest, "/")
	if tok == "" {
		http.NotFound(w, r)
		return
	}
	pageID, ok := s.wpTokens.resolve(tok)
	if !ok {
		http.Error(w, "webpage session expired or invalid", http.StatusForbidden)
		return
	}
	rec, ok, err := s.st.WebPage(pageID)
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}
	if !hasSlash {
		target := "/w/" + tok + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
		return
	}

	prefixURL, hostOrigin := webPageOriginPrefix(r, tok)
	applyWebPageSandboxHeaders(w.Header(), prefixURL, hostOrigin, rec.Kind == "service")

	switch rec.Kind {
	case "static":
		s.serveWebPageStatic(w, r, rec, tok, sub)
	case "service":
		s.serveWebPageService(w, r, rec, tok, sub, prefixURL, hostOrigin)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) isOwnHTTPPort(r *http.Request, port int) bool {
	if s == nil || port < 1 || port > 65535 {
		return false
	}
	checkAddr := func(addr string) bool {
		if addr == "" {
			return false
		}
		_, ps, err := net.SplitHostPort(addr)
		if err != nil {
			return false
		}
		p, err := strconv.Atoi(ps)
		return err == nil && p == port
	}
	if checkAddr(s.listenConfig().Listen) {
		return true
	}
	if f := s.front.Load(); f != nil {
		if a := f.Addr(); a != nil && checkAddr(a.String()) {
			return true
		}
	}
	if r != nil {
		if la, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok && la != nil && checkAddr(la.String()) {
			return true
		}
	}
	return false
}

// validWebPageHost validates r.Host as a strict HTTP authority (DNS name, IPv4, or bracketed IPv6
// with optional numeric port 1..65535), rejecting semicolons, whitespace, control characters, and
// any CSP token injection syntax. An empty Host returns ("", true).
func validWebPageHost(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	if len(raw) > 255 {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch <= 0x20 || ch >= 0x7f {
			return "", false
		}
		switch ch {
		case ';', ',', '\'', '"', '/', '\\', '?', '#', '@', '%', '*':
			return "", false
		}
	}
	validPort := func(ps string) bool {
		if ps == "" || len(ps) > 5 {
			return false
		}
		for i := 0; i < len(ps); i++ {
			if ps[i] < '0' || ps[i] > '9' {
				return false
			}
		}
		n, err := strconv.Atoi(ps)
		return err == nil && n >= 1 && n <= 65535
	}
	var hostPart string
	if strings.HasPrefix(raw, "[") {
		if strings.HasSuffix(raw, "]") {
			hostPart = raw[1 : len(raw)-1]
		} else {
			h, ps, err := net.SplitHostPort(raw)
			if err != nil || !validPort(ps) || raw != "["+h+"]:"+ps {
				return "", false
			}
			hostPart = h
		}
		addr, err := netip.ParseAddr(hostPart)
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return "", false
		}
		return raw, true
	}
	hostPart = raw
	if strings.Contains(raw, ":") {
		h, ps, err := net.SplitHostPort(raw)
		if err != nil || !validPort(ps) || raw != h+":"+ps {
			return "", false
		}
		hostPart = h
	}
	if hostPart == "" {
		return "", false
	}
	if addr, err := netip.ParseAddr(hostPart); err == nil {
		return raw, addr.Is4()
	}
	trimmed := strings.TrimSuffix(hostPart, ".")
	if trimmed == "" {
		return "", false
	}
	for label := range strings.SplitSeq(trimmed, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for i := 0; i < len(label); i++ {
			ch := label[i]
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-') {
				return "", false
			}
		}
	}
	return raw, true
}

func webPageOriginPrefix(r *http.Request, tok string) (prefixURL, hostOrigin string) {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host, ok := validWebPageHost(r.Host)
	if !ok || host == "" {
		return "'self'", ""
	}
	hostOrigin = scheme + "://" + host
	return hostOrigin + "/w/" + tok + "/", hostOrigin
}

func applyWebPageSandboxHeaders(h http.Header, prefixURL, hostOrigin string, allowWS bool) {
	if prefixURL == "" {
		prefixURL = "'self'"
	}
	connectSrc := prefixURL + " data: blob:"
	if allowWS {
		if strings.HasPrefix(prefixURL, "https://") {
			connectSrc += " wss://" + strings.TrimPrefix(prefixURL, "https://")
		} else if strings.HasPrefix(prefixURL, "http://") {
			connectSrc += " ws://" + strings.TrimPrefix(prefixURL, "http://")
		}
	}
	frameAncestors := "'self'"
	if hostOrigin != "" {
		frameAncestors += " " + hostOrigin
	}
	const viz = "https://persistent.oaistatic.com/plugins/visualize/"
	csp := fmt.Sprintf(
		"sandbox allow-scripts allow-forms allow-downloads allow-popups; "+
			"default-src 'none'; "+
			"script-src 'unsafe-inline' 'unsafe-eval' blob: %s %s; "+
			"style-src 'unsafe-inline' %s %s; "+
			"img-src data: blob: %s; "+
			"font-src data: %s; "+
			"media-src data: blob: %s; "+
			"connect-src %s; "+
			"frame-ancestors %s",
		prefixURL, viz, prefixURL, viz, prefixURL, prefixURL, prefixURL, connectSrc, frameAncestors,
	)
	h.Set("Content-Security-Policy", csp)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Del("X-Frame-Options")
}

func (s *Server) serveWebPageStatic(w http.ResponseWriter, r *http.Request, rec store.WebPage, tok, sub string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, err := s.files.CheckPath(rec.Path); err != nil {
		http.Error(w, "forbidden path", http.StatusForbidden)
		return
	}
	rootReal, err := filepath.EvalSymlinks(rec.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := s.files.CheckPath(rootReal); err != nil {
		http.Error(w, "forbidden path", http.StatusForbidden)
		return
	}
	st, err := os.Stat(rootReal)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var (
		targetFile string
		targetInfo os.FileInfo
	)
	if !st.IsDir() {
		if sub != "" && sub != filepath.Base(rootReal) {
			http.NotFound(w, r)
			return
		}
		targetFile = rootReal
		targetInfo = st
	} else {
		cleaned := path.Clean("/" + sub)
		if cleaned == "/" {
			cleaned = "/" + cmp.Or(rec.Entry, "index.html")
		}
		parts := strings.Split(strings.TrimPrefix(cleaned, "/"), "/")
		for _, part := range parts {
			if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".") {
				http.Error(w, "forbidden path", http.StatusForbidden)
				return
			}
		}
		cand := filepath.Join(append([]string{rootReal}, parts...)...)
		candReal, err := filepath.EvalSymlinks(cand)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if candReal != rootReal && !pathsafe.Within(candReal, rootReal) {
			http.Error(w, "forbidden path", http.StatusForbidden)
			return
		}
		cst, err := os.Stat(candReal)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if cst.IsDir() {
			idx := filepath.Join(candReal, cmp.Or(rec.Entry, "index.html"))
			idxReal, err := filepath.EvalSymlinks(idx)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			if idxReal != rootReal && !pathsafe.Within(idxReal, rootReal) {
				http.Error(w, "forbidden path", http.StatusForbidden)
				return
			}
			ist, err := os.Stat(idxReal)
			if err != nil || ist.IsDir() {
				http.NotFound(w, r)
				return
			}
			targetFile = idxReal
			targetInfo = ist
		} else {
			targetFile = candReal
			targetInfo = cst
		}
	}
	if _, err := s.files.CheckPath(targetFile); err != nil {
		http.Error(w, "forbidden path", http.StatusForbidden)
		return
	}

	ext := strings.ToLower(filepath.Ext(targetFile))
	if ext == ".html" || ext == ".htm" {
		const maxStaticHTML = 8 << 20
		if targetInfo.Size() > maxStaticHTML {
			http.Error(w, "HTML file too large", http.StatusRequestEntityTooLarge)
			return
		}
		theme := r.URL.Query().Get("theme")
		layout := r.URL.Query().Get("layout")
		etag := webPageHTMLETag(targetInfo, tok, theme, layout)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", etag)
		w.Header().Set("Last-Modified", targetInfo.ModTime().UTC().Format(http.TimeFormat))
		w.Header().Add("Vary", "Accept-Encoding")
		if webPageETagMatch(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		b, err := os.ReadFile(targetFile)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if len(b) > maxStaticHTML {
			http.Error(w, "HTML file too large", http.StatusRequestEntityTooLarge)
			return
		}
		injected := injectWebPageRuntime(b, tok, theme, layout)
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(injected)))
			w.WriteHeader(http.StatusOK)
			return
		}
		if webPageAcceptsGzip(r) && len(injected) >= webPageGzipMinBytes {
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			gz := webPageGzips.Get().(*gzip.Writer)
			gz.Reset(w)
			_, _ = gz.Write(injected)
			_ = gz.Close()
			webPageGzips.Put(gz)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(injected)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(injected)
		return
	}

	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, targetInfo.ModTime().UnixNano(), targetInfo.Size()))
	if webPageCompressibleExt(ext) && r.Method == http.MethodGet && r.Header.Get("Range") == "" {
		w.Header().Add("Vary", "Accept-Encoding")
		if webPageAcceptsGzip(r) && targetInfo.Size() >= webPageGzipMinBytes {
			gw := &webPageGzipResponseWriter{ResponseWriter: w}
			defer gw.close()
			http.ServeFile(gw, r, targetFile)
			return
		}
	}
	http.ServeFile(w, r, targetFile)
}

func webPageHTMLETag(info os.FileInfo, tok, theme, layout string) string {
	if theme != "dark" && theme != "light" {
		theme = "light"
	}
	if layout != "phone" && layout != "desktop" {
		layout = "desktop"
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00%d\x00%d\x00%s\x00%s\x00%s", webPageShimVersion, info.ModTime().UnixNano(), info.Size(), tok, theme, layout)
	return fmt.Sprintf(`"%x"`, h.Sum(nil)[:8])
}

func webPageETagMatch(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	clean := func(s string) string {
		s = strings.TrimSpace(s)
		return strings.TrimPrefix(s, "W/")
	}
	want := clean(etag)
	for part := range strings.SplitSeq(header, ",") {
		p := clean(part)
		if p == "*" || p == want {
			return true
		}
	}
	return false
}

func webPageAcceptsGzip(r *http.Request) bool {
	for part := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		enc, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(enc), "gzip") {
			continue
		}
		if q, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if f, err := strconv.ParseFloat(strings.TrimSpace(q), 64); err == nil && f == 0 {
				return false
			}
		}
		return true
	}
	return false
}

func webPageCompressibleExt(ext string) bool {
	switch ext {
	case ".js", ".mjs", ".cjs", ".css", ".json", ".svg", ".xml", ".txt", ".csv", ".map", ".wasm":
		return true
	default:
		return false
	}
}

type webPageGzipResponseWriter struct {
	http.ResponseWriter
	decided bool
	gz      *gzip.Writer
}

func (z *webPageGzipResponseWriter) decide(status int) {
	if z.decided {
		return
	}
	z.decided = true
	h := z.Header()
	if status == http.StatusOK && h.Get("Content-Encoding") == "" {
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		z.gz = webPageGzips.Get().(*gzip.Writer)
		z.gz.Reset(z.ResponseWriter)
	}
}

func (z *webPageGzipResponseWriter) WriteHeader(status int) {
	z.decide(status)
	z.ResponseWriter.WriteHeader(status)
}

func (z *webPageGzipResponseWriter) Write(b []byte) (int, error) {
	if !z.decided {
		z.decide(http.StatusOK)
	}
	if z.gz != nil {
		return z.gz.Write(b)
	}
	return z.ResponseWriter.Write(b)
}

func (z *webPageGzipResponseWriter) close() {
	if z.gz != nil {
		_ = z.gz.Close()
		webPageGzips.Put(z.gz)
		z.gz = nil
	}
}

func (s *Server) serveWebPageService(w http.ResponseWriter, r *http.Request, rec store.WebPage, tok, sub, prefixURL, hostOrigin string) {
	port, _ := s.resolveWebPagePort(r.Context(), rec)
	if port < 1 || port > 65535 {
		http.Error(w, "service has no active port", http.StatusBadGateway)
		return
	}
	if s.isOwnHTTPPort(r, port) {
		http.Error(w, "cannot proxy to Iridium's own HTTP listen port", http.StatusForbidden)
		return
	}
	upstream, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	reqTheme := r.URL.Query().Get("theme")
	reqLayout := r.URL.Query().Get("layout")
	clientGzip := webPageAcceptsGzip(r) && r.Method != http.MethodHead
	proxy := &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(upstream)
			pr.Out.Host = upstream.Host
			pr.Out.URL.Path = "/" + sub
			pr.Out.URL.RawPath = ""
			// Never forward Iridium cookies or auth headers to user/agent backend services.
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("Authorization")
			// Disable upstream compression for HTML navigation requests so theme shim injects cleanly.
			if strings.Contains(pr.In.Header.Get("Accept"), "text/html") {
				pr.Out.Header.Del("Accept-Encoding")
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			applyWebPageSandboxHeaders(resp.Header, prefixURL, hostOrigin, true)
			ct := strings.ToLower(resp.Header.Get("Content-Type"))
			if strings.Contains(ct, "text/html") && resp.Header.Get("Content-Encoding") == "" {
				body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
				_ = resp.Body.Close()
				if err != nil {
					return err
				}
				injected := injectWebPageRuntime(body, tok, reqTheme, reqLayout)
				// Injected runtime modifies HTML bytes, so upstream validators no longer match.
				resp.Header.Del("ETag")
				resp.Header.Del("Content-MD5")
				resp.Header.Add("Vary", "Accept-Encoding")
				outBytes := injected
				if clientGzip && len(injected) >= webPageGzipMinBytes {
					var buf bytes.Buffer
					gz := webPageGzips.Get().(*gzip.Writer)
					gz.Reset(&buf)
					_, _ = gz.Write(injected)
					_ = gz.Close()
					webPageGzips.Put(gz)
					outBytes = buf.Bytes()
					resp.Header.Set("Content-Encoding", "gzip")
				}
				resp.Body = io.NopCloser(bytes.NewReader(outBytes))
				resp.ContentLength = int64(len(outBytes))
				resp.Header.Set("Content-Length", strconv.Itoa(len(outBytes)))
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, err error) {
			applyWebPageSandboxHeaders(rw.Header(), prefixURL, hostOrigin, true)
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			rw.Header().Set("Cache-Control", "no-store")
			rw.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(rw, `<!doctype html><meta charset="utf-8"><body style="margin:0;height:100dvh;display:grid;place-items:center;font-family:system-ui,sans-serif;color:#666;background:transparent"><div style="text-align:center;padding:16px"><div style="font-size:14px;font-weight:600;margin-bottom:6px">服务未响应 (127.0.0.1:%d)</div><div style="font-size:12px;opacity:.8">%s</div></div><script>(()=>{let vis=true,at=Date.now(),t=0;const arm=()=>{clearTimeout(t);t=0;if(!vis||document.visibilityState==="hidden")return;const left=Math.max(0,5000-(Date.now()-at));t=setTimeout(()=>location.reload(),left)};addEventListener("message",e=>{const d=e.data;if(d&&d.type==="ir-stage-visibility"&&typeof d.visible==="boolean"){vis=d.visible;arm()}});document.addEventListener("visibilitychange",arm);arm()})()</script></body>`, port, html.EscapeString(err.Error()))
		},
	}
	proxy.ServeHTTP(w, r)
}

func injectWebPageRuntime(doc []byte, tok, theme, layout string) []byte {
	if theme != "dark" && theme != "light" {
		theme = "light"
	}
	if layout != "phone" && layout != "desktop" {
		layout = "desktop"
	}
	base := "/w/" + tok
	shim := fmt.Sprintf(`<style data-ir-stage>
:root{color-scheme:light dark;--ir-paper:#fdfdfd;--ir-ink:#292929;--ir-ink-2:#666666;--ir-ink-3:#8c8c8c;--ir-fill:#f1f1f2;--ir-edge:rgba(0,0,0,.085);--ir-run:#2ea45f;--ir-need:#d98e2b;--ir-err:#d9483b}
:root[data-theme="dark"]{--ir-paper:#19191b;--ir-ink:#ededef;--ir-ink-2:#a8a8b0;--ir-ink-3:#7c7c85;--ir-fill:#252529;--ir-edge:rgba(255,255,255,.1);--ir-run:#3fc276;--ir-need:#e8a445;--ir-err:#eb6255}
html,body{min-height:100%%}
</style><script data-ir-stage>(()=>{const r=document.documentElement;window.__IR_BASE__=%q;const apply=(t,l,v)=>{if(t==="dark"||t==="light"){r.dataset.theme=t;r.style.colorScheme=t}if(l==="phone"||l==="desktop")r.dataset.layout=l;if(v&&typeof v==="object")for(const[k,val]of Object.entries(v))if(k.startsWith("--ir-")&&typeof val==="string")r.style.setProperty(k,val)};apply(%q,%q);addEventListener("message",e=>{const d=e.data;if(d&&d.type==="ir-stage-theme")apply(d.theme,d.layout,d.vars)})})()</script>`, base, theme, layout)

	start := bytes.TrimSpace(bytes.TrimPrefix(doc, []byte("\xef\xbb\xbf")))
	lower := bytes.ToLower(start[:min(len(start), 2048)])
	if !bytes.Contains(lower, []byte("<!doctype")) && !bytes.Contains(lower, []byte("<html")) {
		head := []byte(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` + shim)
		return append(head, start...)
	}
	if idx := bytes.Index(bytes.ToLower(doc), []byte("</head>")); idx >= 0 {
		out := make([]byte, 0, len(doc)+len(shim))
		out = append(out, doc[:idx]...)
		out = append(out, shim...)
		out = append(out, doc[idx:]...)
		return out
	}
	return append(append([]byte{}, doc...), shim...)
}

// Keep prochost imported cleanly when resolving service states.
var _ = prochost.KindService
