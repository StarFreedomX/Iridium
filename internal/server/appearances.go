package server

import (
	"cmp"
	"net/http"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/session"
	"github.com/kumoSleeping/iridium/internal/sessions"
	"github.com/kumoSleeping/iridium/internal/store"
)

func (s *Server) appearanceBy(id string) (api.Appearance, error) {
	a, ok, err := s.st.Appearance(id)
	if err == nil && !ok {
		err = fault.New(fault.NotFound, "no such appearance")
	}
	return a, err
}

func (s *Server) appearancesGet(w http.ResponseWriter, r *http.Request) {
	if s.nodeAsk(w, r, "/v1/internal/appearances") {
		return
	}
	out, err := s.st.Appearances(s.memberOf(callerOf(r)))
	if err != nil {
		s.error(w, r, err)
		return
	}
	faces := s.knownFaces()
	glyph := r.URL.Query().Has("glyph")
	for i, a := range out {
		out[i].Avatar = cardAvatarURL(faces, store.AppearanceProfileKey(a.ID), "appearances/"+a.ID, glyph)
	}
	reply(w, 200, out)
}

func (s *Server) appearancePost(w http.ResponseWriter, r *http.Request) {
	var req api.NewAppearance
	if !readJSON(w, r, &req) {
		return
	}
	a := api.Appearance{ID: session.NewChannelID(), Name: req.Name, Folder: req.Folder, Sort: req.Sort}
	if req.Over != "" {
		old, err := s.appearanceBy(req.Over)
		if err != nil {
			s.error(w, r, err)
			return
		}
		a.ID, a.Sort = old.ID, old.Sort
		a.Name, a.Folder = cmp.Or(req.Name, old.Name), cmp.Or(req.Folder, old.Folder)
	}
	var src *sessions.Avatar
	if req.Session != "" {
		card, err := s.savedCard(r, req.Session, api.FaceFromAppearance)
		if err != nil {
			s.error(w, r, err)
			return
		}
		a.Name = cmp.Or(a.Name, card.name)
		src = card.portrait
		if src == nil {
			refuse(w, fault.BadRequest, "custom avatar required")
			return
		}

	}
	if src == nil && req.Avatar == "" {
		refuse(w, fault.BadRequest, "avatar required")
		return
	}
	s.saveAppearance(w, r, a, strp(req.Avatar), src)
}

func (s *Server) appearancePatch(w http.ResponseWriter, r *http.Request) {
	var p api.AppearancePatch
	if !readJSON(w, r, &p) {
		return
	}
	a, err := s.appearanceBy(r.PathValue("id"))
	if err != nil {
		s.error(w, r, err)
		return
	}
	if p.Name != nil {
		a.Name = *p.Name
	}
	if p.Folder != nil {
		a.Folder = *p.Folder
	}
	if p.Sort != nil {
		a.Sort = *p.Sort
	}
	s.saveAppearance(w, r, a, p.Avatar, nil)
}

func (s *Server) saveAppearance(w http.ResponseWriter, r *http.Request, a api.Appearance, avatar *string, src *sessions.Avatar) {
	if err := cardFields(&a.Name, &a.Folder); err != nil {
		s.error(w, r, err)
		return
	}
	key := store.AppearanceProfileKey(a.ID)
	if err := s.saveCard(r, key, avatar, src, func() error { return s.st.PutAppearance(a) }); err != nil {
		s.error(w, r, err)
		return
	}
	s.hub.Set("appearances", s.appearancesSeq.Add(1))
	a.Avatar = cardAvatarURL(s.knownFaces(), key, "appearances/"+a.ID, false)
	reply(w, 200, a)
}

func (s *Server) appearanceDelete(w http.ResponseWriter, r *http.Request) {
	a, err := s.appearanceBy(r.PathValue("id"))
	if err != nil {
		s.error(w, r, err)
		return
	}
	ids := s.cardSessions(store.AppearanceProfileKey(a.ID))
	if err = s.st.DeleteAppearance(a.ID); err != nil {
		s.error(w, r, err)
		return
	}
	s.hub.Set("appearances", s.appearancesSeq.Add(1))
	s.refreshCardFaces(ids)
	reply(w, 200, map[string]bool{"ok": true})
}
