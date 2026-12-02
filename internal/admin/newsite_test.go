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
