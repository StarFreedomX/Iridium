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
	serverlink "github.com/kumoSleeping/iridium/internal/link"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/session"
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
	appearanceRoot := func(*http.Request) string { return "/v1/internal/appearances" }
	appearancePath := func(r *http.Request) string { return "/v1/internal/appearances/" + url.PathEscape(r.PathValue("id")) }
	mux.HandleFunc("GET /v1/internal/appearances", s.nonGuestOr(s.readsCardLibrary, s.appearancesGet))
	mux.HandleFunc("POST /v1/internal/appearances", s.nodeGuard(appearanceRoot, nodeJSON, s.canAdmin, s.appearancePost))
	mux.HandleFunc("PATCH /v1/internal/appearances/{id}", s.nodeGuard(appearancePath, nodeJSON, s.canAdmin, s.appearancePatch))
	mux.HandleFunc("DELETE /v1/internal/appearances/{id}", s.nodeGuard(appearancePath, nil, s.canAdmin, s.appearanceDelete))
	mux.HandleFunc("GET /v1/internal/appearances/{id}/avatar", s.appearanceFace)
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
	if req.ForChannel && (s.ch.GiveName == nil || req.Nick != "") {
		if err := s.assignPoolName(id, req.Nick, req.AutoNick); err != nil {
			return err
		}
	} else if req.Nick != "" {
		if err := s.ch.SetName(id, req.Nick); err != nil {
			return err
		}
	}
	if req.RoleLabel == "" && req.Persona == "" && req.Appearance == "" && req.Avatar == "" {
		return nil
	}
	key := store.ChannelProfileKey(id)
	p := store.Profile{Role: req.RoleLabel, Persona: req.Persona, FaceAppearance: req.Appearance}
	if _, err := s.setFace(c, key, &p, strp(req.Avatar), place.Place{App: req.Computer, Path: req.Cwd}, true); err != nil {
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
func (s *Server) savedCard(r *http.Request, ref string, face bool) (nodeCard, error) {
	c := callerOf(r)
	ctx := r.Context()
	if app, sid, far := s.remoteID(ref); far {
		return s.cardFromNode(ctx, c, app, sid)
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
	out := nodeCard{name: s.ch.Shown(id), label: card.Role, persona: card.Persona, faceInfo: card.FaceInfo}
	if face && card.FaceInfo != nil && (card.FaceInfo.From == api.FaceFromOwn || card.FaceInfo.From == api.FaceFromAppearance) {
		out.avatar = cmp.Or(card.Glyph, card.FaceGlyph)
		if out.avatar == "" {
			out.img, out.v, err = s.ss.Face(ctx, id)
			if err != nil {
				return nodeCard{}, err
			}
			out.large, _, _ = s.ss.Face(ctx, id, "large")
		}
	}
	return out, nil
}
