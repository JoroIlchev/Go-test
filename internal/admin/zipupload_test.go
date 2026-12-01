package admin_test

import (
	"archive/zip"
	"bytes"
	"net/http"
	"testing"
	"time"
)

// A ZIP of pages (as design tools download them) becomes one library item
// per page, in page order, named after the archive.
func TestUploadZip(t *testing.T) {
	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, name := range []string{"10.png", "2.png", "1.png", "__MACOSX/._1.png", "notes.txt", "pages/", "Logo final.png"} {
		f, _ := zw.Create(name)
		if name != "pages/" {
			f.Write(testPNG(200+i*2, 100))
		}
	}
	zw.Close()

	code, res := root.upload(gym, "Menu.zip", buf.Bytes())
	if code != http.StatusOK || len(res) != 4 {
		t.Fatalf("upload: %d %+v", code, res)
	}
	want := []string{"Menu 1", "Menu 2", "Menu 10", "Logo final"}
	for i, r := range res {
		if r.Error != "" || r.Media == nil || r.Media.Name != want[i] {
			t.Fatalf("page %d: %+v, want %q", i, r, want[i])
		}
		root.waitReady(gym, r.Media.ID, 10*time.Second)
	}

	if _, res := root.upload(gym, "broken.zip", []byte("not a zip")); len(res) != 1 || res[0].Error != "not a valid ZIP archive" {
		t.Fatalf("broken archive: %+v", res)
	}
	var empty bytes.Buffer
	zw = zip.NewWriter(&empty)
	f, _ := zw.Create("readme.txt")
	f.Write([]byte("hi"))
	zw.Close()
	if _, res := root.upload(gym, "docs.zip", empty.Bytes()); len(res) != 1 || res[0].Error == "" {
		t.Fatalf("archive without media: %+v", res)
	}
}
