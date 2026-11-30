package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"marquee/internal/auth"
	"marquee/internal/media"
	"marquee/internal/store"
)

// A client's brand is set on the client (or a site) and inherited by
// everything below, like the upload processing. The editors offer it first:
// its colours lead the swatches, its font is the default and its logo can go
// into a corner of a video.

type Brand struct {
	LogoID int64    `json:"logo_id,omitempty"`
	Colors []string `json:"colors"` // #rrggbb, at most maxBrandColors
	Font   string   `json:"font,omitempty"`
}

const maxBrandColors = 5

var brandColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

type brandDTO struct {
	Brand    Brand     `json:"brand"`
	Logo     *mediaDTO `json:"logo"` // nil when none or no longer there
	Own      bool      `json:"own"`
	FromID   int64     `json:"from_node_id"` // 0 = none set above
	FromName string    `json:"from_name,omitempty"`
	CanEdit  bool      `json:"can_edit"`
}

// nodeBrand returns the brand that applies at n and the node it is set on
// (0: none anywhere above).
func (s *Server) nodeBrand(ctx context.Context, n *store.Node) (Brand, int64, error) {
	chain := n.AncestorIDs()
	set, err := s.store.NodeBrands(ctx, chain)
	if err != nil {
		return Brand{}, 0, err
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if raw, ok := set[chain[i]]; ok {
			var b Brand
			if err := json.Unmarshal([]byte(raw), &b); err != nil {
				return Brand{}, 0, err
			}
			return b, chain[i], nil
		}
	}
	return Brand{}, 0, nil
}

func (s *Server) getNodeBrand(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermView) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	b, from, err := s.nodeBrand(r.Context(), n)
	if err != nil {
		s.fail(w, err)
		return
	}
	if b.Colors == nil {
		b.Colors = []string{}
	}
	out := brandDTO{Brand: b, Own: from == n.ID, FromID: from, CanEdit: auth.Can(u, n, auth.PermAdmin)}
	if from != 0 {
		if fn, err := s.store.Node(r.Context(), from); err == nil {
			out.FromName = fn.Name
		}
	}
	if b.LogoID != 0 {
		nodeOf := s.nodeLookup(r)
		if m, msg := s.usableMedia(r.Context(), n, b.LogoID, "image", nodeOf); msg == "" {
			d := s.toMediaDTO(u, m, nodeOf)
			out.Logo = &d
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// setNodeBrand sets the brand for n and everything below; null inherits again.
func (s *Server) setNodeBrand(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermAdmin) {
		forbidden(w)
		return
	}
	var in struct {
		Brand *Brand `json:"brand"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	raw := ""
	if b := in.Brand; b != nil {
		if len(b.Colors) > maxBrandColors {
			writeErr(w, http.StatusBadRequest, "too many colours")
			return
		}
		colors := []string{}
		for _, c := range b.Colors {
			c = strings.ToLower(c)
			if !brandColor.MatchString(c) {
				writeErr(w, http.StatusBadRequest, "invalid colour")
				return
			}
			colors = append(colors, c)
		}
		b.Colors = colors
		if _, ok := media.Fonts[b.Font]; b.Font != "" && !ok {
			writeErr(w, http.StatusBadRequest, "invalid font")
			return
		}
		if b.LogoID != 0 {
			if _, msg := s.usableMedia(r.Context(), n, b.LogoID, "image", s.nodeLookup(r)); msg != "" {
				writeErr(w, http.StatusBadRequest, msg)
				return
			}
		}
		raw = mustJSON(b)
	}
	if err := s.store.SetNodeBrand(r.Context(), n.ID, raw, u.ID); err != nil {
		s.fail(w, err)
		return
	}
	s.audit(r, "node.brand", n.ID, raw)
	s.getNodeBrand(w, r)
}

// usableMedia loads media item id for use at node: of the given kind, owned
// by node or something above it, and ready. It returns why not otherwise.
func (s *Server) usableMedia(ctx context.Context, node *store.Node, id int64, kind string, nodeOf func(int64) *store.Node) (*store.Media, string) {
	m, err := s.store.Media(ctx, id)
	if err != nil || m.Kind != kind {
		return nil, "unknown media"
	}
	if mo := nodeOf(m.NodeID); mo == nil || !node.IsUnder(mo) {
		return nil, "media from another branch"
	}
	if m.Status != "ready" {
		return nil, "media not ready"
	}
	return m, ""
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
