package media

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test binary stands in for a tool that never answers.
func TestMain(m *testing.M) {
	if os.Getenv("MARQUEE_TEST_HANG") == "1" {
		time.Sleep(time.Hour)
	}
	os.Exit(m.Run())
}

// A file that makes ffprobe hang fails after the time limit instead of
// holding up every upload after it.
func TestProbeGivesUp(t *testing.T) {
	t.Setenv("MARQUEE_TEST_HANG", "1")
	old := probeTimeout
	probeTimeout = time.Second
	defer func() { probeTimeout = old }()

	exe, _ := os.Executable()
	src := filepath.Join(t.TempDir(), "x.mp4")
	os.WriteFile(src, []byte("not a video"), 0o600)
	start := time.Now()
	_, err := Tools{FFprobe: exe}.Probe(context.Background(), src)
	if err == nil || !strings.Contains(err.Error(), "ffprobe") {
		t.Fatalf("want a time-out error, got %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("gave up after %v", d)
	}
}
