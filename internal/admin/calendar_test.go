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

// The calendar of a site and of its screen: what plays which day and when,
// strongest first; what starts after the days asked or misses the screen
// is left out.
func TestCalendar(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()
	gym := root.mustNode(nil, "client", "Gym")
	city := root.mustNode(p(gym), "group", "Sofia")
	site := root.mustNode(p(city), "site", "Center")
	req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{"model":"TV","screen_w":1920,"screen_h":1080},"version":""}`)))
	req.Header.Set("X-Device-Id", "aa6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var code struct {
		Code string `json:"pairing_code"`
	}
	json.NewDecoder(r.Body).Decode(&code)
	r.Body.Close()
	var tv struct{ ID int64 }
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": code.Code, "site_id": site, "name": "TV"}, http.StatusOK, &tv)

	_, up := root.upload(gym, "ad.png", testPNG(320, 180))
	ad := root.waitReady(gym, up[0].Media.ID, 5*time.Second).ID
	publish := func(owner int64, name string, spec campaign.Spec) {
		var c struct{ ID int64 }
		root.mustDo("POST", "/api/campaigns", map[string]any{"node_id": owner, "name": name}, http.StatusCreated, &c)
		spec.Items = []campaign.Item{{MediaID: ad, DurationS: 5}}
		root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": name, "spec": spec}, http.StatusOK, nil)
		root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)
	}
	publish(gym, "Base", campaign.Spec{Targets: []int64{gym}, Priority: -1})
	publish(site, "Lunch", campaign.Spec{Targets: []int64{site}, Start: "2030-01-07T00:00", TimeFrom: "11:00", TimeTo: "14:00"})
	publish(gym, "Sale", campaign.Spec{Targets: []int64{gym}, Start: "2030-01-08T00:00", End: "2030-01-09T00:00", Priority: 1})
	publish(gym, "Totems", campaign.Spec{Targets: []int64{gym}, Screens: "portrait"})
	publish(gym, "Spring", campaign.Spec{Targets: []int64{gym}, Start: "2030-03-01T00:00"})

	type cal struct {
		Screens   int
		Campaigns []struct {
			Name     string
			Priority int
			Screens  int
			Plays    []struct{ Start, End time.Time }
		}
	}
	get := func(path string) (out cal) {
		root.mustDo("GET", path, nil, http.StatusOK, &out)
		return out
	}
	sofia, _ := time.LoadLocation("Europe/Sofia")
	clock := func(ts time.Time) string { return ts.In(sofia).Format("01-02 15:04") }

	c := get("/api/nodes/" + itoa(city) + "/calendar?from=2030-01-07&days=3")
	var names []string
	for _, x := range c.Campaigns {
		names = append(names, x.Name)
	}
	if c.Screens != 1 || len(names) != 4 || names[0] != "Sale" || names[3] != "Base" {
		t.Fatalf("the division's campaigns, strongest first: %v", names)
	}
	for _, x := range c.Campaigns {
		switch x.Name {
		case "Lunch":
			if len(x.Plays) != 3 || clock(x.Plays[0].Start) != "01-07 11:00" || clock(x.Plays[2].End) != "01-09 14:00" || x.Screens != 1 {
				t.Fatalf("lunch: %+v", x)
			}
		case "Sale":
			if len(x.Plays) != 1 || clock(x.Plays[0].Start) != "01-08 00:00" || clock(x.Plays[0].End) != "01-09 00:00" {
				t.Fatalf("the sale: %+v", x)
			}
		case "Totems":
			if x.Screens != 0 {
				t.Fatalf("aimed here, but at no screen of this shape: %+v", x)
			}
		}
	}
	// The screen's own calendar leaves out what does not reach it.
	d := get("/api/nodes/" + itoa(site) + "/calendar?from=2030-01-07&days=3&device=" + itoa(tv.ID))
	for _, x := range d.Campaigns {
		if x.Name == "Totems" {
			t.Fatalf("a portrait campaign on a landscape screen: %+v", d)
		}
	}
	if len(d.Campaigns) != 3 {
		t.Fatalf("the screen: %+v", d)
	}
	if code, _ := root.do("GET", "/api/nodes/"+itoa(site)+"/calendar?days=100", nil, nil); code != http.StatusBadRequest {
		t.Fatalf("too many days: %d", code)
	}
}
