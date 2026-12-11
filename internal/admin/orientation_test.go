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

// The client's admin turns a screen; the player gets it with its index, the
// pairing screen too, and only the known turns are taken.
func TestDeviceOrientation(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()
	const uuid = "6f6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	sync := func() (out struct {
		Code        string `json:"pairing_code"`
		Orientation string
	}) {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{"model":"Tab"},"version":""}`)))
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
	boss.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync().Code, "site_id": site, "name": "Tablet"}, http.StatusOK, &d)
	path := "/api/devices/" + itoa(d.ID)

	var got struct{ Orientation string }
	boss.mustDo("PATCH", path, map[string]any{"orientation": "rotate90"}, http.StatusOK, &got)
	if got.Orientation != "rotate90" || sync().Orientation != "rotate90" {
		t.Fatalf("turned: %+v, the player got %q", got, sync().Orientation)
	}
	if code, _ := boss.do("PATCH", path, map[string]any{"orientation": "sideways"}, nil); code != http.StatusBadRequest {
		t.Fatalf("an unknown turn: %d", code)
	}
	boss.mustDo("PATCH", path, map[string]any{"orientation": ""}, http.StatusOK, nil)
	if o := sync().Orientation; o != "" {
		t.Fatalf("back to Android's: %q", o)
	}
}
