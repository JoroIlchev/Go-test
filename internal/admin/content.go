package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"marquee/internal/auth"
	"marquee/internal/campaign"
	"marquee/internal/store"
)

// contentCampaign is a campaign a screen is meant to play now or later today
// and tomorrow, and whether its last index had it.
type contentCampaign struct {
	ID       int64  `json:"id,omitempty"`
	Name     string `json:"name,omitempty"` // empty for the operator's ads, to clients
	Number   int    `json:"number"`
	House    bool   `json:"house,omitempty"`
	Received bool   `json:"received"`
}

type deviceContent struct {
	DeviceID  int64             `json:"device_id"`
	Campaigns []contentCampaign `json:"campaigns"`
	// When the device last got new content.
	ServedAt string `json:"served_at,omitempty"`
	// What the player said it has downloaded; absent from other players.
	Files *store.FileCount `json:"files,omitempty"`
	// The name in the media library of the file it downloads now.
	Downloading string `json:"downloading,omitempty"`
}

// nodeContent tells, for every screen under the node, which campaigns it is
// meant to play and whether it has got them: a screen offline since before a
// campaign went out has not.
func (s *Server) nodeContent(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermView) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	ctx := r.Context()
	devices, err := s.store.DevicesUnder(ctx, n)
	if err != nil {
		s.fail(w, err)
		return
	}
	sites := map[int64]*store.Node{}
	now := time.Now()
	out := []deviceContent{}
	for _, d := range devices {
		if d.Status != "active" || !d.NodeID.Valid {
			continue
		}
		site := sites[d.NodeID.Int64]
		if site == nil {
			if site, err = s.store.Node(ctx, d.NodeID.Int64); err != nil {
				s.fail(w, err)
				return
			}
			sites[site.ID] = site
		}
		playables, media, labels, err := campaign.Live(ctx, s.store, s.loc, site, d.ID, func(string, ...any) {})
		if err != nil {
			s.fail(w, err)
			return
		}
		// The same plan the device's own index is made of.
		_, versions := campaign.Builder{Loc: s.loc, Seed: uint64(d.ID)}.Plan(now, playables, media)
		dc := deviceContent{DeviceID: d.ID, Campaigns: []contentCampaign{}}
		for _, v := range versions {
			l := labels[v]
			c := contentCampaign{ID: l.CampaignID, Name: l.Name, Number: l.Number, House: l.House,
				Received: strings.Contains(d.ServedVersions, ","+strconv.FormatInt(v, 10)+",")}
			if l.House && !auth.Staff(u) {
				c.ID, c.Name = 0, ""
			}
			dc.Campaigns = append(dc.Campaigns, c)
		}
		if d.ServedAt.Valid {
			dc.ServedAt = d.ServedAt.String
		}
		if i := d.ParsedInfo(); i != nil {
			dc.Files = i.Files
			if f := i.Files; f != nil && f.Current != "" && f.Ready < f.Total {
				for _, m := range media {
					if m.FileName() != f.Current {
						continue
					}
					// The operator's own ads go by no name to the client.
					if m.ClientID == site.ClientID || auth.Staff(u) {
						dc.Downloading = m.Name
					}
					break
				}
			}
		}
		out = append(out, dc)
	}
	writeJSON(w, http.StatusOK, out)
}
