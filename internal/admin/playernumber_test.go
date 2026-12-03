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

// Every screen shows as its number (PEG- and the start of its own id); only
// the operator's people see whose hardware and software it runs.
func TestPlayerNumber(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()

	const uuid = "e76ecfff-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	body := `{"info":{"manufacturer":"Allwinner","model":"A40I","android":"7.1.1"},"version":""}`
	req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(body)))
	req.Header.Set("X-Device-Id", uuid)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var synced struct {
		Code string `json:"pairing_code"`
	}
	json.NewDecoder(r.Body).Decode(&synced)
	r.Body.Close()

	type dev struct {
		Player    string
		UserAgent string `json:"user_agent"`
		Info      struct{ Manufacturer, Model, Android string }
	}
	var pending []dev
	root.mustDo("GET", "/api/devices/pending", nil, http.StatusOK, &pending)
	if len(pending) != 1 || pending[0].Player != "PEG-E76ECFFF" {
		t.Fatalf("pending: %+v", pending)
	}

	gym := root.mustNode(nil, "client", "Gym")
	site := root.mustNode(p(gym), "site", "Sofia")
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": synced.Code, "site_id": site, "name": "Entrance"}, http.StatusOK, nil)
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	boss := e.login("boss@gym")

	var staff, client struct{ Devices []dev }
	root.mustDo("GET", "/api/tree", nil, http.StatusOK, &staff)
	boss.mustDo("GET", "/api/tree", nil, http.StatusOK, &client)
	if len(staff.Devices) != 1 || staff.Devices[0].Info.Manufacturer != "Allwinner" || staff.Devices[0].Player != "PEG-E76ECFFF" {
		t.Fatalf("staff: %+v", staff.Devices)
	}
	c := client.Devices
	if len(c) != 1 || c[0].Player != "PEG-E76ECFFF" || c[0].Info.Manufacturer != "" || c[0].Info.Model != "" || c[0].UserAgent != "" || c[0].Info.Android != "7.1.1" {
		t.Fatalf("client: %+v", c)
	}
}
