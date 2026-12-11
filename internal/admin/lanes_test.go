package admin_test

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"marquee/internal/media"
)

// While one client's long video converts, its next ones wait behind another
// client's, checks and images do not wait at all, and a video that only needs
// another container or sound is repackaged in seconds instead of converted.
func TestConversionLanes(t *testing.T) {
	tools := media.FindTools("")
	if tools.FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	dir := t.TempDir()
	gen := func(name string, args ...string) []byte {
		p := filepath.Join(dir, name)
		if out, err := exec.Command(tools.FFmpeg, append(append([]string{"-v", "error", "-y"}, args...), p)...).CombinedOutput(); err != nil {
			t.Fatalf("make %s: %v %s", name, err, out)
		}
		data, _ := os.ReadFile(p)
		return data
	}
	// Small to upload, slow to encode.
	long := gen("long.mkv", "-f", "lavfi", "-i", "smptebars=size=1920x1080:rate=30", "-t", "300", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "51")
	// Fine for the players but in MKV; the second with MP2 sound.
	clip := gen("clip.mkv", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25", "-f", "lavfi", "-i", "sine", "-t", "5",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	mp2 := gen("mp2.mkv", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25", "-f", "lavfi", "-i", "sine", "-t", "5",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "mp2")

	e := newEnv(t)
	root := e.login("root@hub")
	a := root.mustNode(nil, "client", "A")
	b := root.mustNode(nil, "client", "B")
	always := `{"image_screen":"1920x1080","image_quality":"normal","video_auto":"always","video_max":1080,"video_quality":"normal"}`
	problems := strings.Replace(always, `"always"`, `"problems"`, 1)
	upload := func(node int64, name string, data []byte, prep string) int64 {
		_, up := root.uploadWith(node, name, data, prep)
		if len(up) != 1 || up[0].Media == nil {
			t.Fatalf("upload %s: %+v", name, up)
		}
		return up[0].Media.ID
	}
	find := func(node, id int64) mediaItem {
		for _, m := range root.mediaList(node) {
			if m.ID == id {
				return m
			}
		}
		t.Fatalf("media %d gone", id)
		return mediaItem{}
	}

	a1 := upload(a, "a1.mkv", long, always)
	for deadline := time.Now().Add(10 * time.Second); find(a, a1).Step != "convert"; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("a1 is not converting: %+v", find(a, a1))
		}
	}
	a2 := upload(a, "a2.mkv", long, always)
	b1 := upload(b, "b1.mkv", long, always)
	time.Sleep(2 * time.Second) // both checked and waiting for the encoder
	if m := find(b, b1); m.Step != "queued" || m.Position != 1 || m.ETA <= 0 {
		t.Fatalf("b's video waits first: %+v", m)
	}
	if m := find(a, a2); m.Step != "queued" || m.Position != 2 {
		t.Fatalf("a's second video waits behind b's: %+v", m)
	}

	start := time.Now()
	img := upload(b, "logo.png", testPNG(320, 180), problems)
	root.waitReady(b, img, 5*time.Second)
	rm := upload(b, "clip.mkv", clip, problems)
	if m := root.waitReady(b, rm, 10*time.Second); m.Ext != "mp4" || m.VideoCodec != "h264" || len(m.Warnings) == 0 || m.Warnings[0].Code != "converted" {
		t.Fatalf("repackaged: %+v", m)
	}
	au := upload(b, "mp2.mkv", mp2, problems)
	if m := root.waitReady(b, au, 10*time.Second); m.Ext != "mp4" || m.AudioCodec != "aac" {
		t.Fatalf("sound converted: %+v", m)
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Fatalf("the quick work waited %v", d)
	}
	if m := find(a, a1); m.Step != "convert" {
		t.Fatalf("a1 should still be converting: %+v", m)
	}

	for _, id := range []int64{a1, a2, b1} {
		root.mustDo("DELETE", "/api/media/"+itoa(id), nil, http.StatusNoContent, nil)
	}
}
