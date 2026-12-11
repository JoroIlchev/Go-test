package admin_test

import (
	"net/http"
	"strings"
	"testing"

	"marquee/internal/store"
)

// A client's plan decides whether its own admins add and remove divisions
// and sites, and how many sites it may have; the hub operator is not bound.
func TestClientPlan(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	first := root.mustNode(p(gym), "site", "Sofia")
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	boss := e.login("boss@gym")

	// By default the client's admins grow the tree themselves.
	south := boss.mustNode(p(gym), "group", "South")

	// Up to two sites: one more, then no more, but the operator still can.
	root.mustDo("PUT", "/api/nodes/"+itoa(gym)+"/plan", map[string]any{"self_tree": true, "max_sites": 2}, http.StatusOK, nil)
	boss.mustNode(p(south), "site", "Plovdiv")
	if code, body := boss.do("POST", "/api/nodes", map[string]any{"parent_id": south, "kind": "site", "name": "Varna"}, nil); code != http.StatusBadRequest ||
		!strings.Contains(body, "the plan allows up to 2 sites") {
		t.Fatalf("third site: %d %s", code, body)
	}
	boss.mustNode(p(south), "group", "Coast") // divisions are not counted
	root.mustNode(p(south), "site", "Burgas")

	var tr struct {
		Plans map[string]struct {
			SelfTree bool `json:"self_tree"`
			MaxSites int  `json:"max_sites"`
			Sites    int
		}
	}
	boss.mustDo("GET", "/api/tree", nil, http.StatusOK, &tr)
	if pl := tr.Plans[itoa(gym)]; !pl.SelfTree || pl.MaxSites != 2 || pl.Sites != 3 {
		t.Fatalf("plan in the tree: %+v", tr.Plans)
	}

	// The operator sets the tree up alone: no adding or removing, renaming stays.
	root.mustDo("PUT", "/api/nodes/"+itoa(gym)+"/plan", map[string]any{"self_tree": false, "max_sites": 0}, http.StatusOK, nil)
	if code, body := boss.do("POST", "/api/nodes", map[string]any{"parent_id": gym, "kind": "group", "name": "North"}, nil); code != http.StatusForbidden ||
		!strings.Contains(body, "set up by the hub operator") {
		t.Fatalf("add with the tree locked: %d %s", code, body)
	}
	if code, _ := boss.do("DELETE", "/api/nodes/"+itoa(first), nil, nil); code != http.StatusForbidden {
		t.Fatalf("remove with the tree locked: %d", code)
	}
	boss.mustDo("PATCH", "/api/nodes/"+itoa(first), map[string]any{"name": "Sofia Center"}, http.StatusNoContent, nil)
	root.mustNode(p(gym), "group", "North")
	root.mustDo("DELETE", "/api/nodes/"+itoa(first), nil, http.StatusNoContent, nil)

	// Only the operator's people set a plan, and only on a client.
	if code, _ := boss.do("PUT", "/api/nodes/"+itoa(gym)+"/plan", map[string]any{"self_tree": true}, nil); code != http.StatusForbidden {
		t.Fatalf("client admin sets the plan: %d", code)
	}
	if code, _ := root.do("PUT", "/api/nodes/"+itoa(south)+"/plan", map[string]any{"self_tree": true}, nil); code != http.StatusBadRequest {
		t.Fatalf("plan on a division: %d", code)
	}
}

// A node that still owns a campaign or a file is refused with the same
// "not empty" answer as one with children or devices, not a database error.
func TestDeleteNodeWithContent(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	withCampaign := root.mustNode(p(gym), "group", "Floor 2")
	withFile := root.mustNode(p(gym), "group", "Floor 3")
	root.mustDo("POST", "/api/campaigns", map[string]any{"node_id": withCampaign, "name": "ad"}, http.StatusCreated, nil)
	if code, res := root.upload(withFile, "logo.png", testPNG(8, 8)); code != http.StatusOK || res[0].Error != "" {
		t.Fatalf("upload: %d %+v", code, res)
	}
	for _, id := range []int64{withCampaign, withFile} {
		if code, body := root.do("DELETE", "/api/nodes/"+itoa(id), nil, nil); code != http.StatusConflict ||
			!strings.Contains(body, "campaigns and files") {
			t.Fatalf("delete node %d: %d %s", id, code, body)
		}
	}
}
