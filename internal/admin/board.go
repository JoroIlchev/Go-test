package admin

import (
	"net/http"
	"strconv"
	"strings"

	"marquee/internal/auth"
	"marquee/internal/i18n"
	"marquee/internal/media"
	"marquee/internal/store"
)

// Boards are pictures the hub draws from text (menus, price lists, opening
// hours, timetables). Editing one draws it again in place: campaigns that
// show it get the new picture without being published again.

// checkBoard validates b for use at node. A board taking its rows from a
// table reads them now, so a link that does not work is caught at once.
func (s *Server) checkBoard(r *http.Request, node *store.Node, b *media.Board) string {
	b.SheetError, b.WeatherError = "", ""
	if b.Weather != nil && strings.TrimSpace(b.Sheet) == "" {
		f, err := s.worker.FetchForecast(r.Context(), *b.Weather)
		if err != nil {
			return err.Error()
		}
		f.Apply(b)
	}
	if strings.TrimSpace(b.Sheet) != "" {
		rows, err := s.worker.FetchSheet(r.Context(), b.Sheet, b.SheetHeader)
		if err != nil {
			return err.Error()
		}
		b.Rows = rows
	}
	if err := b.Normalize(); err != nil {
		return err.Error()
	}
	if _, err := media.FindFont(media.Fonts[b.Font]); err != nil {
		return "font not available on the server"
	}
	if b.ImageID != 0 {
		if _, msg := s.usableMedia(r.Context(), node, b.ImageID, "image", s.nodeLookup(r)); msg != "" {
			return msg
		}
	}
	return ""
}

func (s *Server) createBoard(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var in struct {
		NodeID int64       `json:"node_id"`
		Name   string      `json:"name"`
		Board  media.Board `json:"board"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	node, err := s.store.Node(r.Context(), in.NodeID)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !auth.Can(u, node, auth.PermCreate) {
		forbidden(w)
		return
	}
	if s.worker.Tools().FFmpeg == "" {
		writeErr(w, http.StatusBadRequest, "ffmpeg is not available on the server")
		return
	}
	if msg := s.checkBoard(r, node, &in.Board); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = in.Board.Title
	}
	if name == "" {
		name = i18n.T("Табло")
	}
	m, err := s.store.CreateMedia(r.Context(), store.NewMedia{
		Node: node, Name: name, Kind: "image", Ext: "png", Recipe: in.Board.JSON(), UploadedBy: u.ID,
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.worker.Enqueue(m.ID)
	s.audit(r, "media.board", node.ID, name)
	writeJSON(w, http.StatusAccepted, s.toMediaDTO(u, m, s.nodeLookup(r)))
}

// readSheet reads a table's rows for the board editor's preview.
func (s *Server) readSheet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NodeID int64  `json:"node_id"`
		Sheet  string `json:"sheet"`
		Header bool   `json:"header"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	node, err := s.store.Node(r.Context(), in.NodeID)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !auth.Can(userFrom(r), node, auth.PermCreate) {
		forbidden(w)
		return
	}
	rows, err := s.worker.FetchSheet(r.Context(), in.Sheet, in.Header)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}

// readWeather reads a forecast for the board editor's preview.
func (s *Server) readWeather(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NodeID  int64              `json:"node_id"`
		Weather media.BoardWeather `json:"weather"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	node, err := s.store.Node(r.Context(), in.NodeID)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !auth.Can(userFrom(r), node, auth.PermCreate) {
		forbidden(w)
		return
	}
	b := media.Board{Title: "x", Weather: &in.Weather}
	if err := b.Normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := s.worker.FetchForecast(r.Context(), *b.Weather)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	f.Apply(&b)
	writeJSON(w, http.StatusOK, map[string]any{"subtitle": b.Subtitle, "rows": b.Rows, "footer": b.Footer})
}

// searchPlaces finds places for weather boards by name.
func (s *Server) searchPlaces(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 200 {
		writeErr(w, http.StatusBadRequest, "write a place to search for")
		return
	}
	lang := userFrom(r).Lang
	if lang == "" {
		lang = "bg"
	}
	places, err := s.worker.SearchPlaces(r.Context(), q, lang)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, places)
}

// qrImage draws a QR code for the editors' previews.
func (s *Server) qrImage(w http.ResponseWriter, r *http.Request) {
	text := r.URL.Query().Get("text")
	px, _ := strconv.Atoi(r.URL.Query().Get("px"))
	if text == "" || len(text) > 1200 {
		writeErr(w, http.StatusBadRequest, "text required")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if err := media.EncodeQR(w, text, min(max(px, 64), 1024)); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}

// boardFor loads the board item at {id} that u may see, or answers the request.
func (s *Server) boardFor(w http.ResponseWriter, r *http.Request) (*store.Media, *store.Node) {
	m, owner := s.mediaFor(w, r)
	if m == nil {
		return nil, nil
	}
	if m.Kind != "image" || m.Recipe == "" {
		writeErr(w, http.StatusBadRequest, "not a board")
		return nil, nil
	}
	return m, owner
}

func (s *Server) getBoard(w http.ResponseWriter, r *http.Request) {
	m, _ := s.boardFor(w, r)
	if m == nil {
		return
	}
	b, err := media.ParseBoard(m.Recipe)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": m.Name, "board": b})
}

// updateBoard draws the board again with the new texts, in place.
func (s *Server) updateBoard(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	m, owner := s.boardFor(w, r)
	if m == nil {
		return
	}
	if !auth.Can(u, owner, auth.PermEdit) {
		forbidden(w)
		return
	}
	var in struct {
		Board media.Board `json:"board"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if msg := s.checkBoard(r, owner, &in.Board); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if m.Status != "ready" {
		writeErr(w, http.StatusConflict, "the board is still being drawn")
		return
	}
	if err := s.worker.EditBoard(r.Context(), m.ID, in.Board.JSON()); err != nil {
		s.log.Warn("Таблото не можа да се обнови", "табло", m.Name, "грешка", err)
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "media.board_edit", owner.ID, m.Name)
	m, err := s.store.Media(r.Context(), m.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.toMediaDTO(u, m, s.nodeLookup(r)))
}
