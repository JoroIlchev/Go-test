package admin_test

import (
	"net/http"
	"testing"
	"time"

	"marquee/internal/store"
)

func TestNodeBrand(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ivanov := root.mustNode(nil, "client", "Ivanov")
	gym := root.mustNode(&ivanov, "site", "Gym")
	petrov := root.mustNode(nil, "client", "Petrov")
	root.mustUser("admin@ivanov", &ivanov, []store.Role{{NodeID: ivanov, Role: "admin"}})
	root.mustUser("editor@ivanov", &ivanov, []store.Role{{NodeID: ivanov, Role: "editor", CanCreate: true}})
	admin, editor := e.login("admin@ivanov"), e.login("editor@ivanov")

	_, up := admin.upload(ivanov, "logo.jpg", testJPEG(400, 200))
	logo := admin.waitReady(ivanov, up[0].Media.ID, 10*time.Second).ID
	_, up = root.upload(petrov, "other.jpg", testJPEG(400, 200))
	foreign := root.waitReady(petrov, up[0].Media.ID, 10*time.Second).ID

	type dto struct {
		Brand struct {
			Colors []string
			Font   string
		}
		Logo    *struct{ ID int64 }
		Own     bool
		FromID  int64 `json:"from_node_id"`
		CanEdit bool  `json:"can_edit"`
	}
	brand := func(b map[string]any) map[string]any { return map[string]any{"brand": b} }
	var d dto
	if code, body := admin.do("PUT", "/api/nodes/"+itoa(ivanov)+"/brand",
		brand(map[string]any{"logo_id": logo, "colors": []string{"#FF0000", "#00aa00"}, "font": "impact"}), &d); code != 200 ||
		!d.Own || d.Logo == nil || d.Logo.ID != logo || len(d.Brand.Colors) != 2 || d.Brand.Colors[0] != "#ff0000" {
		t.Fatalf("client admin sets the brand: %d %s", code, body)
	}
	if code, body := editor.do("GET", "/api/nodes/"+itoa(gym)+"/brand", nil, &d); code != 200 ||
		d.Own || d.FromID != ivanov || d.CanEdit || d.Brand.Font != "impact" || d.Logo == nil {
		t.Fatalf("site inherits the brand: %d %s", code, body)
	}
	if code, _ := editor.do("PUT", "/api/nodes/"+itoa(gym)+"/brand", brand(map[string]any{"colors": []string{}}), nil); code != http.StatusForbidden {
		t.Fatalf("editor sets the brand: want 403, got %d", code)
	}
	for name, b := range map[string]map[string]any{
		"colour":       {"colors": []string{"red"}},
		"font":         {"colors": []string{}, "font": "papyrus"},
		"many colours": {"colors": []string{"#000000", "#000001", "#000002", "#000003", "#000004", "#000005"}},
		"foreign logo": {"colors": []string{}, "logo_id": foreign},
	} {
		if code, _ := admin.do("PUT", "/api/nodes/"+itoa(gym)+"/brand", brand(b), nil); code != http.StatusBadRequest {
			t.Errorf("%s accepted: %d", name, code)
		}
	}
	if code, _ := admin.do("PUT", "/api/nodes/"+itoa(gym)+"/brand", brand(map[string]any{"colors": []string{"#123456"}}), &d); code != 200 ||
		!d.Own || d.Logo != nil {
		t.Fatalf("site's own brand: %d %+v", code, d)
	}
	if code, _ := admin.do("PUT", "/api/nodes/"+itoa(gym)+"/brand", map[string]any{"brand": nil}, &d); code != 200 ||
		d.Own || d.FromID != ivanov {
		t.Fatalf("site inherits again: %d %+v", code, d)
	}
}
