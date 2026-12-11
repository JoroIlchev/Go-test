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
	"marquee/internal/store"
)

// Grand Plovdiv was made under Plovdiv 1 by mistake: it moves next to it
// with its zone and screen, which then plays what Plovdiv plays and no longer
// what Plovdiv 1 does. What would play out of place stops the move.
func TestMoveNode(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()
	sync := func(uuid string) string {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{"model":"TV"},"version":""}`)))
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

	pulse := root.mustNode(nil, "client", "PULSE")
	plovdiv := root.mustNode(p(pulse), "group", "Plovdiv")
	p1 := root.mustNode(p(plovdiv), "group", "Plovdiv 1")
	grand := root.mustNode(p(p1), "group", "Grand Plovdiv")
	zone := root.mustNode(p(grand), "site", "Етаж 01")
	var tv struct{ ID int64 }
	root.mustDo("POST", "/api/devices/pair", map[string]any{"code": sync("8a6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"), "site_id": zone, "name": "ТВ 01"}, http.StatusOK, &tv)

	_, up := root.upload(pulse, "ad.png", testPNG(320, 180))
	ad := root.waitReady(pulse, up[0].Media.ID, 5*time.Second).ID
	publish := func(owner int64, name string, spec campaign.Spec) int64 {
		var c struct{ ID int64 }
		root.mustDo("POST", "/api/campaigns", map[string]any{"node_id": owner, "name": name}, http.StatusCreated, &c)
		root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": name, "spec": spec}, http.StatusOK, nil)
		root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)
		return c.ID
	}
	item := []campaign.Item{{MediaID: ad, DurationS: 5}}
	publish(plovdiv, "Plovdiv loop", campaign.Spec{Items: item, Targets: []int64{plovdiv}})
	publish(p1, "Plovdiv 1 only", campaign.Spec{Items: item, Targets: []int64{p1}})
	playing := func() string {
		var got []struct {
			DeviceID  int64 `json:"device_id"`
			Campaigns []struct{ Name string }
		}
		root.mustDo("GET", "/api/nodes/"+itoa(zone)+"/content", nil, http.StatusOK, &got)
		var names []string
		for _, c := range got[0].Campaigns {
			names = append(names, c.Name)
		}
		return strings.Join(names, ", ")
	}
	if got := playing(); got != "Plovdiv loop, Plovdiv 1 only" {
		t.Fatalf("before the move: %q", got)
	}

	// A campaign of Plovdiv 1 aimed at Grand Plovdiv's screen stands in the way.
	aimed := publish(p1, "For the Grand", campaign.Spec{Items: item, Targets: []int64{p1}, Devices: []int64{tv.ID}})
	code, body := root.do("POST", "/api/nodes/"+itoa(grand)+"/move", map[string]any{"parent_id": plovdiv}, nil)
	if code != http.StatusConflict || !strings.Contains(body, `campaigns from above play here: \"For the Grand\"`) {
		t.Fatalf("a campaign aimed at it: %d %s", code, body)
	}
	root.mustDo("POST", "/api/campaigns/"+itoa(aimed)+"/live", map[string]any{"version_id": 0}, http.StatusOK, nil)
	root.mustDo("DELETE", "/api/campaigns/"+itoa(aimed), nil, http.StatusNoContent, nil)

	// So does a file of Plovdiv 1 that Grand Plovdiv's campaign uses.
	_, up = root.upload(p1, "p1.png", testPNG(320, 180))
	p1File := root.waitReady(p1, up[0].Media.ID, 5*time.Second).ID
	publish(grand, "Grand own", campaign.Spec{Items: []campaign.Item{{MediaID: p1File, DurationS: 5}}, Targets: []int64{grand}})
	code, body = root.do("POST", "/api/nodes/"+itoa(grand)+"/move", map[string]any{"parent_id": plovdiv}, nil)
	if code != http.StatusConflict || !strings.Contains(body, `files from above are used here: \"p1\"`) {
		t.Fatalf("a file from above: %d %s", code, body)
	}
	root.mustDo("POST", "/api/media/"+itoa(p1File)+"/move", map[string]any{"node_id": plovdiv}, http.StatusNoContent, nil)

	// Nowhere it cannot go.
	for _, to := range []int64{zone, grand, root.mustNode(nil, "client", "Other")} {
		if code, _ := root.do("POST", "/api/nodes/"+itoa(grand)+"/move", map[string]any{"parent_id": to}, nil); code != http.StatusBadRequest {
			t.Fatalf("under %d: %d", to, code)
		}
	}

	var moved struct {
		ParentID int64 `json:"parent_id"`
	}
	root.mustDo("POST", "/api/nodes/"+itoa(grand)+"/move", map[string]any{"parent_id": plovdiv}, http.StatusOK, &moved)
	if moved.ParentID != plovdiv {
		t.Fatalf("moved: %+v", moved)
	}
	if got := playing(); got != "Plovdiv loop, Grand own" {
		t.Fatalf("after the move: %q", got)
	}
	var tree struct {
		Nodes []struct {
			ID       int64
			ParentID *int64 `json:"parent_id"`
		}
	}
	root.mustDo("GET", "/api/tree", nil, http.StatusOK, &tree)
	for _, n := range tree.Nodes {
		if n.ID == zone && (n.ParentID == nil || *n.ParentID != grand) {
			t.Fatalf("the zone stays under Grand Plovdiv: %+v", n)
		}
	}

	// A site with a screen stays a site; an empty division becomes one.
	if code, _ := root.do("POST", "/api/nodes/"+itoa(zone)+"/move", map[string]any{"parent_id": grand, "kind": "group"}, nil); code != http.StatusBadRequest {
		t.Fatalf("a site with a screen became a division: %d", code)
	}
	spare := root.mustNode(p(plovdiv), "group", "Етаж 02")
	root.mustDo("POST", "/api/nodes/"+itoa(spare)+"/move", map[string]any{"parent_id": grand, "kind": "site"}, http.StatusOK, nil)

	// The client's admin moves only when the plan lets them build the tree.
	root.mustUser("boss@pulse", p(pulse), []store.Role{{NodeID: pulse, Role: "admin"}})
	root.mustDo("PUT", "/api/nodes/"+itoa(pulse)+"/plan", map[string]any{"self_tree": false}, http.StatusOK, nil)
	if code, _ := e.login("boss@pulse").do("POST", "/api/nodes/"+itoa(spare)+"/move", map[string]any{"parent_id": plovdiv}, nil); code != http.StatusForbidden {
		t.Fatalf("a locked plan: %d", code)
	}
	root.mustDo("PUT", "/api/nodes/"+itoa(pulse)+"/plan", map[string]any{"self_tree": true}, http.StatusOK, nil)
	e.login("boss@pulse").mustDo("POST", "/api/nodes/"+itoa(spare)+"/move", map[string]any{"parent_id": plovdiv}, http.StatusOK, nil)
}
