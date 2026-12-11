package admin_test

import (
	"net/http"
	"testing"
	"time"

	"marquee/internal/store"
)

// A file uploaded low in the tree moves up so the rest of the client can use
// it and the node it came from can be deleted; it never moves sideways or
// down, and only to a node where the user may upload.
func TestMoveMediaUp(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	north := root.mustNode(p(gym), "group", "North")
	floor := root.mustNode(p(north), "site", "Floor 2")
	south := root.mustNode(p(gym), "site", "South")

	_, up := root.upload(floor, "menu.png", testPNG(320, 180))
	id := root.waitReady(floor, up[0].Media.ID, 5*time.Second).ID
	path := "/api/media/" + itoa(id) + "/move"

	if code, _ := root.do("POST", path, map[string]any{"node_id": south}, nil); code != http.StatusBadRequest {
		t.Fatalf("sideways: %d", code)
	}
	ed := e.login(func() string {
		root.mustUser("ed@gym", p(gym), []store.Role{{NodeID: floor, Role: "editor", CanCreate: true, CanEdit: true}})
		return "ed@gym"
	}())
	if code, _ := ed.do("POST", path, map[string]any{"node_id": gym}, nil); code != http.StatusForbidden {
		t.Fatalf("an editor of the floor moves it to the client: %d", code)
	}

	root.mustDo("POST", path, map[string]any{"node_id": north}, http.StatusNoContent, nil)
	root.mustDo("POST", path, map[string]any{"node_id": gym}, http.StatusNoContent, nil)
	seen := false
	for _, m := range root.mediaList(south) {
		seen = seen || m.ID == id
	}
	if !seen {
		t.Fatal("the other site does not see the moved file")
	}
	if code, _ := root.do("POST", path, map[string]any{"node_id": north}, nil); code != http.StatusBadRequest {
		t.Fatalf("down: %d", code)
	}
	root.mustDo("DELETE", "/api/nodes/"+itoa(floor), nil, http.StatusNoContent, nil)
}
