package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"marquee/internal/auth"
	"marquee/internal/media"
	"marquee/internal/store"
)

// Saved styles for "Video from images" live on a node like media: everyone
// working at the node or below it can start a video from them.

const maxStyleName = 60

type styleDTO struct {
	*store.SlideshowStyle
	OwnerName string `json:"owner_name"`
	CanDelete bool   `json:"can_delete"`
}

func (s *Server) listStyles(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.nodeParam(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermView) {
		forbidden(w)
		return
	}
	styles, err := s.store.StylesOn(r.Context(), n.AncestorIDs())
	if err != nil {
		s.fail(w, err)
		return
	}
	nodeOf := s.nodeLookup(r)
	out := []styleDTO{}
	for _, st := range styles {
		owner := nodeOf(st.NodeID)
		if owner == nil || !s.canSeeOwned(u, owner, nodeOf) {
			continue
		}
		out = append(out, styleDTO{SlideshowStyle: st, OwnerName: owner.Name, CanDelete: auth.Can(u, owner, auth.PermCreate)})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createStyle(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var in struct {
		NodeID int64                `json:"node_id"`
		Name   string               `json:"name"`
		Style  media.SlideshowStyle `json:"style"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	n, err := s.store.Node(r.Context(), in.NodeID)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !auth.Can(u, n, auth.PermCreate) {
		forbidden(w)
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > maxStyleName {
		writeErr(w, http.StatusBadRequest, "name the style (up to 60 characters)")
		return
	}
	if err := in.Style.Normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, _ := json.Marshal(in.Style)
	st, err := s.store.CreateStyle(r.Context(), n.ID, name, string(raw), u.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.audit(r, "style.create", n.ID, name)
	writeJSON(w, http.StatusCreated, styleDTO{SlideshowStyle: st, OwnerName: n.Name, CanDelete: auth.Can(u, n, auth.PermCreate)})
}

func (s *Server) deleteStyle(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	st, err := s.store.Style(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	owner, err := s.store.Node(r.Context(), st.NodeID)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !auth.Can(u, owner, auth.PermCreate) {
		forbidden(w)
		return
	}
	if err := s.store.DeleteStyle(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	s.audit(r, "style.delete", owner.ID, st.Name)
	w.WriteHeader(http.StatusNoContent)
}
