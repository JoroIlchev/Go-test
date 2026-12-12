package admin_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"marquee/internal/player"
	"marquee/internal/store"
)

// The operator keeps a client, a division, a site or one screen on the
// player version it has: those players are no longer offered the hub's APK,
// the others still are; the client's admins cannot change it.
func TestHoldUpdates(t *testing.T) {
	e := newEnv(t)
	apk := filepath.Join(t.TempDir(), player.AppName)
	os.WriteFile(apk, []byte("PK fake apk"), 0o644)
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)),
		player.Config{RefreshSec: 900, AppFile: apk}))
	defer ph.Close()
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	city := root.mustNode(p(gym), "group", "Sofia")
	center := root.mustNode(p(city), "site", "Center")
	mall := root.mustNode(p(gym), "site", "Mall")
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	boss := e.login("boss@gym")

	type offer struct {
		Version     string
		PairingCode string `json:"pairing_code"`
		App         *struct{ SHA256 string }
	}
	sync := func(uuid string) offer {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", strings.NewReader(`{"info":{"model":"TV"},"version":""}`))
		req.Header.Set("X-Device-Id", uuid)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out offer
		json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	pair := func(uuid string, site int64) int64 {
		var d struct{ ID int64 }
		root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync(uuid).PairingCode, "site_id": site, "name": uuid[:4]}, http.StatusOK, &d)
		return d.ID
	}
	a, b := "aa6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", "bb6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	pair(a, center)
	tvB := pair(b, mall)
	offered := func(uuid string) bool { return sync(uuid).App != nil }
	if !offered(a) || !offered(b) {
		t.Fatal("no update offered before any hold")
	}

	if code, _ := boss.do("PUT", "/api/nodes/"+itoa(gym)+"/updates", map[string]any{"hold": true}, nil); code != http.StatusForbidden {
		t.Fatalf("a client's admin held the updates: %d", code)
	}
	if code, _ := boss.do("PATCH", "/api/devices/"+itoa(tvB), map[string]any{"hold_updates": true}, nil); code != http.StatusForbidden {
		t.Fatalf("a client's admin held a screen's updates: %d", code)
	}

	// A division: only the screens under it.
	before := sync(a).Version
	root.mustDo("PUT", "/api/nodes/"+itoa(city)+"/updates", map[string]any{"hold": true}, http.StatusNoContent, nil)
	if got := sync(a); got.App != nil || got.Version == before {
		t.Fatalf("held under the division, still offered: %+v", got)
	}
	if !offered(b) {
		t.Fatal("a screen elsewhere lost the update")
	}
	// The whole client, then back.
	root.mustDo("PUT", "/api/nodes/"+itoa(city)+"/updates", map[string]any{"hold": false}, http.StatusNoContent, nil)
	root.mustDo("PUT", "/api/nodes/"+itoa(gym)+"/updates", map[string]any{"hold": true}, http.StatusNoContent, nil)
	if offered(a) || offered(b) {
		t.Fatal("held for the client, still offered")
	}
	root.mustDo("PUT", "/api/nodes/"+itoa(gym)+"/updates", map[string]any{"hold": false}, http.StatusNoContent, nil)
	if !offered(a) || !offered(b) {
		t.Fatal("not offered again")
	}
	// One screen.
	root.mustDo("PATCH", "/api/devices/"+itoa(tvB), map[string]any{"hold_updates": true}, http.StatusOK, nil)
	if !offered(a) || offered(b) {
		t.Fatal("one screen held")
	}

	// The tree shows the operator what is held, and the journal says who did it.
	var tree struct {
		Nodes []struct {
			ID          int64
			HoldUpdates bool `json:"hold_updates"`
		}
		Devices []struct {
			ID          int64
			HoldUpdates bool `json:"hold_updates"`
		}
	}
	root.mustDo("GET", "/api/tree", nil, http.StatusOK, &tree)
	for _, d := range tree.Devices {
		if d.HoldUpdates != (d.ID == tvB) {
			t.Fatalf("the tree's screens: %+v", tree.Devices)
		}
	}
	var j struct{ Entries []struct{ What string } }
	boss.mustDo("GET", "/api/nodes/"+itoa(gym)+"/journal", nil, http.StatusOK, &j)
	if len(j.Entries) == 0 || j.Entries[0].What != "Спряно обновяване на плейъра" {
		t.Fatalf("the journal: %+v", j.Entries)
	}
}
