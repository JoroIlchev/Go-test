package admin_test

import (
	"net/http"
	"testing"

	"marquee/internal/store"
)

func TestSlideshowStyles(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	ivanov := root.mustNode(nil, "client", "Ivanov")
	gym := root.mustNode(&ivanov, "site", "Gym")
	petrov := root.mustNode(nil, "client", "Petrov")
	root.mustUser("editor@ivanov", &ivanov, []store.Role{{NodeID: gym, Role: "editor", CanCreate: true}})
	root.mustUser("viewer@petrov", &petrov, []store.Role{{NodeID: petrov, Role: "editor", CanCreate: true}})
	editor, other := e.login("editor@ivanov"), e.login("viewer@petrov")

	style := map[string]any{"transition": "fade", "transition_s": 1, "motion": true, "background": "blur",
		"text_style": map[string]any{"font": "impact", "size": "l", "color": "#ffcc00", "box": "none"}, "logo_corner": "br"}
	type dto struct {
		ID        int64
		Name      string
		CanDelete bool `json:"can_delete"`
		Style     struct {
			LogoSize string `json:"logo_size"`
		}
	}
	var client dto
	if code, body := root.do("POST", "/api/styles", map[string]any{"node_id": ivanov, "name": "Фитнес", "style": style}, &client); code != http.StatusCreated ||
		client.Style.LogoSize != "m" {
		t.Fatalf("save on the client: %d %s", code, body)
	}
	if code, _ := editor.do("POST", "/api/styles", map[string]any{"node_id": ivanov, "name": "X", "style": style}, nil); code != http.StatusForbidden {
		t.Fatalf("editor of a site saves on the client: %d", code)
	}
	var own dto
	if code, body := editor.do("POST", "/api/styles", map[string]any{"node_id": gym, "name": "Зала", "style": style}, &own); code != http.StatusCreated {
		t.Fatalf("save on the site: %d %s", code, body)
	}
	bad := map[string]any{"transition": "explode"}
	if code, _ := editor.do("POST", "/api/styles", map[string]any{"node_id": gym, "name": "Bad", "style": bad}, nil); code != http.StatusBadRequest {
		t.Fatalf("invalid style accepted: %d", code)
	}

	var list []dto
	editor.do("GET", "/api/styles?node_id="+itoa(gym), nil, &list)
	if len(list) != 2 || list[0].Name != "Зала" || !list[0].CanDelete || list[1].Name != "Фитнес" || list[1].CanDelete {
		t.Fatalf("the site sees its own and the client's styles: %+v", list)
	}
	if code, _ := other.do("GET", "/api/styles?node_id="+itoa(gym), nil, nil); code != http.StatusForbidden {
		t.Fatalf("another client lists the styles: %d", code)
	}
	if code, _ := editor.do("DELETE", "/api/styles/"+itoa(client.ID), nil, nil); code != http.StatusForbidden {
		t.Fatalf("editor deletes the client's style: %d", code)
	}
	if code, _ := editor.do("DELETE", "/api/styles/"+itoa(own.ID), nil, nil); code != http.StatusNoContent {
		t.Fatalf("editor deletes their own style: %d", code)
	}
}
