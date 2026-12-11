package admin_test

import (
	"net/http"
	"testing"
	"time"

	"marquee/internal/campaign"
	"marquee/internal/media"
	"marquee/internal/store"
)

// The emergency button puts a message on every screen under the node at
// once; stopping it removes the message and its picture.
func TestEmergencyMessage(t *testing.T) {
	if media.FindTools("").FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	if _, err := media.FindFont(media.Fonts["arial"]); err != nil {
		t.Skip(err)
	}
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	hall := root.mustNode(&gym, "site", "Hall")
	root.mustUser("admin@gym", &gym, []store.Role{{NodeID: gym, Role: "admin"}})
	root.mustUser("junior@gym", &gym, []store.Role{{NodeID: hall, Role: "editor", CanCreate: true, CanEdit: true, CanPublish: true, NeedsApproval: true}})
	admin, junior := e.login("admin@gym"), e.login("junior@gym")

	type list struct {
		Active []struct {
			CampaignID int64 `json:"campaign_id"`
			Title      string
			MediaID    int64 `json:"media_id"`
			CanStop    bool  `json:"can_stop"`
		}
		CanStart bool `json:"can_start"`
	}
	var l list
	junior.mustDo("GET", "/api/nodes/"+itoa(hall)+"/emergency", nil, http.StatusOK, &l)
	if l.CanStart {
		t.Fatal("a user whose publishing needs approval may start an emergency message")
	}
	if code, _ := junior.do("POST", "/api/nodes/"+itoa(hall)+"/emergency", map[string]any{"title": "X", "text": "", "theme": "red"}, nil); code != http.StatusForbidden {
		t.Fatalf("junior starts it: %d", code)
	}
	if code, body := admin.do("POST", "/api/nodes/"+itoa(gym)+"/emergency",
		map[string]any{"title": "Затворено днес", "text": "Извиняваме се за неудобството", "theme": "red"}, &l); code != http.StatusOK ||
		len(l.Active) != 1 || l.Active[0].Title != "Затворено днес" || !l.Active[0].CanStop {
		t.Fatalf("start: %d %s", code, body)
	}
	junior.mustDo("GET", "/api/nodes/"+itoa(hall)+"/emergency", nil, http.StatusOK, &l)
	if len(l.Active) != 1 || l.Active[0].CanStop {
		t.Fatalf("the site sees the client's message but cannot stop it: %+v", l)
	}
	for _, m := range admin.mediaList(gym) {
		if m.ID == l.Active[0].MediaID && (m.Status != "ready" || m.Width != 1920) {
			t.Fatalf("the message picture is drawn before the answer: %+v", m)
		}
	}

	// Its campaign cannot be edited into something else.
	var c struct{ ID int64 }
	admin.mustDo("POST", "/api/campaigns", map[string]any{"node_id": gym, "name": "Fake"}, http.StatusCreated, &c)
	spec := campaign.Spec{Items: []campaign.Item{{MediaID: l.Active[0].MediaID, DurationS: 5}}, Targets: []int64{gym}, Emergency: true}
	if code, _ := admin.do("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "Fake", "spec": spec}, nil); code != http.StatusBadRequest {
		t.Fatalf("a campaign marked emergency by hand: %d", code)
	}

	if code, body := admin.do("DELETE", "/api/nodes/"+itoa(gym)+"/emergency/"+itoa(l.Active[0].CampaignID), nil, &l); code != http.StatusOK || len(l.Active) != 0 {
		t.Fatalf("stop: %d %s", code, body)
	}
	for _, m := range admin.mediaList(gym) {
		if m.Name == "🚨 Затворено днес" {
			t.Fatal("the message picture stays in the library")
		}
	}
}

// A message given a time comes off by itself: the screens get its end with
// it, and once it has passed the hub removes it and records that it ran out.
func TestEmergencyRunsOut(t *testing.T) {
	if media.FindTools("").FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	if _, err := media.FindFont(media.Fonts["arial"]); err != nil {
		t.Skip(err)
	}
	t.Parallel()
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	type list struct {
		Active []struct {
			Title  string
			EndsAt string `json:"ends_at"`
		}
	}
	var l list
	if code, _ := root.do("POST", "/api/nodes/"+itoa(gym)+"/emergency", map[string]any{"title": "X", "theme": "red", "minutes": 8 * 24 * 60}, nil); code != http.StatusBadRequest {
		t.Fatalf("over a week: %d", code)
	}
	start := time.Now()
	root.mustDo("POST", "/api/nodes/"+itoa(gym)+"/emergency", map[string]any{"title": "Back soon", "theme": "red", "minutes": 1}, http.StatusOK, &l)
	ends, err := time.Parse(time.RFC3339, l.Active[0].EndsAt)
	if len(l.Active) != 1 || err != nil || ends.Before(start.Add(time.Minute-time.Second)) || ends.After(start.Add(2*time.Minute)) {
		t.Fatalf("ends: %+v (%v)", l, err)
	}
	time.Sleep(time.Until(ends) + time.Second)
	root.mustDo("GET", "/api/nodes/"+itoa(gym)+"/emergency", nil, http.StatusOK, &l)
	if len(l.Active) != 0 {
		t.Fatalf("still on after its time: %+v", l)
	}
	for _, m := range root.mediaList(gym) {
		if m.Name == "🚨 Back soon" {
			t.Fatal("the picture of a message that ran out stays")
		}
	}
	var j struct{ Entries []struct{ What, Who string } }
	root.mustDo("GET", "/api/nodes/"+itoa(gym)+"/journal", nil, http.StatusOK, &j)
	if len(j.Entries) == 0 || j.Entries[0].What != "Изтече спешно съобщение" || j.Entries[0].Who != "автоматично" {
		t.Fatalf("the journal: %+v", j.Entries)
	}
}
