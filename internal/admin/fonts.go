package admin

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/font/sfnt"

	"marquee/internal/auth"
	"marquee/internal/media"
	"marquee/internal/store"
)

// A client's own typeface (TTF or OTF) for its brand: the boards, the videos
// from pictures and the emergency messages draw with it like with the
// built-in ones. It must have Cyrillic, or Bulgarian text would come out as
// boxes.

const maxFontSize = 15 << 20

// What a font must draw: the Cyrillic letters, upper and lower case
// (U+0410 А to U+044F я), which Bulgarian is written in.
const cyrillicFirst, cyrillicLast = 'А', 'я'

// customFont is media.CustomFont: the uploaded font a key names, if its file
// is there.
func (s *Server) customFont(key string) (string, bool) {
	id := store.FontID(key)
	if id == 0 || s.storage == nil {
		return "", false
	}
	f, err := s.store.Font(context.Background(), id)
	if err != nil {
		return "", false
	}
	p := s.storage.Path(f.SHA256, f.Ext)
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

// fontFor says why node may not draw with the font key, "" when it may: a
// built-in font the server has, or one its own client uploaded.
func (s *Server) fontFor(ctx context.Context, node *store.Node, key string) string {
	if id := store.FontID(key); id != 0 {
		f, err := s.store.Font(ctx, id)
		if err != nil || f.ClientID != node.ClientID {
			return "invalid font"
		}
	}
	if !media.KnownFont(key) {
		return "invalid font"
	}
	if _, err := media.FontPath(key); err != nil {
		return "font not available on the server"
	}
	return ""
}

func (s *Server) listFonts(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermView) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	fonts, err := s.store.Fonts(r.Context(), n.ClientID)
	if err != nil {
		s.fail(w, err)
		return
	}
	type fontDTO struct {
		Key  string `json:"key"`
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	out := []fontDTO{}
	for _, f := range fonts {
		out = append(out, fontDTO{f.Key(), f.ID, f.Name})
	}
	writeJSON(w, http.StatusOK, out)
}

// uploadFont keeps a TTF or OTF file for the node's client, after checking
// it is a font and draws Bulgarian.
func (s *Server) uploadFont(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermAdmin) || n.House {
		forbidden(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFontSize+1<<20)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "a TTF or OTF file of up to 15 MB")
		return
	}
	defer file.Close()
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(hdr.Filename), "."))
	if ext != "ttf" && ext != "otf" {
		writeErr(w, http.StatusBadRequest, "a TTF or OTF file of up to 15 MB")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFontSize+1))
	if err != nil || len(data) > maxFontSize {
		writeErr(w, http.StatusBadRequest, "a TTF or OTF file of up to 15 MB")
		return
	}
	f, err := sfnt.Parse(data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "not a font file")
		return
	}
	var buf sfnt.Buffer
	for c := cyrillicFirst; c <= cyrillicLast; c++ {
		if g, err := f.GlyphIndex(&buf, c); err != nil || g == 0 {
			writeErr(w, http.StatusBadRequest, "the font has no Cyrillic letters")
			return
		}
	}
	name, err := f.Name(&buf, sfnt.NameIDFull)
	if err != nil || strings.TrimSpace(name) == "" {
		name = strings.TrimSuffix(hdr.Filename, filepath.Ext(hdr.Filename))
	}
	sha, _, err := s.storage.Save(bytes.NewReader(data), ext, maxFontSize)
	if err != nil {
		s.fail(w, err)
		return
	}
	font, err := s.store.AddFont(r.Context(), n.ClientID, name, sha, ext)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.audit(r, "font.upload", n.ID, name)
	writeJSON(w, http.StatusOK, map[string]any{"key": font.Key(), "id": font.ID, "name": font.Name})
}

// fontFile serves an uploaded font to the admin's previews.
func (s *Server) fontFile(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	f, err := s.store.Font(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	client, err := s.store.Node(r.Context(), f.ClientID)
	if err != nil || !s.canSeeOwned(u, client, s.nodeLookup(r)) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "font/"+f.Ext)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, s.storage.Path(f.SHA256, f.Ext))
}
