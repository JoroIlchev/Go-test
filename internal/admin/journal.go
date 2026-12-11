package admin

import (
	"net/http"
	"strconv"
	"strings"

	"marquee/internal/auth"
	"marquee/internal/i18n"
	"marquee/internal/store"
)

// Settings kept as JSON: the journal says that they changed, not how.
var rawDetails = map[string]bool{"node.brand": true, "node.poll": true, "node.prep": true, "node.plan": true}

const journalPage = 50

type journalEntry struct {
	store.AuditEntry
	// What happened in the reader's language, and who did it: the
	// operator's people go by "Оператор" to the client's.
	What string `json:"what"`
	Who  string `json:"who"`
}

// nodeJournal lists who did what on the node and below it, newest first, a
// page at a time (?before= the last id seen), for the node's admins.
func (s *Server) nodeJournal(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermAdmin) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	entries, err := s.store.AuditUnder(r.Context(), n, before, journalPage)
	if err != nil {
		s.fail(w, err)
		return
	}
	staff := auth.Staff(u)
	out := []journalEntry{}
	for _, e := range entries {
		label, ok := actionLabels[e.Action]
		if !ok {
			label = e.Action
		}
		je := journalEntry{AuditEntry: e, What: i18n.In(u.Lang, label), Who: e.UserName}
		if je.Who == "" {
			je.Who = e.Email
		}
		if je.Who == "" {
			je.Who = i18n.In(u.Lang, "автоматично")
		}
		if e.Staff && !staff {
			je.Who, je.Email = i18n.In(u.Lang, "Оператор"), ""
		}
		if rawDetails[e.Action] {
			je.Details = ""
		}
		// "Menu v3 approved" / "Menu v3 pending" as published.
		if e.Action == "campaign.publish" {
			if d, ok := strings.CutSuffix(je.Details, " pending"); ok {
				je.Details = d + " (" + i18n.In(u.Lang, "чака одобрение") + ")"
			} else {
				je.Details = strings.TrimSuffix(je.Details, " approved")
			}
		}
		out = append(out, je)
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out, "more": len(entries) == journalPage})
}
