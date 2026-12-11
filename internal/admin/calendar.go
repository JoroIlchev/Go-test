package admin

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"marquee/internal/auth"
	"marquee/internal/campaign"
	"marquee/internal/store"
)

// calendarCampaign is a live campaign that plays under the node within the
// days asked, with the stretches of time it plays.
type calendarCampaign struct {
	ID        int64             `json:"id,omitempty"`
	Name      string            `json:"name,omitempty"`
	Number    int               `json:"number"`
	House     bool              `json:"house,omitempty"`
	Emergency bool              `json:"emergency,omitempty"`
	Priority  int               `json:"priority"`
	Screens   int               `json:"screens"`
	Plays     []calendarStretch `json:"plays"`
}

type calendarStretch struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Most days a calendar shows at once.
const maxCalendarDays = 62

// nodeCalendar tells what plays under the node day by day: every live
// campaign that reaches one of its screens (or, with ?device=, that screen),
// or that is aimed at the node or a node above or below it before any screen
// is there, with when it plays from ?from= (a local date, today by default)
// for ?days= days (14 by default).
func (s *Server) nodeCalendar(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermView) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	q := r.URL.Query()
	now := time.Now().In(s.loc)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc)
	if v := q.Get("from"); v != "" {
		d, err := time.ParseInLocation("2006-01-02", v, s.loc)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "from is a date like 2026-12-14")
			return
		}
		from = d
	}
	days := 14
	if v := q.Get("days"); v != "" {
		d, err := strconv.Atoi(v)
		if err != nil || d < 1 || d > maxCalendarDays {
			writeErr(w, http.StatusBadRequest, "days is 1 to 62")
			return
		}
		days = d
	}
	to := from.AddDate(0, 0, days)

	ctx := r.Context()
	devices, err := s.store.DevicesUnder(ctx, n)
	if err != nil {
		s.fail(w, err)
		return
	}
	var one int64
	if v := q.Get("device"); v != "" {
		if one, err = strconv.ParseInt(v, 10, 64); err != nil {
			writeErr(w, http.StatusBadRequest, "bad device")
			return
		}
	}
	sites := map[int64]*store.Node{}
	type screen struct {
		d    *store.Device
		site *store.Node
	}
	var screens []screen
	for _, d := range devices {
		if d.Status != "active" || !d.NodeID.Valid || (one != 0 && d.ID != one) {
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
		screens = append(screens, screen{d, site})
	}
	if one != 0 && len(screens) == 0 {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	// Aimed at the node itself, one above or one below: it plays here as soon
	// as a screen is paired, so it shows even without screens yet.
	here := map[int64]bool{}
	for _, id := range n.AncestorIDs() {
		here[id] = true
	}
	below, err := s.store.Subtree(ctx, n)
	if err != nil {
		s.fail(w, err)
		return
	}
	for _, b := range below {
		here[b.ID] = true
	}

	campaigns, versions, err := s.store.LiveCampaigns(ctx, n.ClientID)
	if err != nil {
		s.fail(w, err)
		return
	}
	byID := map[int64]*store.Campaign{}
	for _, c := range campaigns {
		byID[c.ID] = c
	}
	out := []calendarCampaign{}
	for _, v := range versions {
		c := byID[v.CampaignID]
		spec, err := campaign.ParseSpec(v.Spec)
		if c == nil || err != nil {
			continue
		}
		reach := 0
		for _, sc := range screens {
			if campaign.PlaysOn(c.ClientID, c.NodeID, spec, sc.site, sc.d) {
				reach++
			}
		}
		aimedHere := false
		if one == 0 && c.ClientID == n.ClientID {
			for _, t := range spec.Targets {
				aimedHere = aimedHere || here[t]
			}
		}
		if reach == 0 && !aimedHere {
			continue
		}
		rule, err := spec.Rule(s.loc)
		if err != nil {
			continue
		}
		cc := calendarCampaign{ID: c.ID, Name: c.Name, Number: v.Number, Emergency: spec.Emergency,
			Priority: spec.Priority, Screens: reach, Plays: []calendarStretch{}}
		if spec.Emergency {
			cc.Priority = campaign.EmergencyPriority
		}
		// The operator's own ads go by no name to the client's people.
		if c.ClientID != n.ClientID {
			cc.House = true
			if !auth.Staff(u) {
				cc.ID, cc.Name = 0, ""
			}
		}
		for _, iv := range rule.Expand(from, to, s.loc) {
			cc.Plays = append(cc.Plays, calendarStretch{iv.Start, iv.End})
		}
		if len(cc.Plays) > 0 {
			out = append(out, cc)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].Name < out[j].Name
	})
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "days": days, "screens": len(screens), "campaigns": out})
}
