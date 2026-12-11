package admin_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"marquee/internal/player"
	"marquee/internal/store"
)

// The client's admin puts a screen's files on its USB stick; the player gets
// it with its index, and only the known places are taken.
func TestDeviceStorage(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()
	const uuid = "7f6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	sync := func() (out struct {
		Code    string `json:"pairing_code"`
		Storage string
	}) {
		body := `{"info":{"model":"TV","ext_free_bytes":1000,"ext_total_bytes":2000,"storage":"internal"},"version":""}`
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(body)))
		req.Header.Set("X-Device-Id", uuid)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		json.NewDecoder(r.Body).Decode(&out)
		return out
	}
	gym := root.mustNode(nil, "client", "Gym")
	site := root.mustNode(p(gym), "site", "Sofia")
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	boss := e.login("boss@gym")
	var d struct{ ID int64 }
	boss.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync().Code, "site_id": site, "name": "TV"}, http.StatusOK, &d)
	path := "/api/devices/" + itoa(d.ID)

	var got struct {
		Storage string
		Info    struct {
			ExtTotalBytes int64 `json:"ext_total_bytes"`
		}
	}
	boss.mustDo("PATCH", path, map[string]any{"storage": "external"}, http.StatusOK, &got)
	if got.Storage != "external" || got.Info.ExtTotalBytes != 2000 || sync().Storage != "external" {
		t.Fatalf("on the stick: %+v, the player got %q", got, sync().Storage)
	}
	if code, _ := boss.do("PATCH", path, map[string]any{"storage": "cloud"}, nil); code != http.StatusBadRequest {
		t.Fatalf("an unknown place: %d", code)
	}
	boss.mustDo("PATCH", path, map[string]any{"storage": ""}, http.StatusOK, nil)
	if s := sync().Storage; s != "" {
		t.Fatalf("back in its own memory: %q", s)
	}
}
