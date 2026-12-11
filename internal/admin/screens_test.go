package admin_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"marquee/internal/campaign"
	"marquee/internal/player"
)

// One zone has a landscape TV at the reception and a portrait totem. A label
// on the TV and a choice of shape send each campaign to the right screen, in
// every club, and the campaign page counts the same screens.
func TestScreenLabelsAndShape(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()
	pair := func(uuid string, w, h int, site int64, name string) int64 {
		body := `{"info":{"model":"TV","screen_w":` + itoa(int64(w)) + `,"screen_h":` + itoa(int64(h)) + `},"version":""}`
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(body)))
		req.Header.Set("X-Device-Id", uuid)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out struct {
			Code string `json:"pairing_code"`
		}
		defer r.Body.Close()
		json.NewDecoder(r.Body).Decode(&out)
		var d struct{ ID int64 }
		root.mustDo("POST", "/api/devices/pair", map[string]any{"code": out.Code, "site_id": site, "name": name}, http.StatusOK, &d)
		return d.ID
	}

	pulse := root.mustNode(nil, "client", "PULSE")
	bulgaria := root.mustNode(p(pulse), "group", "Bulgaria")
	floor := root.mustNode(p(bulgaria), "site", "Етаж 01")
	other := root.mustNode(p(pulse), "site", "Mall")
	reception := pair("9a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", 1920, 1080, floor, "ТВ 01 - Рецепция")
	totem := pair("9b6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", 1080, 1920, floor, "ТВ 02 - Тотем")
	mall := pair("9c6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", 1920, 1080, other, "ТВ 01 - Рецепция")
	for _, d := range []int64{reception, mall} {
		root.mustDo("PATCH", "/api/devices/"+itoa(d), map[string]any{"tags": []string{"Рецепция", " рецепция "}}, http.StatusOK, nil)
	}

	_, up := root.upload(pulse, "ad.png", testPNG(320, 180))
	ad := root.waitReady(pulse, up[0].Media.ID, 5*time.Second).ID
	item := []campaign.Item{{MediaID: ad, DurationS: 5}}
	publish := func(name string, spec campaign.Spec) int64 {
		var c struct{ ID int64 }
		root.mustDo("POST", "/api/campaigns", map[string]any{"node_id": pulse, "name": name}, http.StatusCreated, &c)
		spec.Items = item
		root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": name, "spec": spec}, http.StatusOK, nil)
		root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)
		return c.ID
	}
	desk := publish("Desk", campaign.Spec{Tags: []string{"рецепция"}})
	tall := publish("Tall", campaign.Spec{Targets: []int64{pulse}, Screens: "portrait"})
	wide := publish("Wide", campaign.Spec{Targets: []int64{pulse}, Screens: "landscape"})

	playing := func() map[int64]string {
		var got []struct {
			DeviceID  int64 `json:"device_id"`
			Campaigns []struct{ Name string }
		}
		root.mustDo("GET", "/api/nodes/"+itoa(pulse)+"/content", nil, http.StatusOK, &got)
		out := map[int64]string{}
		for _, d := range got {
			var names []string
			for _, c := range d.Campaigns {
				names = append(names, c.Name)
			}
			sort.Strings(names)
			out[d.DeviceID] = strings.Join(names, ", ")
		}
		return out
	}
	counts := func(id int64) int {
		var c struct{ Devices int }
		root.mustDo("GET", "/api/campaigns/"+itoa(id), nil, http.StatusOK, &c)
		return c.Devices
	}
	got := playing()
	if got[reception] != "Desk, Wide" || got[totem] != "Tall" || got[mall] != "Desk, Wide" {
		t.Fatalf("by label and shape: %v", got)
	}
	if counts(desk) != 2 || counts(tall) != 1 || counts(wide) != 2 {
		t.Fatalf("counted: desk %d, tall %d, wide %d", counts(desk), counts(tall), counts(wide))
	}

	// A TV turned on its side shows portrait content: it joins the tall ones.
	root.mustDo("PATCH", "/api/devices/"+itoa(mall), map[string]any{"orientation": "rotate90"}, http.StatusOK, nil)
	if got := playing(); got[mall] != "Desk, Tall" {
		t.Fatalf("turned: %v", got)
	}

	if code, _ := root.do("PUT", "/api/campaigns/"+itoa(desk)+"/draft", map[string]any{"name": "Desk",
		"spec": map[string]any{"items": item, "tags": []string{"рецепция"}, "screens": "square"}}, nil); code != http.StatusBadRequest {
		t.Fatalf("an unknown shape: %d", code)
	}
}
