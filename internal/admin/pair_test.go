package admin_test

import (
	"context"
	"net/http"
	"testing"

	"marquee/internal/store"
)

// The client's admins pair the screens on their sites with the code the
// screen shows, name and move them, but blocking and access stay with the
// operator. Guessing codes locks them out.
func TestClientAdminPairs(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	north := root.mustNode(p(gym), "group", "North")
	varna := root.mustNode(p(north), "site", "Varna")
	ruse := root.mustNode(p(north), "site", "Ruse")
	sofia := root.mustNode(p(gym), "site", "Sofia")
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	root.mustUser("north@gym", p(gym), []store.Role{{NodeID: north, Role: "admin"}})
	boss, nrt := e.login("boss@gym"), e.login("north@gym")

	dev, err := e.st.RegisterDevice(context.Background(), "uuid-gym", "", "Marquee", "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		ID     int64
		Name   string
		NodeID int64 `json:"node_id"`
	}
	nrt.mustDo("POST", "/api/devices/pair", map[string]any{"code": dev.PairingCode, "site_id": varna, "name": "Door"}, http.StatusOK, &d)
	if d.Name != "Door" || d.NodeID != varna {
		t.Fatalf("paired: %+v", d)
	}
	id := "/api/devices/" + itoa(d.ID)
	nrt.mustDo("PATCH", id, map[string]any{"name": "Front door", "site_id": ruse}, http.StatusOK, nil)
	if code, _ := nrt.do("PATCH", id, map[string]any{"site_id": sofia}, nil); code != http.StatusForbidden {
		t.Fatalf("moved out of the division: %d", code)
	}
	boss.mustDo("PATCH", id, map[string]any{"site_id": sofia}, http.StatusOK, nil)
	for _, in := range []map[string]any{{"status": "blocked"}, {"rotate_token": true}, {"auth_mode": "basic"}} {
		if code, _ := boss.do("PATCH", id, in, nil); code != http.StatusForbidden {
			t.Fatalf("%v by the client: %d", in, code)
		}
	}

	for i := 0; i < 10; i++ {
		if code, _ := nrt.do("POST", "/api/devices/pair", map[string]any{"code": "ZZZZZZ", "site_id": varna, "name": "x"}, nil); code != http.StatusNotFound {
			t.Fatalf("wrong code %d: %d", i, code)
		}
	}
	if code, _ := nrt.do("POST", "/api/devices/pair", map[string]any{"code": "ZZZZZZ", "site_id": varna, "name": "x"}, nil); code != http.StatusTooManyRequests {
		t.Fatalf("after ten wrong codes: %d", code)
	}
	// Others are not locked out with them.
	if code, _ := boss.do("POST", "/api/devices/pair", map[string]any{"code": "ZZZZZZ", "site_id": varna, "name": "x"}, nil); code != http.StatusNotFound {
		t.Fatalf("another admin: %d", code)
	}
}
