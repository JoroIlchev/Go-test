package admin_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"marquee/internal/player"
	"marquee/internal/store"
)

// A device the client removed waits again with a new code; the operator takes
// it off the pending list, and it stays off however often the player checks
// in, while the code it shows still pairs it.
func TestDismissPending(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ph := httptest.NewServer(player.New(e.st, mustStorage(e), slog.New(slog.NewTextHandler(io.Discard, nil)), player.Config{RefreshSec: 900}))
	defer ph.Close()
	const uuid = "4d6c1d0e-8a7b-4c2d-9e1f-0a1b2c3d4e5f"
	sync := func() {
		req, _ := http.NewRequest("POST", ph.URL+"/api/v1/sync", bytes.NewReader([]byte(`{"info":{},"version":""}`)))
		req.Header.Set("X-Device-Id", uuid)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
	}
	pending := func() int {
		var list []struct{ ID int64 }
		root.mustDo("GET", "/api/devices/pending", nil, http.StatusOK, &list)
		return len(list)
	}
	gym := root.mustNode(nil, "client", "Gym")
	site := root.mustNode(p(gym), "site", "Sofia")
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	boss := e.login("boss@gym")

	sync()
	d, err := e.st.DeviceByUUID(context.Background(), uuid)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/devices/" + itoa(d.ID)
	if code, _ := boss.do("DELETE", path, nil, nil); code != http.StatusConflict {
		t.Fatalf("a client's admin dismisses a pending device: %d", code)
	}
	root.mustDo("DELETE", path, nil, http.StatusNoContent, nil)
	sync()
	sync()
	if n := pending(); n != 0 {
		t.Fatalf("pending after dismissing: %d", n)
	}
	if d, _ = e.st.DeviceByUUID(context.Background(), uuid); d.Status != "pending" {
		t.Fatalf("status %q", d.Status)
	}
	boss.mustDo("POST", "/api/devices/pair", map[string]any{"code": d.PairingCode, "site_id": site, "name": "Door"}, http.StatusOK, nil)
}
