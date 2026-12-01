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
	"marquee/internal/schedule"
)

// A campaign with a clock: every item tells the player to draw it.
func TestCampaignClock(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()

	type resp struct {
		Timezone string
		Segments []struct {
			Items []struct {
				Clock *campaign.Clock
			}
		}
		Code string `json:"pairing_code"`
	}
	sync := func() resp {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{},"version":""}`)))
		req.Header.Set("X-Device-Id", "1a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f")
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out resp
		json.NewDecoder(r.Body).Decode(&out)
		return out
	}

	gym := root.mustNode(nil, "client", "Gym")
	hall := root.mustNode(p(gym), "site", "Hall")
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync().Code, "site_id": hall, "name": "TV"}, http.StatusOK, nil)
	_, up := root.upload(hall, "ad.png", testPNG(320, 180))
	id := root.waitReady(hall, up[0].Media.ID, 5*time.Second).ID

	var c struct{ ID int64 }
	root.do("POST", "/api/campaigns", map[string]any{"node_id": hall, "name": "Clock"}, &c)
	draft := func(cl *campaign.Clock) int {
		spec := campaign.Spec{Items: []campaign.Item{{MediaID: id, DurationS: 5}}, Targets: []int64{hall}, Clock: cl}
		code, _ := root.do("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "Clock", "spec": spec}, nil)
		return code
	}
	for name, cl := range map[string]*campaign.Clock{"corner": {Corner: "middle", Size: "m"}, "size": {Corner: "tr", Size: "xxl"}} {
		if code := draft(cl); code != http.StatusBadRequest {
			t.Errorf("bad %s accepted: %d", name, code)
		}
	}
	if code := draft(&campaign.Clock{Corner: "tr", Size: "m", Date: true}); code != http.StatusOK {
		t.Fatalf("save the clock: %d", code)
	}
	root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)

	got := sync()
	if got.Timezone == "" || len(got.Segments) == 0 {
		t.Fatalf("manifest: %+v", got)
	}
	for _, s := range got.Segments {
		for _, it := range s.Items {
			if it.Clock == nil || *it.Clock != (campaign.Clock{Corner: "tr", Size: "m", Date: true}) {
				t.Fatalf("an item without the clock: %+v", s.Items)
			}
		}
	}
}

// A campaign can play in several daily windows; too many are refused.
func TestCampaignTimeWindows(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	var c struct{ ID int64 }
	root.mustDo("POST", "/api/campaigns", map[string]any{"node_id": gym, "name": "Menu"}, http.StatusCreated, &c)
	draft := func(times []schedule.Window) int {
		spec := campaign.Spec{Targets: []int64{gym}, TimeFrom: "07:00", TimeTo: "10:00", Times: times}
		code, _ := root.do("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "Menu", "spec": spec}, nil)
		return code
	}
	if code := draft([]schedule.Window{{From: "18:00", To: "22:00"}}); code != http.StatusOK {
		t.Fatalf("breakfast and dinner: %d", code)
	}
	var got struct{ Draft campaign.Spec }
	root.mustDo("GET", "/api/campaigns/"+itoa(c.ID), nil, http.StatusOK, &got)
	if len(got.Draft.Times) != 1 || got.Draft.Times[0].From != "18:00" {
		t.Fatalf("windows kept: %+v", got.Draft)
	}
	if code := draft(make([]schedule.Window, schedule.MaxWindows)); code != http.StatusBadRequest {
		t.Fatalf("too many windows: %d", code)
	}
}
