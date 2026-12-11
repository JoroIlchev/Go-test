package campaign

import (
	"context"
	"fmt"
	"slices"
	"time"

	"marquee/internal/store"
)

// Label names a campaign version for people: in the log, and in the admin's
// list of what a screen has.
type Label struct {
	CampaignID int64
	Name       string
	Number     int
	House      bool // the operator's own ads, not the client's
}

func (l Label) String() string { return fmt.Sprintf("%s v%d", l.Name, l.Number) }

// Live gathers the approved campaigns that play on the device at site: those
// aimed at the site or a unit above it, or at the device itself. A broken
// campaign is skipped and reported through warn.
func Live(ctx context.Context, st *store.Store, loc *time.Location, site *store.Node, device *store.Device,
	warn func(msg string, args ...any)) ([]Playable, map[int64]*store.Media, map[int64]Label, error) {
	onPath := pathOf(site)
	campaigns, versions, err := st.LiveCampaigns(ctx, site.ClientID)
	if err != nil {
		return nil, nil, nil, err
	}
	byID := map[int64]*store.Campaign{}
	for _, c := range campaigns {
		byID[c.ID] = c
	}
	labelOf := map[int64]Label{}
	var playables []Playable
	var mediaIDs []int64
	for _, v := range versions {
		spec, err := ParseSpec(v.Spec)
		if err != nil {
			warn("Повредена кампания, пропуска се", "версия", v.ID, "грешка", err)
			continue
		}
		c := byID[v.CampaignID]
		if c == nil {
			continue
		}
		if !playsOn(c.ClientID, c.NodeID, spec, onPath, site, device) {
			continue
		}
		rule, err := spec.Rule(loc)
		if err != nil {
			warn("Невалиден график на кампания, пропуска се", "версия", v.ID, "грешка", err)
			continue
		}
		playables = append(playables, Playable{VersionID: v.ID, Spec: spec, Rule: rule})
		mediaIDs = append(mediaIDs, spec.MediaIDs()...)
		l := Label{CampaignID: v.CampaignID, Number: v.Number}
		if c := byID[v.CampaignID]; c != nil {
			l.Name, l.House = c.Name, c.ClientID != site.ClientID
		}
		labelOf[v.ID] = l
	}
	if len(playables) == 0 {
		return nil, nil, nil, nil
	}
	media, err := st.MediaByIDs(ctx, mediaIDs)
	if err != nil {
		return nil, nil, nil, err
	}
	return playables, media, labelOf, nil
}

// PlaysOn tells whether a campaign of client, owned by the node owner, plays
// on the screen d at site, as Live decides it for the screen's player.
func PlaysOn(client, owner int64, spec Spec, site *store.Node, d *store.Device) bool {
	return playsOn(client, owner, spec, pathOf(site), site, d)
}

func playsOn(client, owner int64, spec Spec, onPath map[int64]bool, site *store.Node, d *store.Device) bool {
	// A client's campaign plays only under its own node: a version
	// published before its targets moved elsewhere in the tree stays put.
	if client == site.ClientID && !onPath[owner] {
		return false
	}
	return aimed(spec, owner, onPath, site, d)
}

// Aimed tells whether a campaign of the node owner with spec reaches the
// screen d at site: aimed at the site, a node above it or the screen itself,
// or at a label of the site or the screen (for a campaign whose node is above
// them), and of the chosen shape.
func Aimed(spec Spec, owner int64, site *store.Node, d *store.Device) bool {
	return aimed(spec, owner, pathOf(site), site, d)
}

func aimed(spec Spec, owner int64, onPath map[int64]bool, site *store.Node, d *store.Device) bool {
	if spec.Screens != "" && d.Portrait() != (spec.Screens == "portrait") {
		return false
	}
	if slices.Contains(spec.Devices, d.ID) {
		return true
	}
	for _, t := range spec.Targets {
		if onPath[t] {
			return true
		}
	}
	return len(spec.Tags) > 0 && onPath[owner] && (site.HasTag(spec.Tags) || d.HasTag(spec.Tags))
}

// pathOf is the site and every node above it.
func pathOf(site *store.Node) map[int64]bool {
	onPath := map[int64]bool{}
	for _, id := range site.AncestorIDs() {
		onPath[id] = true
	}
	return onPath
}
