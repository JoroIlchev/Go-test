package player

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"marquee/internal/i18n"
	"net/http"
	"regexp"
	"strings"
	"time"

	"marquee/internal/campaign"
	"marquee/internal/store"
)

// Marquee Player's API. The player calls POST /api/v1/sync in a loop:
// it reports itself and gets its manifest (what to play when, and the files
// to download). With "wait" the hub holds the call until the manifest
// differs from the version the player has, or waitMax passes, so a published
// campaign reaches the screen in seconds and every call doubles as a
// heartbeat. The device is identified by the random id the app generated on
// install, sent in X-Device-Id; it is the device's secret.

const waitMax = 50 * time.Second

var deviceIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{16,64}$`)

type syncRequest struct {
	Info    store.DeviceInfo `json:"info"`
	Version string           `json:"version"` // manifest version the player has
	Wait    bool             `json:"wait"`
}

type manifest struct {
	Version string `json:"version"`
	Status  string `json:"status"` // pending | active
	// Orientation is how to turn the picture (store.Orientations); the
	// pairing screen too, so its code reads the right way up.
	Orientation string `json:"orientation,omitempty"`
	// Storage is where to keep the files (store.Storages).
	Storage     string         `json:"storage,omitempty"`
	PairingCode string         `json:"pairing_code,omitempty"`
	Name        string         `json:"name,omitempty"`
	Site        string         `json:"site,omitempty"`
	Timezone    string         `json:"timezone"`
	Lang        string         `json:"lang"` // hub language for the player's own screens
	Segments    []manifestSeg  `json:"segments"`
	Zones       []manifestZone `json:"zones,omitempty"` // side zones the items refer to
	Files       []manifestFile `json:"files"`
	App         *manifestApp   `json:"app,omitempty"` // the player version on the hub
}

// manifestApp is the Marquee Player APK next to the hub; a player whose own
// APK has another checksum installs it.
type manifestApp struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// manifestSeg plays its items in a loop from Start until End ("" = no end).
type manifestSeg struct {
	Start string         `json:"start"`
	End   string         `json:"end"`
	Items []manifestItem `json:"items"`
	Audio string         `json:"audio,omitempty"`
}

type manifestItem struct {
	File       string `json:"file"`
	DurationMS int64  `json:"duration_ms"`    // 0: a video plays to its end
	Fit        string `json:"fit"`            // meet | fill | slice
	Zone       int    `json:"zone,omitempty"` // 1-based index into zones; 0: full screen
	// Clock is drawn by the player over a corner while the item plays, in
	// the manifest's timezone.
	Clock *campaign.Clock `json:"clock,omitempty"`
}

// manifestZone splits the screen while an item that refers to it plays: the
// item gets the rest, the zone loops its pictures (players that do not know
// zones play the item full screen).
type manifestZone struct {
	Side    string         `json:"side"`    // left | right | top | bottom
	Percent int            `json:"percent"` // of the width (left, right) or height (top, bottom)
	Items   []manifestItem `json:"items"`
}

type manifestFile struct {
	Name string `json:"name"`
	// Title is the file's name in the media library, for the player's
	// download screen.
	Title      string `json:"title,omitempty"`
	URL        string `json:"url"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	Kind       string `json:"kind"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(r.Header.Get("X-Device-Id"))
	if !deviceIDPattern.MatchString(id) {
		writeAPIError(w, http.StatusBadRequest, "missing or invalid X-Device-Id")
		return
	}
	var in syncRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	ua := playerAgent(in.Info)
	d, err := h.store.DeviceByUUID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		// Named by its number, not its hardware: clients see the name.
		name := store.PlayerNumber(id)
		if d, err = h.store.RegisterDevice(ctx, id, name, ua, clientIP(r)); err == nil {
			h.log.Info("Ново устройство чака свързване", "код", d.PairingCode, "име", name, "ip", clientIP(r))
		}
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.store.TouchDevice(ctx, d.ID, ua, clientIP(r)); err != nil {
		h.log.Warn("Посещението на устройството не се записа", "устройство", d.ID, "грешка", err)
	}
	in.Info.Content = in.Version
	if err := h.store.SetDeviceInfo(ctx, d.ID, in.Info); err != nil {
		h.log.Warn("Данните на устройството не се записаха", "устройство", d.ID, "грешка", err)
	}

	timeout := time.NewTimer(waitMax)
	defer timeout.Stop()
	for {
		// Take the channel before reading, so a change in between still wakes us.
		changed := h.store.Changed()
		if d, err = h.store.Device(ctx, d.ID); err != nil {
			h.fail(w, err)
			return
		}
		if d.Status == "blocked" {
			writeAPIError(w, http.StatusForbidden, "blocked")
			return
		}
		m, err := h.manifest(ctx, r, d)
		if err != nil {
			h.fail(w, err)
			return
		}
		if !in.Wait || m.Version != in.Version {
			// The player is back within waitMax, or right after playing this.
			h.setNextCheck(r, d, time.Now(), int(waitMax/time.Second)+10)
			writeJSON(w, m)
			return
		}
		select {
		case <-changed:
		case <-timeout.C:
			h.setNextCheck(r, d, time.Now(), int(waitMax/time.Second)+10)
			writeJSON(w, m)
			return
		case <-ctx.Done():
			return
		}
	}
}

// manifest builds what the device plays and records which versions it got.
func (h *Handler) manifest(ctx context.Context, r *http.Request, d *store.Device) (*manifest, error) {
	m := &manifest{Status: d.Status, Orientation: d.Orientation, Storage: d.Storage, Name: d.Name, Timezone: h.cfg.Loc.String(), Lang: i18n.Hub(),
		Segments: []manifestSeg{}, Files: []manifestFile{}}
	if rel, ok := h.app.Release(); ok {
		m.App = &manifestApp{URL: requestBase(r, h.cfg.PublicURL) + "/app/" + AppName, SHA256: rel.SHA256, Size: rel.Size}
	}
	if d.Status != "active" || !d.NodeID.Valid {
		if d.HoldUpdates {
			m.App = nil
		}
		m.Status = "pending"
		m.PairingCode = d.PairingCode
		m.Version = versionOf(m)
		return m, nil
	}
	site, err := h.store.Node(ctx, d.NodeID.Int64)
	if err != nil {
		return nil, err
	}
	m.Site = site.Name
	// Kept on its version: without the hub's APK in the manifest the player
	// has nothing to offer.
	held, err := h.store.UpdatesHeld(ctx, d, site)
	if err != nil {
		return nil, err
	}
	if held {
		m.App = nil
	}
	playables, media, labelOf, err := h.live(ctx, site, d)
	if err != nil {
		return nil, err
	}
	base := requestBase(r, h.cfg.PublicURL)
	b := campaign.Builder{Loc: h.cfg.Loc, Seed: uint64(d.ID)}
	segments, versions := b.Plan(time.Now(), playables, media)
	files := map[string]bool{}
	addFile := func(f *store.Media) string {
		name := f.FileName()
		if !files[name] {
			files[name] = true
			m.Files = append(m.Files, manifestFile{Name: name, Title: f.Name, URL: base + "/m/" + name, SHA256: f.SHA256,
				Size: f.Size, Kind: f.Kind, Width: f.Width, Height: f.Height, DurationMS: f.DurationMS})
		}
		return name
	}
	// Every segment plans its own copy of a campaign's zone: the same zone
	// goes into the manifest once.
	zones := map[string]int{}
	zoneOf := func(z *campaign.PlanZone) int {
		if z == nil {
			return 0
		}
		mz := manifestZone{Side: z.Side, Percent: z.Percent, Items: []manifestItem{}}
		for _, it := range z.Items {
			mz.Items = append(mz.Items, manifestItem{File: addFile(it.Media), DurationMS: int64(it.DurationS * 1000), Fit: it.Fit})
		}
		key, _ := json.Marshal(mz)
		if n, ok := zones[string(key)]; ok {
			return n
		}
		m.Zones = append(m.Zones, mz)
		zones[string(key)] = len(m.Zones)
		return len(m.Zones)
	}
	for _, s := range segments {
		ms := manifestSeg{Start: s.Start.Format(time.RFC3339), Items: []manifestItem{}}
		if !s.End.IsZero() {
			ms.End = s.End.Format(time.RFC3339)
		}
		for _, it := range s.Items {
			ms.Items = append(ms.Items, manifestItem{File: addFile(it.Media),
				DurationMS: int64(it.DurationS * 1000), Fit: it.Fit, Zone: zoneOf(it.Zone), Clock: it.Clock})
		}
		if s.Audio != nil {
			ms.Audio = addFile(s.Audio)
		}
		m.Segments = append(m.Segments, ms)
	}
	m.Version = versionOf(m)

	changed, err := h.store.SetServedVersions(ctx, d.ID, versions)
	if err != nil {
		h.log.Warn("Не се записа какво е получило устройството", "устройство", d.ID, "грешка", err)
	}
	if changed {
		var labels []string
		for _, id := range versions {
			labels = append(labels, labelOf[id].String())
		}
		what := strings.Join(labels, ", ")
		if what == "" {
			what = i18n.T("няма активни кампании")
		}
		h.log.Info("Устройството получи ново съдържание", "устройство", deviceLabel(d, site), "кампании", what)
	}
	return m, nil
}

// versionOf hashes the manifest itself: the same content, the same version.
func versionOf(m *manifest) string {
	m.Version = ""
	b, _ := json.Marshal(m)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

func playerAgent(i store.DeviceInfo) string {
	return strings.TrimSpace("marquee-player/" + i.App + " (" + strings.TrimSpace(i.Manufacturer+" "+i.Model) +
		"; Android " + i.Android + ")")
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
