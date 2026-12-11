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

// A campaign aimed at a label plays on every site under its node that
// carries it, whatever division the site is in, including sites labelled
// later; a division's campaign does not reach the client's other divisions.
func TestCampaignTags(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()
	sync := func(uuid string) string {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{},"version":""}`)))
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

	gym := root.mustNode(nil, "client", "Gym")
	north := root.mustNode(p(gym), "group", "North")
	south := root.mustNode(p(gym), "group", "South")
	varna := root.mustNode(p(north), "site", "Varna")
	ruse := root.mustNode(p(north), "site", "Ruse")
	sofia := root.mustNode(p(south), "site", "Sofia")
	screens := map[int64]int64{}
	for i, site := range []int64{varna, ruse, sofia} {
		uuid := []string{"1a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", "2b6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f", "3c6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"}[i]
		var d struct{ ID int64 }
		root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync(uuid), "site_id": site, "name": "Screen"}, http.StatusOK, &d)
		screens[site] = d.ID
	}
	root.mustDo("PUT", "/api/nodes/"+itoa(varna)+"/tags", map[string]any{"tags": []string{" Мол ", "мол", "Голяма  зала"}}, http.StatusNoContent, nil)
	root.mustDo("PUT", "/api/nodes/"+itoa(sofia)+"/tags", map[string]any{"tags": []string{"Мол"}}, http.StatusNoContent, nil)
	if code, _ := root.do("PUT", "/api/nodes/"+itoa(north)+"/tags", map[string]any{"tags": []string{"Мол"}}, nil); code != http.StatusBadRequest {
		t.Fatalf("labels on a division: %d", code)
	}
	var tree struct {
		Nodes []struct {
			ID   int64
			Tags []string
		}
	}
	root.mustDo("GET", "/api/tree", nil, http.StatusOK, &tree)
	for _, n := range tree.Nodes {
		if n.ID == varna && (len(n.Tags) != 2 || n.Tags[0] != "Мол" || n.Tags[1] != "Голяма зала") {
			t.Fatalf("varna's labels: %q", n.Tags)
		}
	}

	_, up := root.upload(gym, "ad.png", testPNG(320, 180))
	img := root.waitReady(gym, up[0].Media.ID, 5*time.Second).ID
	publish := func(owner int64, name string, tags ...string) int64 {
		var c struct{ ID int64 }
		root.do("POST", "/api/campaigns", map[string]any{"node_id": owner, "name": name}, &c)
		spec := campaign.Spec{Items: []campaign.Item{{MediaID: img, DurationS: 5}}, Targets: []int64{}, Tags: tags}
		root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": name, "spec": spec}, http.StatusOK, nil)
		root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)
		return c.ID
	}
	plays := func(site int64) []string {
		var got []struct {
			DeviceID  int64 `json:"device_id"`
			Campaigns []struct{ Name string }
		}
		root.mustDo("GET", "/api/nodes/"+itoa(site)+"/content", nil, http.StatusOK, &got)
		names := []string{}
		for _, d := range got {
			for _, c := range d.Campaigns {
				names = append(names, c.Name)
			}
		}
		return names
	}
	mall := publish(gym, "Mall", "МОЛ")
	if got := plays(varna); len(got) != 1 || got[0] != "Mall" {
		t.Fatalf("varna plays %q", got)
	}
	if got := plays(sofia); len(got) != 1 {
		t.Fatalf("sofia, in another division, plays %q", got)
	}
	if got := plays(ruse); len(got) != 0 {
		t.Fatalf("ruse has no label but plays %q", got)
	}
	var detail struct{ Devices int }
	root.mustDo("GET", "/api/campaigns/"+itoa(mall), nil, http.StatusOK, &detail)
	if detail.Devices != 2 {
		t.Fatalf("the campaign counts %d screens", detail.Devices)
	}

	// Labelled later, a site gets it too.
	root.mustDo("PUT", "/api/nodes/"+itoa(ruse)+"/tags", map[string]any{"tags": []string{"мол"}}, http.StatusNoContent, nil)
	if got := plays(ruse); len(got) != 1 {
		t.Fatalf("ruse labelled later plays %q", got)
	}

	// A division's campaign stays in the division.
	publish(north, "North mall", "Мол")
	if got := plays(sofia); len(got) != 1 || got[0] != "Mall" {
		t.Fatalf("sofia plays %q", got)
	}
	if got := plays(varna); len(got) != 2 {
		t.Fatalf("varna plays %q", got)
	}

	// The site's admins label it; editors and other clients do not.
	root.mustUser("ed@gym", p(gym), []store.Role{{NodeID: gym, Role: "editor", CanCreate: true}})
	if code, _ := e.login("ed@gym").do("PUT", "/api/nodes/"+itoa(varna)+"/tags", map[string]any{"tags": []string{"x"}}, nil); code != http.StatusForbidden {
		t.Fatalf("an editor labels a site: %d", code)
	}
	root.mustUser("boss@north", p(gym), []store.Role{{NodeID: north, Role: "admin"}})
	e.login("boss@north").mustDo("PUT", "/api/nodes/"+itoa(varna)+"/tags", map[string]any{"tags": []string{"Мол"}}, http.StatusNoContent, nil)
}
