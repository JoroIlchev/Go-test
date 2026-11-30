package admin_test

import (
	"net/http"
	"testing"
	"time"

	"marquee/internal/media"
)

// A board is drawn from text into a PNG of the chosen size; editing it draws
// it again in place, so the item keeps its id and gets a new file.
func TestBoard(t *testing.T) {
	if media.FindTools("").FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	if _, err := media.FindFont(media.Fonts["arial"]); err != nil {
		t.Skip(err)
	}
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	_, up := root.upload(gym, "bg.jpg", testJPEG(800, 600))
	bg := root.waitReady(gym, up[0].Media.ID, 10*time.Second).ID

	board := map[string]any{"w": 634, "h": 1080, "title": "График „Понеделник“", "font": "arial",
		"rows": []map[string]any{{"name": "07:00", "value": "Йога"}, {"name": "18:30", "value": "Кросфит"}, {"name": "  ", "value": ""}},
		"footer": "Запазете място на рецепцията", "image_id": bg}
	var m struct {
		ID      int64
		IsBoard bool `json:"is_board"`
	}
	if code, body := root.do("POST", "/api/media/board", map[string]any{"node_id": gym, "name": "", "board": board}, &m); code != http.StatusAccepted || !m.IsBoard {
		t.Fatalf("make a board: %d %s", code, body)
	}
	first := root.waitReady(gym, m.ID, 20*time.Second)
	if first.Width != 634 || first.Height != 1080 || first.Ext != "png" || first.Name != "График „Понеделник“" {
		t.Fatalf("board file: %+v", first)
	}

	var got struct {
		Board struct {
			Rows []struct{ Name, Value string }
		}
	}
	root.mustDo("GET", "/api/media/"+itoa(m.ID)+"/board", nil, http.StatusOK, &got)
	if len(got.Board.Rows) != 2 {
		t.Fatalf("empty rows are dropped: %+v", got)
	}

	board["rows"] = []map[string]any{{"name": "07:00", "value": "Пилатес"}}
	delete(board, "image_id")
	board["background"] = "#1E3A8A"
	if code, body := root.do("PUT", "/api/media/"+itoa(m.ID)+"/board", map[string]any{"board": board}, nil); code != http.StatusOK {
		t.Fatalf("edit the board: %d %s", code, body)
	}
	second := root.waitReady(gym, m.ID, 5*time.Second)
	if second.SHA256 == first.SHA256 || second.Width != 634 {
		t.Fatalf("the board was not drawn again: %+v -> %+v", first, second)
	}

	for name, b := range map[string]map[string]any{
		"empty":  {"title": "", "rows": []map[string]any{}},
		"tiny":   {"w": 100, "h": 100, "title": "X"},
		"font":   {"title": "X", "font": "papyrus"},
		"colour": {"title": "X", "background": "blue"},
	} {
		if code, _ := root.do("POST", "/api/media/board", map[string]any{"node_id": gym, "name": "x", "board": b}, nil); code != http.StatusBadRequest {
			t.Errorf("%s accepted: %d", name, code)
		}
	}
	if code, _ := root.do("PUT", "/api/media/"+itoa(bg)+"/board", map[string]any{"board": board}, nil); code != http.StatusBadRequest {
		t.Fatalf("an uploaded picture edited as a board: %d", code)
	}
}
