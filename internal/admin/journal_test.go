package admin_test

import (
	"net/http"
	"strings"
	"testing"

	"marquee/internal/store"
)

// The client's admin reads who did what in the client, the operator's
// people by "Оператор"; another client's actions stay out, and so does the
// journal for an editor.
func TestJournal(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	city := root.mustNode(p(gym), "group", "Sofia")
	other := root.mustNode(nil, "client", "Other")
	root.mustNode(p(other), "site", "Elsewhere")
	root.mustUser("boss@gym", p(gym), []store.Role{{NodeID: gym, Role: "admin"}})
	root.mustUser("ed@gym", p(gym), []store.Role{{NodeID: gym, Role: "editor", CanCreate: true}})
	boss := e.login("boss@gym")
	site := boss.mustNode(p(city), "site", "Center")
	boss.mustDo("PATCH", "/api/nodes/"+itoa(site), map[string]any{"name": "Center 1"}, http.StatusNoContent, nil)
	gone := boss.mustNode(p(city), "site", "Temp")
	boss.mustDo("DELETE", "/api/nodes/"+itoa(gone), nil, http.StatusNoContent, nil)

	type entry struct {
		ID       int64
		What     string
		Who      string
		NodeName string `json:"node_name"`
		Details  string
	}
	read := func(c *client, node int64) (out struct {
		Entries []entry
		More    bool
	}) {
		c.mustDo("GET", "/api/nodes/"+itoa(node)+"/journal", nil, http.StatusOK, &out)
		return out
	}
	j := read(boss, gym)
	var lines []string
	for _, x := range j.Entries {
		lines = append(lines, x.Who+": "+x.What+" @ "+x.NodeName+" "+x.Details)
	}
	all := strings.Join(lines, "\n")
	for _, want := range []string{
		"boss@gym: Изтрито звено @ Sofia site Temp",
		"boss@gym: Преименувано звено @ Center 1 Center -> Center 1",
		"boss@gym: Създадено звено @ Center 1 site Center",
		"Оператор: Създадено звено @ Sofia group Sofia",
	} {
		if !strings.Contains(all, want) {
			t.Fatalf("missing %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "Elsewhere") || strings.Contains(all, "root@hub") {
		t.Fatalf("another client's or the operator's address:\n%s", all)
	}
	// The operator sees who of the team it was.
	for _, x := range read(root, gym).Entries {
		if x.Who == "Оператор" {
			t.Fatalf("the operator's own view hides the team: %+v", x)
		}
	}
	if code, _ := e.login("ed@gym").do("GET", "/api/nodes/"+itoa(gym)+"/journal", nil, nil); code != http.StatusNotFound {
		t.Fatalf("an editor: %d", code)
	}
}
