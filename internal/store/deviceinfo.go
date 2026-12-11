package store

import (
	"context"
	"encoding/json"
	"slices"
)

// DeviceInfo is what Marquee Player reports about the device it runs on.
// Zero values mean "unknown".
type DeviceInfo struct {
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	Android      string `json:"android"` // e.g. "7.1.1"
	SDK          int    `json:"sdk"`
	App          string `json:"app"` // player version
	ScreenW      int    `json:"screen_w"`
	ScreenH      int    `json:"screen_h"`
	Density      int    `json:"density"`
	// The largest video the hardware decoder plays smoothly.
	VideoMaxW int  `json:"video_max_w"`
	VideoMaxH int  `json:"video_max_h"`
	HEVC      bool `json:"hevc"`
	// Storage the player may use for its cache.
	FreeBytes  int64 `json:"free_bytes"`
	TotalBytes int64 `json:"total_bytes"`
	// The USB stick or SD card the player may use (0: it sees none), and
	// where the files are now: "internal" or "external"; "" from players
	// before 0.17.
	ExtFreeBytes  int64  `json:"ext_free_bytes,omitempty"`
	ExtTotalBytes int64  `json:"ext_total_bytes,omitempty"`
	Storage       string `json:"storage,omitempty"`
	LocalIP       string `json:"local_ip"`
	UptimeS       int64  `json:"uptime_s"`
	// The player is the device owner: it updates itself without asking.
	Owner bool `json:"owner,omitempty"`
	// Android 10+: may come to the front by itself (boot, screen on, after an
	// update). nil: older players that do not say.
	Autostart *bool `json:"autostart,omitempty"`
	// Android 8+: may install the updates the hub offers.
	Installs *bool `json:"installs,omitempty"`
	TV       bool  `json:"tv,omitempty"`
	// Set by the hub from the sync: the content version the player plays.
	Content string `json:"content,omitempty"`
	// How many of that content's files the player has downloaded; nil from
	// players that do not say.
	Files *FileCount `json:"files,omitempty"`
}

type FileCount struct {
	Ready int `json:"ready"`
	Total int `json:"total"`
	// Bytes on disk of all the files, the one coming included, and of all
	// together; 0 from players before 0.17.
	DoneBytes  int64 `json:"done_bytes,omitempty"`
	TotalBytes int64 `json:"total_bytes,omitempty"`
	// Why the last download failed: one of DownloadErrors, "" while all is well.
	Error string `json:"error,omitempty"`
	// The file being downloaded, as the manifest names it (sha256.ext).
	Current string `json:"current,omitempty"`
}

// DownloadErrors are the reasons Marquee Player gives for a failed download:
// no room on the device, the connection broke, the hub did not give the
// file, or it came broken.
var DownloadErrors = []string{"no_space", "network", "hub", "checksum"}

// ParsedInfo decodes what Marquee Player reported; nil for other players and unknown data.
func (d *Device) ParsedInfo() *DeviceInfo {
	if d.Info == "" {
		return nil
	}
	var i DeviceInfo
	if json.Unmarshal([]byte(d.Info), &i) != nil {
		return nil
	}
	return &i
}

func (s *Store) SetDeviceInfo(ctx context.Context, id int64, info DeviceInfo) error {
	// The player's word is stored as it is, so only known reasons go in.
	if f := info.Files; f != nil {
		if !slices.Contains(DownloadErrors, f.Error) {
			f.Error = ""
		}
		if len(f.Current) > 80 {
			f.Current = ""
		}
	}
	b, err := json.Marshal(info)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE devices SET info = ? WHERE id = ?`, string(b), id)
	return err
}
