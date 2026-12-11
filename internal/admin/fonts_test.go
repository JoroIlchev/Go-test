package admin_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"marquee/internal/media"
	"marquee/internal/store"
)

// A client uploads its own font: it must be one and have Cyrillic; its brand
// and its boards draw with it, another client cannot.
func TestBrandFont(t *testing.T) {
	fonts := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	arial, err := os.ReadFile(filepath.Join(fonts, "arial.ttf"))
	if err != nil {
		t.Skip("no Arial to upload")
	}
	webdings, _ := os.ReadFile(filepath.Join(fonts, "webdings.ttf"))
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	other := root.mustNode(nil, "client", "Other")
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	root.mustUser("boss@other", p(other), []store.Role{{NodeID: other, Role: "admin"}})
	boss, stranger := e.login("boss@gym"), e.login("boss@other")

	upload := func(c *client, node int64, name string, data []byte) (int, map[string]any) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", name)
		fw.Write(data)
		mw.Close()
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/nodes/"+itoa(node)+"/fonts", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-Marquee", "1")
		resp, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out := map[string]any{}
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if code, out := upload(boss, gym, "notes.txt", []byte("hello")); code != http.StatusBadRequest {
		t.Fatalf("a text file: %d %v", code, out)
	}
	if webdings != nil {
		if code, out := upload(boss, gym, "webdings.ttf", webdings); code != http.StatusBadRequest || out["error"] != "the font has no Cyrillic letters" {
			t.Fatalf("a font without Cyrillic: %d %v", code, out)
		}
	}
	code, out := upload(boss, gym, "Brand Sans.ttf", arial)
	key, _ := out["key"].(string)
	if code != http.StatusOK || key == "" || out["name"] == "" {
		t.Fatalf("upload: %d %v", code, out)
	}
	var list []struct{ Key, Name string }
	boss.mustDo("GET", "/api/nodes/"+itoa(gym)+"/fonts", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Key != key {
		t.Fatalf("the client's fonts: %+v", list)
	}
	stranger.mustDo("GET", "/api/nodes/"+itoa(other)+"/fonts", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("another client sees it: %+v", list)
	}

	boss.mustDo("PUT", "/api/nodes/"+itoa(gym)+"/brand", map[string]any{"brand": map[string]any{"colors": []string{}, "font": key}}, http.StatusOK, nil)
	if code, _ := stranger.do("PUT", "/api/nodes/"+itoa(other)+"/brand", map[string]any{"brand": map[string]any{"colors": []string{}, "font": key}}, nil); code != http.StatusBadRequest {
		t.Fatalf("another client's font in a brand: %d", code)
	}
	id := key[len(store.FontKeyPrefix):]
	if code, _ := boss.do("GET", "/api/fonts/"+id+"/file", nil, nil); code != http.StatusOK {
		t.Fatalf("the preview file: %d", code)
	}
	if code, _ := stranger.do("GET", "/api/fonts/"+id+"/file", nil, nil); code != http.StatusNotFound {
		t.Fatalf("another client's preview file: %d", code)
	}

	// A board drawn with it.
	if media.FindTools("").FFmpeg == "" {
		return
	}
	board := map[string]any{"w": 1920, "h": 1080, "title": "Меню", "font": key,
		"rows": []map[string]any{{"name": "Кафе", "value": "3 лв"}}}
	var m struct{ ID int64 }
	if code, body := boss.do("POST", "/api/media/board", map[string]any{"node_id": gym, "name": "", "board": board}, &m); code != http.StatusAccepted {
		t.Fatalf("a board in the brand font: %d %s", code, body)
	}
	if b := boss.waitReady(gym, m.ID, 20*time.Second); b.Width != 1920 {
		t.Fatalf("board: %+v", b)
	}
	if code, _ := stranger.do("POST", "/api/media/board", map[string]any{"node_id": other, "name": "", "board": board}, nil); code != http.StatusBadRequest {
		t.Fatalf("another client's board in it: %d", code)
	}
}
