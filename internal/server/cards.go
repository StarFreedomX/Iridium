package server

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kumoSleeping/iridium/internal/access"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

func (s *Server) cardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/internal/model-uses", s.nonGuestOr(s.readsChoices, s.modelUses))
	mux.HandleFunc("DELETE /v1/internal/model-uses", s.nonGuestOnly(s.modelUseDelete))
	templateRoot := func(*http.Request) string { return "/v1/internal/templates" }
	templatePath := func(r *http.Request) string { return "/v1/internal/templates/" + url.PathEscape(r.PathValue("id")) }
	mux.HandleFunc("GET /v1/internal/templates", s.nonGuestOr(s.readsCardLibrary, s.templatesGet))
	mux.HandleFunc("POST /v1/internal/templates", s.nodeGuard(templateRoot, nodeJSON, s.canAdmin, s.templatePost))
	mux.HandleFunc("PATCH /v1/internal/templates/{id}", s.nodeGuard(templatePath, nodeJSON, s.canAdmin, s.templatePatch))
	mux.HandleFunc("DELETE /v1/internal/templates/{id}", s.nodeGuard(templatePath, nil, s.canAdmin, s.templateDelete))
	mux.HandleFunc("GET /v1/internal/templates/{id}/avatar", s.cardFace(store.TemplateProfileKey))
	appearanceRoot := func(*http.Request) string { return "/v1/internal/appearances" }
	appearancePath := func(r *http.Request) string { return "/v1/internal/appearances/" + url.PathEscape(r.PathValue("id")) }
	mux.HandleFunc("GET /v1/internal/appearances", s.nonGuestOr(s.readsCardLibrary, s.appearancesGet))
	mux.HandleFunc("POST /v1/internal/appearances", s.nodeGuard(appearanceRoot, nodeJSON, s.canAdmin, s.appearancePost))
	mux.HandleFunc("PATCH /v1/internal/appearances/{id}", s.nodeGuard(appearancePath, nodeJSON, s.canAdmin, s.appearancePatch))
	mux.HandleFunc("DELETE /v1/internal/appearances/{id}", s.nodeGuard(appearancePath, nil, s.canAdmin, s.appearanceDelete))
	mux.HandleFunc("GET /v1/internal/appearances/{id}/avatar", s.cardFace(store.AppearanceProfileKey))
	mux.HandleFunc("GET /v1/internal/personas", s.nonGuestOr(s.readsChoices, s.personasGet))
	mux.HandleFunc("GET /v1/internal/favorites", s.favoritesGet)
	mux.HandleFunc("PUT /v1/internal/favorites", s.favoritesPut)
	mux.HandleFunc("PATCH /v1/internal/favorites", s.favoritesPatch)
}

func linkOffersAgent(l serverlink.Link, agent string) bool {
	return slices.ContainsFunc(l.Offered, func(o serverlink.Offer) bool {
		return string(o.Agent) == agent || o.Login == agent
	})
}

func (s *Server) linkUsesAgent(c caller, l serverlink.Link, agent string) bool {
	if !linkOffersAgent(l, agent) {
		return false
	}
	use, _ := s.agentRights(c, api.Agent(agent))
	return use
}

var errKindNotOffered = &access.Denied{What: "an agent this Link does not offer"}

func (s *Server) kindNotOffered(r *http.Request, kind string) error {
	d := errKindNotOffered.Because("it needs " + kind + " in Harness on " + s.ownName())
	d.Grant = s.grantHarness(callerOf(r), kind)
	return d
}

func validLabel(s string) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > 32 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

// errFolder: what a folder refused is told.
const errFolder = "folder: at most two levels split by /, each one line of 1 to 32 characters"

// cardFolder is folder for both card libraries: segments split by "/", each trimmed, one line, at most
// 32 characters and not empty; at most two (kumo, 2026-12-15). "" (or blank) is none.
func cardFolder(folder string) (string, bool) {
	if strings.TrimSpace(folder) == "" {
		return "", true
	}
	segs := strings.Split(folder, "/")
	if len(segs) > 2 {
		return "", false
	}
	for i, seg := range segs {
		seg = strings.TrimSpace(seg)
		if seg == "" || !validLabel(seg) {
			return "", false
		}
		segs[i] = seg
	}
	return strings.Join(segs, "/"), true
}

func strp(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func (s *Server) userOf(c caller, via string) (string, bool) {
	via = cmp.Or(via, c.session)
	if c.byAgent() || (c.socket && via != "") {
		o, ok := s.originOf(via)
		if !ok {
			return "", false
		}
		return s.memberOf(caller{Identity: o}), true
	}
	return s.memberOf(c), true
}

// cardCaller identifies the person whose avatar file may be read at creation.
type cardCaller struct{}

func (s *Server) resolveCards(req *api.NewSession) error {
	if req.Template != "" {
		t, err := s.templateBy(req.Template)
		if err != nil {
			return err
		}
		req.RoleLabel = cmp.Or(req.RoleLabel, t.Name)
		req.Persona = cmp.Or(req.Persona, t.Persona)
	}
	if req.Appearance != "" {
		if _, err := s.appearanceBy(req.Appearance); err != nil {
			return err
		}
	}
	if !validLabel(req.RoleLabel) {
		return fmt.Errorf("%w: invalid template name", session.ErrBadRequest)
	}
	var err error
	req.Persona, err = persona(req.Persona)
	return err
}

func (s *Server) initSessionCard(c caller, id string, req api.NewSession) error {
	if req.RoleLabel == "" && req.Persona == "" && req.Template == "" && req.Appearance == "" && req.Avatar == "" && req.TemplateAvatar == "" {
		return nil
	}
	key := store.ChannelProfileKey(id)
	p := store.Profile{Role: req.RoleLabel, Persona: req.Persona, FaceAppearance: req.Appearance, FaceTemplate: req.Template}
	dir := place.Place{App: req.Computer, Path: req.Cwd}
	if req.Template == "" && req.TemplateAvatar != "" {
		snapshot := store.SessionTemplateProfileKey(id)
		var face store.Profile
		if _, err := s.setFace(c, snapshot, &face, &req.TemplateAvatar, dir, true); err != nil {
			return err
		}
		if err := s.st.SetProfile(snapshot, face); err != nil {
			return err
		}
	}
	if _, err := s.setFace(c, key, &p, strp(req.Avatar), dir, true); err != nil {
		return err
	}
	return s.st.SetProfile(key, p)
}

func (s *Server) noteCards(who string, req api.NewSession) {
	if req.Template != "" {
		if err := s.st.TemplateUsed(who, req.Template); err != nil {
			s.logf("template use: %v", err)
		} else {
			s.hub.Set("templates", s.templatesSeq.Add(1))
		}
	}
	if req.Appearance != "" {
		if err := s.st.AppearanceUsed(who, req.Appearance); err != nil {
			s.logf("appearance use: %v", err)
		} else {
			s.hub.Set("appearances", s.appearancesSeq.Add(1))
		}
	}
}

func cardFields(name, folder *string) error {
	*name = strings.TrimSpace(*name)
	if *name == "" || !validLabel(*name) {
		return fmt.Errorf("%w: name: one line of 1 to 32 characters", session.ErrBadRequest)
	}
	var ok bool
	if *folder, ok = cardFolder(*folder); !ok {
		return fmt.Errorf("%w: %s", session.ErrBadRequest, errFolder)
	}
	return nil
}

// savedCard reads the source under the caller's permissions, including shared channels.
func (s *Server) savedCard(r *http.Request, ref string, target api.FaceFrom) (nodeCard, error) {
	c := callerOf(r)
	ctx := r.Context()
	if app, sid, far := s.remoteID(ref); far {
		return s.cardFromNode(ctx, c, app, sid, target)
	}
	id, err := s.sessionArg(ctx, c, ref)
	if err != nil {
		return nodeCard{}, err
	}
	if _, err = s.using(c, id); err != nil {
		return nodeCard{}, err
	}
	card, err := s.ss.Card(ctx, id)
	if err != nil {
		return nodeCard{}, err
	}
	out := nodeCard{name: s.ch.Shown(id), label: card.Role, persona: card.Persona}
	if !copyPortrait(target, card.FaceInfo) {
		return out, nil
	}
	face := &sessions.Avatar{Glyph: cmp.Or(card.Glyph, card.FaceGlyph)}
	if face.Glyph == "" {
		face.Image, face.Version, err = s.ss.Face(ctx, id)
		if err != nil {
			return nodeCard{}, err
		}
		face.Large, _, _ = s.ss.Face(ctx, id, "large")
	}
	out.portrait = face
	return out, nil
}

// Save a chosen picture, never the model fallback. A separate appearance
// should not become the template default.
func copyPortrait(target api.FaceFrom, face *api.FaceInfo) bool {
	if target == api.FaceFromNone || face == nil {
		return false
	}
	return face.From == api.FaceFromOwn || face.From == api.FaceFromTemplate ||
		(target == api.FaceFromAppearance && face.From == api.FaceFromAppearance)
}

// A linked library hands out the original glyph for copying, not the rendered SVG.
func cardAvatarURL(faces knownFaces, key, path string, glyph bool) string {
	if glyph && faces.Glyphs[key] != "" {
		return faces.Glyphs[key]
	}
	if _, v, ok := faceIn(faces, key, ""); ok {
		return "/v1/internal/" + path + "/avatar?v=" + v
	}
	return ""
}

func (s *Server) cardFace(key func(string) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		img, v, ok := s.faceSize(key(r.PathValue("id")), "", r.URL.Query().Get("size") == "large")
		if !ok {
			refuse(w, fault.NotFound, "no avatar")
			return
		}
		serveFace(w, r, img, v)
	}
}

// Validate the picture before changing the card. A nil picture preserves it on edits.
func (s *Server) saveCard(r *http.Request, key string, avatar *string, src *sessions.Avatar, write func() error) error {
	if avatar != nil {
		face, err := s.faceMade(callerOf(r), *avatar, place.Place{}, true)
		if err != nil {
			return err
		}
		src = &face
	}
	if err := write(); err != nil {
		return err
	}
	if src == nil {
		return nil
	}
	var p store.Profile
	if err := s.putFace(key, &p, *src); err != nil {
		return err
	}
	if err := s.st.SetProfile(key, p); err != nil {
		return err
	}
	s.refreshCardFaces(s.cardSessions(key))
	return nil
}
