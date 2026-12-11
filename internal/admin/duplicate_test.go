package admin_test

import (
	"net/http"
	"testing"
	"time"

	"marquee/internal/campaign"
	"marquee/internal/store"
)

// A copy starts as a draft on the same node with the same playlist, screens
// and schedule; an editor without the right to create cannot make one.
func TestDuplicateCampaign(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	site := root.mustNode(p(gym), "site", "Sofia")
	_, up := root.upload(gym, "ad.png", testPNG(320, 180))
	id := root.waitReady(gym, up[0].Media.ID, 5*time.Second).ID
	var c struct{ ID int64 }
	root.mustDo("POST", "/api/campaigns", map[string]any{"node_id": gym, "name": "Summer"}, http.StatusCreated, &c)
	spec := campaign.Spec{Items: []campaign.Item{{MediaID: id, DurationS: 5}}, Targets: []int64{site},
		Start: "2026-06-01T00:00", Priority: -1}
	root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "Summer", "spec": spec}, http.StatusOK, nil)

	var cp struct{ ID int64 }
	root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/duplicate", nil, http.StatusCreated, &cp)
	var got struct {
		Name   string
		NodeID int64 `json:"node_id"`
		State  string
		Draft  campaign.Spec
	}
	root.mustDo("GET", "/api/campaigns/"+itoa(cp.ID), nil, http.StatusOK, &got)
	if cp.ID == c.ID || got.Name != "Summer (копие)" || got.NodeID != gym || got.State != "draft" ||
		len(got.Draft.Items) != 1 || got.Draft.Items[0].MediaID != id || len(got.Draft.Targets) != 1 ||
		got.Draft.Targets[0] != site || got.Draft.Start != spec.Start || got.Draft.Priority != -1 {
		t.Fatalf("the copy: %+v", got)
	}
	// The copy holds its file: it cannot be deleted while the copy uses it.
	if code, _ := root.do("DELETE", "/api/media/"+itoa(id), nil, nil); code == http.StatusOK || code == http.StatusNoContent {
		t.Fatalf("a file in the copy was deleted: %d", code)
	}

	root.mustUser("viewer@gym", p(gym), []store.Role{{NodeID: gym, Role: "editor"}})
	if code, _ := e.login("viewer@gym").do("POST", "/api/campaigns/"+itoa(c.ID)+"/duplicate", nil, nil); code != http.StatusForbidden {
		t.Fatalf("an editor without create: %d", code)
	}
}
