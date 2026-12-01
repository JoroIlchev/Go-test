package admin_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"marquee/internal/campaign"
	"marquee/internal/player"
)

// A campaign can play on single screens: the screen it names gets it, the
// other screens of the same site do not.
func TestCampaignOnOneDevice(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()

	type resp struct {
		Segments []struct{ Items []struct{ Clock *campaign.Clock } }
		Code     string `json:"pairing_code"`
	}
	sync := func(uuid string) resp {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{},"version":""}`)))
		req.Header.Set("X-Device-Id", uuid)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out resp
		json.NewDecoder(r.Body).Decode(&out)
		return out
	}
	const entrance, hall = "2a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", "3a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"

	gym := root.mustNode(nil, "client", "Gym")
	site := root.mustNode(p(gym), "site", "Sofia")
	other := root.mustNode(nil, "client", "Other")
	var tv struct{ ID int64 }
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync(entrance).Code, "site_id": site, "name": "Entrance"}, http.StatusOK, &tv)
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync(hall).Code, "site_id": site, "name": "Hall"}, http.StatusOK, nil)
	if tv.ID == 0 {
		t.Fatal("no device id")
	}
	_, up := root.upload(gym, "ad.png", testPNG(320, 180))
	id := root.waitReady(gym, up[0].Media.ID, 5*time.Second).ID

	var c struct{ ID int64 }
	root.do("POST", "/api/campaigns", map[string]any{"node_id": gym, "name": "Clock at the door"}, &c)
	spec := campaign.Spec{Items: []campaign.Item{{MediaID: id, DurationS: 5}}, Targets: []int64{}, Devices: []int64{tv.ID},
		Clock: &campaign.Clock{Corner: "tr", Size: "m"}}
	root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "x", "spec": spec}, http.StatusOK, nil)
	root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)

	if got := sync(entrance); len(got.Segments) == 0 || got.Segments[0].Items[0].Clock == nil {
		t.Fatalf("the named screen does not get the campaign: %+v", got)
	}
	if got := sync(hall); len(got.Segments) != 0 {
		t.Fatalf("another screen of the site gets it: %+v", got)
	}
	var detail struct{ Devices int }
	root.mustDo("GET", "/api/campaigns/"+itoa(c.ID), nil, http.StatusOK, &detail)
	if detail.Devices != 1 {
		t.Fatalf("screens counted: %d", detail.Devices)
	}

	// A screen of another client cannot be named.
	var c2 struct{ ID int64 }
	root.do("POST", "/api/campaigns", map[string]any{"node_id": other, "name": "Theirs"}, &c2)
	theirs := campaign.Spec{Items: []campaign.Item{}, Targets: []int64{}, Devices: []int64{tv.ID}}
	if code, body := root.do("PUT", "/api/campaigns/"+itoa(c2.ID)+"/draft", map[string]any{"name": "x", "spec": theirs}, nil); code != http.StatusBadRequest ||
		!strings.Contains(body, "targets must be within") {
		t.Fatalf("a screen of another client: %d %s", code, body)
	}
}
