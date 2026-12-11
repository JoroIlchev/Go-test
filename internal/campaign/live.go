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
func Live(ctx context.Context, st *store.Store, loc *time.Location, site *store.Node, device int64,
	warn func(msg string, args ...any)) ([]Playable, map[int64]*store.Media, map[int64]Label, error) {
	onPath := map[int64]bool{}
	for _, id := range site.AncestorIDs() {
		onPath[id] = true
	}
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
		// A client's campaign plays only under its own node: a version
		// published before its targets moved elsewhere in the tree stays put.
		if c := byID[v.CampaignID]; c != nil && c.ClientID == site.ClientID && !onPath[c.NodeID] {
			continue
		}
		targeted := slices.Contains(spec.Devices, device)
		for _, t := range spec.Targets {
			if onPath[t] {
				targeted = true
				break
			}
		}
		// A label reaches the sites under the campaign's own node.
		if c := byID[v.CampaignID]; c != nil && len(spec.Tags) > 0 && onPath[c.NodeID] && site.HasTag(spec.Tags) {
			targeted = true
		}
		if !targeted {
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
