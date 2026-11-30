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

// A campaign with a side zone: the player gets the zone once, every item of
// the campaign refers to it, and its pictures are among the files.
func TestCampaignSideZone(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()

	type zoneResp struct {
		Zones []struct {
			Side    string
			Percent int
			Items   []struct {
				File       string
				DurationMS int64 `json:"duration_ms"`
			}
		}
		Segments []struct {
			Items []struct {
				File string
				Zone int
			}
		}
		Files []struct{ Name string }
		Code  string `json:"pairing_code"`
	}
	sync := func() zoneResp {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{},"version":""}`)))
		req.Header.Set("X-Device-Id", "9a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out zoneResp
		json.NewDecoder(resp.Body).Decode(&out)
		return out
	}

	gym := root.mustNode(nil, "client", "Gym")
	hall := root.mustNode(p(gym), "site", "Hall")
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync().Code, "site_id": hall, "name": "TV"}, http.StatusOK, nil)

	var ids []int64
	for i, name := range []string{"ad1.png", "ad2.png", "timetable.png"} {
		_, up := root.upload(hall, name, testPNG(320+i*2, 180))
		ids = append(ids, root.waitReady(hall, up[0].Media.ID, 5*time.Second).ID)
	}
	var c struct{ ID int64 }
	root.do("POST", "/api/campaigns", map[string]any{"node_id": hall, "name": "Split"}, &c)
	draft := func(z *campaign.Zone) int {
		spec := campaign.Spec{Items: []campaign.Item{{MediaID: ids[0], DurationS: 5}, {MediaID: ids[1], DurationS: 5}},
			Targets: []int64{hall}, Zone: z}
		code, _ := root.do("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "Split", "spec": spec}, nil)
		return code
	}
	for name, z := range map[string]*campaign.Zone{
		"too narrow": {Side: "right", Percent: 10},
		"too wide":   {Side: "right", Percent: 60},
		"side":       {Side: "middle", Percent: 30},
		"video":      {Side: "right", Percent: 30, Items: []campaign.Item{{MediaID: 999999, DurationS: 5}}},
	} {
		if code := draft(z); code != http.StatusBadRequest {
			t.Errorf("%s accepted: %d", name, code)
		}
	}
	if code := draft(&campaign.Zone{Side: "right", Percent: 33}); code != http.StatusOK {
		t.Fatalf("an empty zone is fine in a draft: %d", code)
	}
	if code, _ := root.do("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, nil); code != http.StatusBadRequest {
		t.Fatalf("an empty zone was published: %d", code)
	}
	if code := draft(&campaign.Zone{Side: "right", Percent: 33, Items: []campaign.Item{{MediaID: ids[2], DurationS: 20}}}); code != http.StatusOK {
		t.Fatalf("save the zone: %d", code)
	}
	root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)

	got := sync()
	if len(got.Zones) != 1 || got.Zones[0].Side != "right" || got.Zones[0].Percent != 33 ||
		len(got.Zones[0].Items) != 1 || got.Zones[0].Items[0].DurationMS != 20000 {
		t.Fatalf("zones: %+v", got.Zones)
	}
	if len(got.Segments) == 0 {
		t.Fatal("no segments")
	}
	for _, s := range got.Segments {
		for _, it := range s.Items {
			if it.Zone != 1 {
				t.Fatalf("item without the zone: %+v", s.Items)
			}
		}
	}
	files := map[string]bool{}
	for _, f := range got.Files {
		files[f.Name] = true
	}
	if !files[got.Zones[0].Items[0].File] || len(files) != 3 {
		t.Fatalf("files: %+v", got.Files)
	}
}
