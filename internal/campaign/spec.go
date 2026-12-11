// Package campaign defines what a campaign contains (its spec), validates it
// and renders the SMIL index a player receives.
package campaign

import (
	"encoding/json"
	"fmt"
	"time"

	"marquee/internal/schedule"
)

// Spec is a campaign's content and schedule. Drafts and versions store it as JSON.
type Spec struct {
	Items   []Item  `json:"items"`
	AudioID int64   `json:"audio_id,omitempty"`
	Fit     string  `json:"fit"`     // meet (whole picture, black bars) | fill (stretch) | slice (crop)
	Targets []int64 `json:"targets"` // nodes the campaign plays on (and everything below them)
	// Devices are single screens the campaign also plays on, for when only
	// some of a site's screens should show it.
	Devices []int64 `json:"devices,omitempty"`
	// Tags aim the campaign at every site under its node that carries one of
	// these labels, now and later, whatever division the site is in.
	Tags []string `json:"tags,omitempty"`
	// Screens narrows everything above to the screens of one shape:
	// "landscape" or "portrait" (store.Device.Portrait); "" plays on all.
	Screens  string `json:"screens,omitempty"`
	Start    string `json:"start"` // "2006-01-02T15:04" local time; empty = immediately
	End      string `json:"end"`   // empty = no end
	Days     []int  `json:"days"`  // ISO weekdays; empty = every day
	TimeFrom string `json:"time_from"`
	TimeTo   string `json:"time_to"`
	// Times are further daily windows besides TimeFrom-TimeTo.
	Times    []schedule.Window `json:"times,omitempty"`
	Priority int               `json:"priority"`        // -1 fallback (only when nothing else plays), 0 normal, 1 high (e.g. a sale that replaces normal content)
	Order    string            `json:"order,omitempty"` // "" in playlist order | shuffle (a new order every day)
	// PerDay > 0 makes it a spot (the operator's own ad): the playlist
	// plays once, that many times a day, within whatever else is on.
	PerDay int `json:"per_day,omitempty"`
	// Zone splits the screen: the playlist plays in the rest of it while
	// the zone loops its own pictures beside it.
	Zone *Zone `json:"zone,omitempty"`
	// Clock shows the time over a corner while the campaign plays. Marquee
	// Player draws it; other players do not show it.
	Clock *Clock `json:"clock,omitempty"`
	// Emergency marks a message made with the emergency button: it covers
	// everything else, own ads included, until it is stopped.
	Emergency bool `json:"emergency,omitempty"`
}

// EmergencyPriority is above anything a campaign can choose.
const EmergencyPriority = 2

// FallbackPriority is below the normal one: such a campaign (a brand's base
// loop, a logo) plays only while nothing else is scheduled for the screen,
// instead of taking turns with the other campaigns.
const FallbackPriority = -1

// Zone is a strip along one side of the screen. It holds pictures only:
// cheap players decode one video at a time.
type Zone struct {
	Side    string `json:"side"`    // left | right | top | bottom
	Percent int    `json:"percent"` // of the screen's width (left, right) or height (top, bottom)
	Fit     string `json:"fit"`     // meet | fill | slice
	Items   []Item `json:"items"`
}

// Clock is the time, and optionally the date under it, in a corner.
type Clock struct {
	Corner string `json:"corner"` // tl | tr | bl | br
	Size   string `json:"size"`   // s | m | l
	Date   bool   `json:"date"`
}

const (
	MinZonePercent = 15
	MaxZonePercent = 50
	maxZoneItems   = 100
)

type Item struct {
	MediaID   int64   `json:"media_id"`
	DurationS float64 `json:"duration_s"`      // images; videos play to their end when 0
	Every     int     `json:"every,omitempty"` // >= 2: shown as every Nth item (see Sequence)
}

const maxEvery = 50

const MaxPerDay = 200

const localLayout = "2006-01-02T15:04"

func ParseSpec(raw string) (Spec, error) {
	var s Spec
	if raw == "" || raw == "{}" {
		return Spec{Fit: "meet", Items: []Item{}, Targets: []int64{}}, nil
	}
	err := json.Unmarshal([]byte(raw), &s)
	if s.Items == nil {
		s.Items = []Item{}
	}
	if s.Targets == nil {
		s.Targets = []int64{}
	}
	return s, err
}

func (s Spec) JSON() string {
	b, _ := json.Marshal(s)
	return string(b)
}

// MediaIDs lists every media item the spec references.
func (s Spec) MediaIDs() []int64 {
	seen := map[int64]bool{}
	var out []int64
	add := func(id int64) {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, it := range s.Items {
		add(it.MediaID)
	}
	add(s.AudioID)
	if s.Zone != nil {
		for _, it := range s.Zone.Items {
			add(it.MediaID)
		}
	}
	return out
}

// Rule converts the schedule fields, interpreting dates in loc.
func (s Spec) Rule(loc *time.Location) (schedule.Rule, error) {
	r := schedule.Rule{Days: s.Days, TimeFrom: s.TimeFrom, TimeTo: s.TimeTo, More: s.Times, Priority: s.Priority}
	if s.Emergency {
		r.Priority = EmergencyPriority
	}
	var err error
	if s.Start != "" {
		if r.Start, err = time.ParseInLocation(localLayout, s.Start, loc); err != nil {
			return r, fmt.Errorf("invalid start %q", s.Start)
		}
	}
	if s.End != "" {
		if r.End, err = time.ParseInLocation(localLayout, s.End, loc); err != nil {
			return r, fmt.Errorf("invalid end %q", s.End)
		}
	}
	return r, r.Validate()
}

// ValidateDraft checks what must hold even for a work in progress.
func (s Spec) ValidateDraft(loc *time.Location) error {
	switch s.Fit {
	case "", "meet", "fill", "slice":
	default:
		return fmt.Errorf("invalid fit %q", s.Fit)
	}
	if s.Priority < FallbackPriority || s.Priority > 1 {
		return fmt.Errorf("priority must be -1, 0 or 1")
	}
	if s.Screens != "" && s.Screens != "landscape" && s.Screens != "portrait" {
		return fmt.Errorf("invalid screens %q", s.Screens)
	}
	if s.Order != "" && s.Order != "shuffle" {
		return fmt.Errorf("invalid order %q", s.Order)
	}
	if s.PerDay < 0 || s.PerDay > MaxPerDay {
		return fmt.Errorf("times per day must be between 1 and %d", MaxPerDay)
	}
	share, regular := 0.0, 0
	for _, it := range s.Items {
		if it.DurationS < 0 || it.DurationS > 3600 {
			return fmt.Errorf("duration must be between 0 and 3600 seconds")
		}
		if it.Every < 0 || it.Every > maxEvery {
			return fmt.Errorf("every must be between 2 and %d", maxEvery)
		}
		if it.Every >= 2 {
			share += 1 / float64(it.Every)
		} else {
			regular++
		}
	}
	// Focus items may not take every slot: the others need room too.
	if regular > 0 && share >= 0.999 {
		return fmt.Errorf("too many frequent items")
	}
	if z := s.Zone; z != nil {
		switch z.Side {
		case "left", "right", "top", "bottom":
		default:
			return fmt.Errorf("invalid zone side %q", z.Side)
		}
		if z.Percent < MinZonePercent || z.Percent > MaxZonePercent {
			return fmt.Errorf("the side zone must take %d to %d%% of the screen", MinZonePercent, MaxZonePercent)
		}
		switch z.Fit {
		case "", "meet", "fill", "slice":
		default:
			return fmt.Errorf("invalid zone fit %q", z.Fit)
		}
		if len(z.Items) > maxZoneItems {
			return fmt.Errorf("at most %d pictures in the side zone", maxZoneItems)
		}
		for _, it := range z.Items {
			if it.DurationS < 1 || it.DurationS > 3600 {
				return fmt.Errorf("duration must be between 1 and 3600 seconds")
			}
		}
	}
	if c := s.Clock; c != nil {
		switch c.Corner {
		case "tl", "tr", "bl", "br":
		default:
			return fmt.Errorf("invalid clock corner %q", c.Corner)
		}
		switch c.Size {
		case "s", "m", "l":
		default:
			return fmt.Errorf("invalid clock size %q", c.Size)
		}
	}
	_, err := s.Rule(loc)
	return err
}

// ValidatePublish additionally requires a playable, targeted campaign.
func (s Spec) ValidatePublish(loc *time.Location) error {
	if err := s.ValidateDraft(loc); err != nil {
		return err
	}
	if len(s.Items) == 0 {
		return fmt.Errorf("the playlist is empty")
	}
	if len(s.Targets) == 0 && len(s.Devices) == 0 && len(s.Tags) == 0 {
		return fmt.Errorf("choose where the campaign plays")
	}
	if s.Zone != nil && len(s.Zone.Items) == 0 {
		return fmt.Errorf("the side zone is empty")
	}
	return nil
}
