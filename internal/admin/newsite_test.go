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
)

// A campaign published on the client reaches a site added afterwards.
func TestClientCampaignReachesNewSite(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()

	gym := root.mustNode(nil, "client", "Gym")
	root.mustNode(p(gym), "site", "First")
	_, up := root.upload(gym, "a.png", testPNG(320, 180))
	img := root.waitReady(gym, up[0].Media.ID, 5*time.Second)
	var c struct{ ID int64 }
	root.do("POST", "/api/campaigns", map[string]any{"node_id": gym, "name": "T"}, &c)
	spec := campaign.Spec{Items: []campaign.Item{{MediaID: img.ID, DurationS: 7}}, Targets: []int64{gym}, Fit: "meet"}
	root.do("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "T", "spec": spec}, nil)
	root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)

	group := root.mustNode(p(gym), "group", "South")
	site := root.mustNode(p(group), "site", "New")

	sync := func(id string) syncResp {
		body, _ := json.Marshal(map[string]any{"version": ""})
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader(body))
		req.Header.Set("X-Device-Id", id)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out syncResp
		json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	const id = "4f6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	pending := sync(id)
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": pending.PairingCode, "site_id": site, "name": "TV"}, http.StatusOK, nil)
	got := sync(id)
	if got.Status != "active" || len(got.Segments) == 0 {
		t.Fatalf("the client's campaign did not reach the new site: %+v", got)
	}
}

// A campaign made on a site moves up to its client with its media, and then
// plays on the client's other sites too.
func TestMoveCampaignUp(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()

	gym := root.mustNode(nil, "client", "Gym")
	center := root.mustNode(p(gym), "site", "Center")
	other := root.mustNode(p(gym), "site", "Other")
	_, up := root.upload(center, "a.png", testPNG(320, 180))
	img := root.waitReady(center, up[0].Media.ID, 5*time.Second)
	newCampaign := func(name string) int64 {
		var c struct{ ID int64 }
		root.do("POST", "/api/campaigns", map[string]any{"node_id": center, "name": name}, &c)
		spec := campaign.Spec{Items: []campaign.Item{{MediaID: img.ID, DurationS: 7}}, Targets: []int64{center}, Fit: "meet"}
		root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": name, "spec": spec}, http.StatusOK, nil)
		return c.ID
	}
	moved, stays := newCampaign("Moved"), newCampaign("Stays")

	// Not down, not sideways.
	root.mustDo("POST", "/api/campaigns/"+itoa(moved)+"/move", map[string]any{"node_id": other}, http.StatusBadRequest, nil)
	root.mustDo("POST", "/api/campaigns/"+itoa(moved)+"/move", map[string]any{"node_id": gym}, http.StatusOK, nil)

	spec := campaign.Spec{Items: []campaign.Item{{MediaID: img.ID, DurationS: 7}}, Targets: []int64{gym}, Fit: "meet"}
	root.mustDo("PUT", "/api/campaigns/"+itoa(moved)+"/draft", map[string]any{"name": "Moved", "spec": spec}, http.StatusOK, nil)
	root.mustDo("POST", "/api/campaigns/"+itoa(moved)+"/publish", nil, http.StatusOK, nil)
	// The campaign left on the site still uses the media that moved up.
	root.mustDo("POST", "/api/campaigns/"+itoa(stays)+"/publish", nil, http.StatusOK, nil)

	sync := func(id string) syncResp {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"version":""}`)))
		req.Header.Set("X-Device-Id", id)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out syncResp
		json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	const id = "5f6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync(id).PairingCode, "site_id": other, "name": "TV"}, http.StatusOK, nil)
	if got := sync(id); len(got.Segments) == 0 {
		t.Fatalf("the moved campaign did not reach the other site: %+v", got)
	}
}
