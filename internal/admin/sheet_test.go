package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"marquee/internal/media"
)

// A board can take its rows from a table: the rows are read when it is
// saved and again by the hub, which draws the board again in place when
// they change and keeps the last good rows while the table cannot be read.
func TestBoardFromSheet(t *testing.T) {
	if media.FindTools("").FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	if _, err := media.FindFont(media.Fonts["arial"]); err != nil {
		t.Skip(err)
	}
	var mu sync.Mutex
	table, status := "Ястие,Цена\nСупа,4 лв\nСалата,6 лв\n", http.StatusOK
	sheet := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "text/csv")
		w.WriteHeader(status)
		w.Write([]byte(table))
	}))
	defer sheet.Close()
	set := func(body string, code int) {
		mu.Lock()
		table, status = body, code
		mu.Unlock()
	}

	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	board := map[string]any{"title": "Меню", "sheet": "http://127.0.0.1:1/none.csv", "sheet_header": true}
	if code, body := root.do("POST", "/api/media/board", map[string]any{"node_id": gym, "board": board}, nil); code != http.StatusBadRequest {
		t.Fatalf("the hub reads a table on its own machine: %d %s", code, body)
	}
	e.worker.SetSheetClient(sheet.Client())
	var preview struct{ Rows []struct{ Name, Value string } }
	root.mustDo("POST", "/api/media/sheet", map[string]any{"node_id": gym, "sheet": sheet.URL + "/menu.csv", "header": false}, http.StatusOK, &preview)
	if len(preview.Rows) != 3 || preview.Rows[0].Name != "Ястие" {
		t.Fatalf("the editor's preview of the table: %+v", preview)
	}

	board["sheet"] = sheet.URL + "/menu.csv"
	var m struct{ ID int64 }
	if code, body := root.do("POST", "/api/media/board", map[string]any{"node_id": gym, "board": board}, &m); code != http.StatusAccepted {
		t.Fatalf("make a board from a table: %d %s", code, body)
	}
	first := root.waitReady(gym, m.ID, 20*time.Second)

	type got struct {
		Board struct {
			Rows       []struct{ Name, Value string }
			SheetError string `json:"sheet_error"`
		}
	}
	read := func() got {
		var g got
		root.mustDo("GET", "/api/media/"+itoa(m.ID)+"/board", nil, http.StatusOK, &g)
		return g
	}
	if g := read(); len(g.Board.Rows) != 2 || g.Board.Rows[0].Name != "Супа" || g.Board.Rows[1].Value != "6 лв" {
		t.Fatalf("rows from the table, header skipped: %+v", g)
	}

	ctx := context.Background()
	e.worker.RefreshSheets(ctx)
	if same := root.waitReady(gym, m.ID, 5*time.Second); same.SHA256 != first.SHA256 {
		t.Fatal("an unchanged table draws the board again")
	}

	set("Ястие,Цена\nСупа,5 лв\n", http.StatusOK)
	e.worker.RefreshSheets(ctx)
	second := root.waitReady(gym, m.ID, 5*time.Second)
	if g := read(); second.SHA256 == first.SHA256 || len(g.Board.Rows) != 1 || g.Board.Rows[0].Value != "5 лв" {
		t.Fatalf("a changed price is not drawn: %+v", g)
	}

	set("", http.StatusForbidden)
	e.worker.RefreshSheets(ctx)
	if g := read(); g.Board.SheetError != "the table is not shared" || len(g.Board.Rows) != 1 {
		t.Fatalf("a table that cannot be read keeps the last rows: %+v", g)
	}
	if same := root.waitReady(gym, m.ID, 5*time.Second); same.SHA256 != second.SHA256 {
		t.Fatal("the board changed while the table could not be read")
	}

	set("Ястие,Цена\nСупа,5 лв\n", http.StatusOK)
	e.worker.RefreshSheets(ctx)
	if g := read(); g.Board.SheetError != "" {
		t.Fatalf("the note stays after the table is back: %+v", g)
	}

	// Saving a board without the link keeps its rows as typed rows.
	board["sheet"] = ""
	board["rows"] = []map[string]any{{"name": "Чай", "value": "2 лв"}}
	root.mustDo("PUT", "/api/media/"+itoa(m.ID)+"/board", map[string]any{"board": board}, http.StatusOK, nil)
	set("Ястие,Цена\nСупа,9 лв\n", http.StatusOK)
	e.worker.RefreshSheets(ctx)
	if g := read(); len(g.Board.Rows) != 1 || g.Board.Rows[0].Name != "Чай" {
		t.Fatalf("a board without a table follows it: %+v", g)
	}
}
