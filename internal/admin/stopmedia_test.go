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

// Deleting a video while the hub is still converting it stops ffmpeg at once
// and leaves no file behind. The next upload takes the freed id, so a
// conversion left running would write the video over it. While it runs, the
// library says it is converting and how far along it is.
func TestDeleteStopsProcessing(t *testing.T) {
	tools := media.FindTools("")
	if tools.FFmpeg == "" {
		t.Skip("ffmpeg not available")
	}
	src := filepath.Join(t.TempDir(), "long.mkv")
	// Quick to make, slow to turn into H.264.
	if out, err := exec.Command(tools.FFmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30",
		"-t", "120", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "51", src).CombinedOutput(); err != nil {
		t.Fatalf("make video: %v %s", err, out)
	}
	data, _ := os.ReadFile(src)

	e := newEnv(t)
	root := e.login("root@hub")
	gym := root.mustNode(nil, "client", "Gym")
	_, up := root.uploadWith(gym, "long.mkv", data,
		`{"image_screen":"1920x1080","image_quality":"normal","video_auto":"always","video_max":1080,"video_quality":"normal"}`)
	if len(up) != 1 || up[0].Media == nil {
		t.Fatalf("upload: %+v", up)
	}
	var seen mediaItem
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && seen.Progress == 0; time.Sleep(100 * time.Millisecond) {
		for _, m := range root.mediaList(gym) {
			if m.ID == up[0].Media.ID {
				seen = m
			}
		}
		if seen.Status != "processing" {
			t.Skipf("converted before it could be stopped: %s", seen.Status)
		}
	}
	if seen.Step != "convert" || seen.Progress <= 0 || seen.Progress >= 1 {
		t.Fatalf("while converting: step %q, progress %v", seen.Step, seen.Progress)
	}
	start := time.Now()
	root.mustDo("DELETE", "/api/media/"+itoa(up[0].Media.ID), nil, http.StatusNoContent, nil)
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("delete waited %v for the conversion", d)
	}

	// The worker is free for the next file, and no blob was left behind.
	_, up = root.upload(gym, "next.png", testPNG(320, 180))
	if m := root.waitReady(gym, up[0].Media.ID, 10*time.Second); m.Kind != "image" || m.Width != 320 || m.Status != "ready" {
		t.Fatalf("the next upload: %+v", m)
	}
	filepath.Walk(e.mediaDir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() && (strings.HasSuffix(p, ".mkv") || strings.HasSuffix(p, ".mp4")) {
			t.Errorf("left behind: %s", p)
		}
		return nil
	})
}
