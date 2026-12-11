package admin

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"marquee/internal/auth"
	"marquee/internal/campaign"
	"marquee/internal/media"
	"marquee/internal/store"
)

// An emergency message ("Closed today", "Back in 10 minutes") goes on every
// screen under a node at once and covers everything, own ads included, until
// it is stopped or, when it was given a time, until that time is up: the
// screens take it off by themselves then, network or not. Behind the button
// it is a board and a campaign marked Emergency; stopping it removes both, so
// they do not pile up in the lists, and so does the hub once it has run out.

// Longest an emergency message may be set to run, in minutes: a week.
const maxEmergencyMinutes = 7 * 24 * 60

const emergencyItemS = 60

var emergencyThemes = map[string][3]string{ // background, title, text
	"red":    {"#b91c1c", "#ffffff", "#ffffff"},
	"yellow": {"#facc15", "#111827", "#111827"},
	"dark":   {"#111827", "#ffffff", "#facc15"},
}

type emergencyDTO struct {
	CampaignID int64  `json:"campaign_id"`
	Title      string `json:"title"`
	NodeID     int64  `json:"node_id"`
	NodeName   string `json:"node_name"`
	StartedAt  string `json:"started_at"`
	MediaID    int64  `json:"media_id"`
	CanStop    bool   `json:"can_stop"`
	// When it comes off the screens by itself; absent: when stopped.
	EndsAt string `json:"ends_at,omitempty"`
}

// canAlert reports whether u may put an emergency message on n's screens:
// publishing there without anyone's approval.
func canAlert(u *store.User, n *store.Node) bool {
	return !n.House && auth.Can(u, n, auth.PermPublish) && !auth.NeedsApproval(u, n)
}

// emergencies lists the live emergency messages that show on n's screens or
// on part of them.
func (s *Server) emergencies(ctx context.Context, u *store.User, n *store.Node, nodeOf func(int64) *store.Node) ([]emergencyDTO, error) {
	cs, err := s.store.CampaignsAround(ctx, n)
	if err != nil {
		return nil, err
	}
	out := []emergencyDTO{}
	for _, c := range cs {
		if !c.LiveVersionID.Valid {
			continue
		}
		v, err := s.store.Version(ctx, c.LiveVersionID.Int64)
		if err != nil {
			return nil, err
		}
		spec, err := campaign.ParseSpec(v.Spec)
		if err != nil || !spec.Emergency {
			continue
		}
		covers := false
		for _, id := range spec.Targets {
			if t := nodeOf(id); t != nil && (n.IsUnder(t) || t.IsUnder(n)) {
				covers = true
			}
		}
		owner := nodeOf(c.NodeID)
		if !covers || owner == nil {
			continue
		}
		rule, err := spec.Rule(s.loc)
		if err == nil && !rule.End.IsZero() && !rule.End.After(time.Now()) {
			// Its time is up: the screens dropped it already; so does the hub.
			if err := s.removeEmergency(ctx, c, spec); err != nil {
				return nil, err
			}
			s.store.Audit(ctx, 0, "emergency.expire", owner.ID, strings.TrimPrefix(c.Name, "🚨 "))
			continue
		}
		d := emergencyDTO{CampaignID: c.ID, Title: strings.TrimPrefix(c.Name, "🚨 "), NodeID: owner.ID, NodeName: owner.Name,
			StartedAt: v.CreatedAt, CanStop: canAlert(u, owner)}
		if len(spec.Items) > 0 {
			d.MediaID = spec.Items[0].MediaID
		}
		if err == nil && !rule.End.IsZero() {
			d.EndsAt = rule.End.Format(time.RFC3339)
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *Server) listEmergencies(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermView) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	list, err := s.emergencies(r.Context(), u, n, s.nodeLookup(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"active": list, "can_start": canAlert(u, n) && s.worker.Tools().FFmpeg != ""})
}

func (s *Server) startEmergency(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !canAlert(u, n) {
		forbidden(w)
		return
	}
	if s.worker.Tools().FFmpeg == "" {
		writeErr(w, http.StatusBadRequest, "ffmpeg is not available on the server")
		return
	}
	var in struct {
		Title string `json:"title"`
		Text  string `json:"text"`
		Theme string `json:"theme"`
		// How long it shows; 0: until stopped.
		Minutes int `json:"minutes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Minutes < 0 || in.Minutes > maxEmergencyMinutes {
		writeErr(w, http.StatusBadRequest, "an emergency message runs for up to a week")
		return
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > 80 {
		writeErr(w, http.StatusBadRequest, "write the message (up to 80 characters)")
		return
	}
	brand, _, err := s.nodeBrand(r.Context(), n)
	if err != nil {
		s.fail(w, err)
		return
	}
	colors, ok := emergencyThemes[in.Theme]
	if in.Theme == "brand" && len(brand.Colors) > 0 {
		colors, ok = [3]string{brand.Colors[0], "#ffffff", "#ffffff"}, true
	}
	if !ok {
		colors = emergencyThemes["red"]
	}
	b := media.Board{Title: title, Subtitle: in.Text, Font: brand.Font,
		Background: colors[0], TitleColor: colors[1], TextColor: colors[2], ValueColor: colors[2]}
	if msg := s.checkBoard(r, n, &b); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	name := "🚨 " + title
	m, err := s.store.CreateMedia(r.Context(), store.NewMedia{Node: n, Name: name, Kind: "image", Ext: "png", Recipe: b.JSON(), UploadedBy: u.ID})
	if err != nil {
		s.fail(w, err)
		return
	}
	// Drawn here, not in the queue: it must be on the screens now.
	if err := s.worker.RenderNow(r.Context(), m.ID); err != nil {
		s.fail(w, err)
		return
	}
	spec := campaign.Spec{Items: []campaign.Item{{MediaID: m.ID, DurationS: emergencyItemS}}, Fit: "meet",
		Targets: []int64{n.ID}, Days: []int{}, Emergency: true}
	if in.Minutes > 0 {
		// To the minute, as schedules go, and not a moment short.
		end := time.Now().In(s.loc).Add(time.Duration(in.Minutes) * time.Minute)
		if end.Truncate(time.Minute).Before(end) {
			end = end.Truncate(time.Minute).Add(time.Minute)
		}
		spec.End = end.Format("2006-01-02T15:04")
	}
	c, err := s.store.CreateCampaign(r.Context(), n, name, spec.JSON(), u.ID)
	if err == nil {
		_, err = s.store.CreateVersion(r.Context(), c.ID, spec.JSON(), spec.MediaIDs(), "approved", u.ID)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.audit(r, "emergency.start", n.ID, title)
	s.log.Warn("Пуснато спешно съобщение", "звено", n.Name, "текст", title, "от", u.Email)
	s.listEmergencies(w, r)
}

// stopEmergency takes the message off the screens and removes it.
func (s *Server) stopEmergency(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	cid, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	c, err := s.store.Campaign(r.Context(), cid)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	owner, err := s.store.Node(r.Context(), c.NodeID)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	spec, _ := campaign.ParseSpec(c.Draft)
	if !spec.Emergency {
		writeErr(w, http.StatusBadRequest, "not an emergency message")
		return
	}
	if !canAlert(u, owner) {
		forbidden(w)
		return
	}
	if err := s.removeEmergency(r.Context(), c, spec); err != nil {
		s.fail(w, err)
		return
	}
	s.audit(r, "emergency.stop", owner.ID, strings.TrimPrefix(c.Name, "🚨 "))
	s.log.Info("Спряно спешно съобщение", "звено", owner.Name, "текст", strings.TrimPrefix(c.Name, "🚨 "), "от", u.Email)
	s.listEmergencies(w, r)
}

// removeEmergency deletes the message's campaign and its board.
func (s *Server) removeEmergency(ctx context.Context, c *store.Campaign, spec campaign.Spec) error {
	if err := s.store.DeleteCampaign(ctx, c.ID); err != nil {
		return err
	}
	for _, id := range spec.MediaIDs() {
		m, err := s.store.Media(ctx, id)
		if err != nil {
			continue
		}
		if inUse, err := s.store.MediaInUse(ctx, id); err == nil && !inUse {
			if orphan, err := s.store.DeleteMedia(ctx, m); err == nil && orphan {
				s.storage.Remove(m.SHA256, m.Ext)
			}
		}
	}
	return nil
}
