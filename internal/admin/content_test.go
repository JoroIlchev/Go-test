package admin_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"marquee/internal/campaign"
	"marquee/internal/player"
	"marquee/internal/store"
)

// The admin shows, per screen, the campaigns it is meant to play and whether
// it has got them: a screen that was away when a campaign went out has not.
// New screens go by their number, not their hardware.
func TestDeviceContent(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()

	sync := func(uuid, body string) string {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(body)))
		req.Header.Set("X-Device-Id", uuid)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out struct {
			Code string `json:"pairing_code"`
		}
		json.NewDecoder(r.Body).Decode(&out)
		return out.Code
	}
	const door, hall = "2a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", "3a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	hw := `{"info":{"manufacturer":"Allwinner","model":"A40I"},"version":""}`

	var pending []struct{ Name string }
	doorCode := sync(door, hw)
	root.mustDo("GET", "/api/devices/pending", nil, http.StatusOK, &pending)
	if len(pending) != 1 || pending[0].Name != "PEG-2A6C1D0E" {
		t.Fatalf("a new screen is named %+v", pending)
	}

	gym := root.mustNode(nil, "client", "Gym")
	site := root.mustNode(p(gym), "site", "Sofia")
	var a, b struct{ ID int64 }
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": doorCode, "site_id": site, "name": "Door"}, http.StatusOK, &a)
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync(hall, hw), "site_id": site, "name": "Hall"}, http.StatusOK, &b)

	_, up := root.upload(gym, "ad.png", testPNG(320, 180))
	ready := root.waitReady(gym, up[0].Media.ID, 5*time.Second)
	id := ready.ID
	var c struct{ ID int64 }
	root.do("POST", "/api/campaigns", map[string]any{"node_id": gym, "name": "Menu"}, &c)
	spec := campaign.Spec{Items: []campaign.Item{{MediaID: id, DurationS: 5}}, Targets: []int64{site}}
	root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "Menu", "spec": spec}, http.StatusOK, nil)
	root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)

	// Only the door checks in after the campaign went out, and says it has
	// one of its two files.
	sync(door, `{"info":{"files":{"ready":1,"total":2}},"version":"x"}`)

	type content struct {
		DeviceID  int64 `json:"device_id"`
		Campaigns []struct {
			ID       int64
			Name     string
			Received bool
		}
		ServedAt    string `json:"served_at"`
		Files       *store.FileCount
		Downloading string
	}
	var got []content
	root.mustDo("GET", "/api/nodes/"+itoa(site)+"/content", nil, http.StatusOK, &got)
	by := map[int64]content{}
	for _, d := range got {
		by[d.DeviceID] = d
	}
	if d := by[a.ID]; len(d.Campaigns) != 1 || !d.Campaigns[0].Received || d.Campaigns[0].Name != "Menu" || d.ServedAt == "" ||
		d.Files == nil || d.Files.Ready != 1 || d.Files.Total != 2 {
		t.Fatalf("the screen that checked in: %+v", d)
	}
	if d := by[b.ID]; len(d.Campaigns) != 1 || d.Campaigns[0].Received || d.Campaigns[0].ID != c.ID {
		t.Fatalf("the screen that was away: %+v", d)
	}

	// Marquee Player 0.17 tells the bytes and why the last try failed; a
	// reason the hub does not know stays out.
	files := func(info string) *store.FileCount {
		sync(door, `{"info":{"files":`+info+`},"version":"x"}`)
		var got []content
		root.mustDo("GET", "/api/nodes/"+itoa(site)+"/content", nil, http.StatusOK, &got)
		for _, d := range got {
			if d.DeviceID == a.ID {
				return d.Files
			}
		}
		return nil
	}
	if f := files(`{"ready":1,"total":2,"done_bytes":160,"total_bytes":372,"error":"network"}`); f == nil ||
		f.DoneBytes != 160 || f.TotalBytes != 372 || f.Error != "network" {
		t.Fatalf("bytes and reason: %+v", f)
	}
	if f := files(`{"ready":1,"total":2,"error":"<b>made up</b>"}`); f == nil || f.Error != "" {
		t.Fatalf("an unknown reason: %+v", f)
	}

	// The file it says it downloads goes by its name in the library.
	sync(door, `{"info":{"files":{"ready":0,"total":1,"current":"`+ready.SHA256+"."+ready.Ext+`"}},"version":"x"}`)
	got = nil
	root.mustDo("GET", "/api/nodes/"+itoa(site)+"/content", nil, http.StatusOK, &got)
	for _, d := range got {
		if d.DeviceID == a.ID && d.Downloading != "ad" {
			t.Fatalf("downloading: %+v", d)
		}
	}

	// The client's people see it too; others do not.
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "editor"}})
	e.login("boss@gym").mustDo("GET", "/api/nodes/"+itoa(site)+"/content", nil, http.StatusOK, nil)
	other := root.mustNode(nil, "client", "Other")
	root.mustUser("boss@other", p(other), []store.Role{{NodeID: other, Role: "admin"}})
	if code, _ := e.login("boss@other").do("GET", "/api/nodes/"+itoa(site)+"/content", nil, nil); code != http.StatusNotFound {
		t.Fatalf("another client's people: %d", code)
	}
}
