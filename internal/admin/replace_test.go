package admin_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"testing"
	"time"

	"marquee/internal/campaign"
)

// A new version of a file takes its place once processed: the same item,
// so the published campaign plays it without a new version; the library
// tells which campaigns use a file and which files nothing uses.
func TestReplaceMedia(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	_, up := root.upload(gym, "menu.png", testPNG(320, 180))
	menu := root.waitReady(gym, up[0].Media.ID, 5*time.Second)
	_, up = root.upload(gym, "spare.png", testPNG(200, 200))
	spare := root.waitReady(gym, up[0].Media.ID, 5*time.Second).ID

	var c struct{ ID int64 }
	root.mustDo("POST", "/api/campaigns", map[string]any{"node_id": gym, "name": "Menu board"}, http.StatusCreated, &c)
	spec := campaign.Spec{Items: []campaign.Item{{MediaID: menu.ID, DurationS: 8}}, Targets: []int64{gym}}
	root.mustDo("PUT", "/api/campaigns/"+itoa(c.ID)+"/draft", map[string]any{"name": "Menu board", "spec": spec}, http.StatusOK, nil)
	root.mustDo("POST", "/api/campaigns/"+itoa(c.ID)+"/publish", nil, http.StatusOK, nil)

	type item struct {
		ID           int64
		Name         string
		Status       string
		SHA256       string `json:"sha256"`
		Width        int
		Uses         int
		Replaceable  bool
		ReplacesName string `json:"replaces_name"`
	}
	list := func() map[int64]item {
		var out struct{ Items []item }
		root.mustDo("GET", "/api/media?node_id="+itoa(gym), nil, http.StatusOK, &out)
		m := map[int64]item{}
		for _, it := range out.Items {
			m[it.ID] = it
		}
		return m
	}
	if l := list(); l[menu.ID].Uses != 1 || l[spare].Uses != 0 || !l[menu.ID].Replaceable {
		t.Fatalf("uses: %+v", l)
	}
	var usage struct {
		Campaigns []struct {
			Name    string
			Current bool
		}
	}
	root.mustDo("GET", "/api/media/"+itoa(menu.ID)+"/usage", nil, http.StatusOK, &usage)
	if len(usage.Campaigns) != 1 || usage.Campaigns[0].Name != "Menu board" || !usage.Campaigns[0].Current {
		t.Fatalf("usage: %+v", usage)
	}

	replace := func(filename string, data []byte) (int, []struct {
		Media *struct{ ID int64 }
		Error string
	}) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", filename)
		fw.Write(data)
		mw.Close()
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/media?node_id="+itoa(gym)+"&replaces="+itoa(menu.ID), &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-Marquee", "1")
		resp, err := root.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []struct {
			Media *struct{ ID int64 }
			Error string
		}
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if _, res := replace("menu.mp3", []byte("ID3")); len(res) != 1 || res[0].Error == "" {
		t.Fatalf("a song for a picture: %+v", res)
	}
	_, res := replace("menu v2.png", testPNG(640, 360))
	if len(res) != 1 || res[0].Media == nil {
		t.Fatalf("new version: %+v", res)
	}
	temp := res[0].Media.ID
	deadline := time.Now().Add(5 * time.Second)
	for {
		l := list()
		if _, still := l[temp]; !still && l[menu.ID].Width == 640 {
			if l[menu.ID].Name != "menu" || l[menu.ID].SHA256 == menu.SHA256 || l[menu.ID].Status != "ready" {
				t.Fatalf("the new version in place: %+v", l[menu.ID])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not replaced: %+v", l)
		}
		time.Sleep(50 * time.Millisecond)
	}
	// The live campaign is the same version and plays the new file.
	var got struct {
		Live *struct{ Number int } `json:"live"`
	}
	root.mustDo("GET", "/api/campaigns/"+itoa(c.ID), nil, http.StatusOK, &got)
	if got.Live == nil || got.Live.Number != 1 {
		t.Fatalf("the campaign: %+v", got.Live)
	}
}
