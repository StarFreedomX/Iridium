package server

import (
	"cmp"
	"net/http"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/fault"
	"github.com/kumoSleeping/iridium/internal/place"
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

func appearanceURL(a *api.Appearance, faces knownFaces) {
	if _, v, ok := faceIn(faces, store.AppearanceProfileKey(a.ID), ""); ok {
		a.Avatar = "/v1/internal/appearances/" + a.ID + "/avatar?v=" + v
	}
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
	// A card copied to another node needs the glyph itself, not its rendered SVG.
	glyph := r.URL.Query().Has("glyph")
	for i := range out {
		if glyph {
			if g := faces.profile(store.AppearanceProfileKey(out[i].ID)).Avatar; g != "" {
				out[i].Avatar = g
				continue
			}
		}
		appearanceURL(&out[i], faces)
	}
	reply(w, 200, out)
}

func (s *Server) appearanceFace(w http.ResponseWriter, r *http.Request) {
	img, v, ok := s.faceSize(store.AppearanceProfileKey(r.PathValue("id")), "", r.URL.Query().Get("size") == "large")
	if !ok {
		refuse(w, fault.NotFound, "no avatar")
		return
	}
	serveFace(w, r, img, v)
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
		card, err := s.savedCard(r, req.Session, true)
		if err != nil {
			s.error(w, r, err)
			return
		}
		a.Name = cmp.Or(a.Name, card.name)
		if card.faceInfo == nil || (card.faceInfo.From != api.FaceFromOwn && card.faceInfo.From != api.FaceFromAppearance) || (len(card.img) == 0 && card.avatar == "") {
			refuse(w, fault.BadRequest, "custom avatar required")
			return
		}

		src = &sessions.Avatar{Image: card.img, Large: card.large, Glyph: card.avatar, Version: card.v}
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
	if avatar != nil {
		face, err := s.faceMade(callerOf(r), *avatar, place.Place{}, true)
		if err != nil {
			s.error(w, r, err)
			return
		}
		src = &face
	}
	if err := s.st.PutAppearance(a); err != nil {
		s.error(w, r, err)
		return
	}
	if src != nil {
		key := store.AppearanceProfileKey(a.ID)
		var p store.Profile
		if err := s.putFace(key, &p, *src); err != nil {
			s.error(w, r, err)
			return
		}
		if err := s.st.SetProfile(key, p); err != nil {
			s.error(w, r, err)
			return
		}
		s.cardsChanged(true)
		s.refreshAppearance(a.ID)
	}
	s.hub.Set("appearances", s.appearancesSeq.Add(1))
	appearanceURL(&a, s.knownFaces())
	reply(w, 200, a)
}

func (s *Server) appearanceDelete(w http.ResponseWriter, r *http.Request) {
	a, err := s.appearanceBy(r.PathValue("id"))
	if err != nil {
		s.error(w, r, err)
		return
	}
	ids := s.appearanceSessions(a.ID)
	if err = s.st.DeleteAppearance(a.ID); err != nil {
		s.error(w, r, err)
		return
	}
	s.hub.Set("appearances", s.appearancesSeq.Add(1))
	s.cardsChanged(true)
	if len(ids) > 0 {
		s.m.Refresh(ids)
	}
	reply(w, 200, map[string]bool{"ok": true})
}
