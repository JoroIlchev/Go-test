package admin

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"marquee/internal/auth"
	"marquee/internal/campaign"
	"marquee/internal/store"
)

type nodeDTO struct {
	ID       int64    `json:"id"`
	ParentID *int64   `json:"parent_id"`
	ClientID int64    `json:"client_id"`
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	House    bool     `json:"house,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	// The operator keeps the players under it on their version.
	HoldUpdates bool `json:"hold_updates,omitempty"`
}

// planDTO is a client's plan, as the tree hands it out per client.
type planDTO struct {
	SelfTree bool `json:"self_tree"`
	MaxSites int  `json:"max_sites"`
	Sites    int  `json:"sites"`
}

type deviceDTO struct {
	ID          int64   `json:"id"`
	NodeID      *int64  `json:"node_id"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	PairingCode string  `json:"pairing_code,omitempty"`
	AuthMode    string  `json:"auth_mode"`
	AuthUser    string  `json:"auth_user"`
	HasPassword bool    `json:"has_password"`
	URL         string  `json:"url,omitempty"`
	UserAgent   string  `json:"user_agent"`
	LastIP      string  `json:"last_ip"`
	LastSeenAt  *string `json:"last_seen_at"`
	CreatedAt   string  `json:"created_at"`
	// When the device was told to check in next, and since when it is
	// considered offline (missed that check by more than the grace period).
	NextCheckAt  *string `json:"next_check_at"`
	OfflineSince *string `json:"offline_since"`
	// What Marquee Player reported; absent for other players.
	Info *store.DeviceInfo `json:"info,omitempty"`
	// Player is the device's number, PEG- and the start of the id it made
	// for itself, as its settings screen shows it.
	Player string `json:"player,omitempty"`
	// How Marquee Player turns the picture (store.Orientations).
	Orientation string `json:"orientation"`
	// Where Marquee Player keeps the files (store.Storages).
	Storage string `json:"storage"`
	// The screen's labels.
	Tags []string `json:"tags"`
	// The operator keeps this screen on its player version.
	HoldUpdates bool `json:"hold_updates,omitempty"`
}

func toNodeDTO(n *store.Node) nodeDTO {
	d := nodeDTO{ID: n.ID, ClientID: n.ClientID, Kind: n.Kind, Name: n.Name, House: n.House, Tags: n.Tags, HoldUpdates: n.HoldUpdates}
	if n.ParentID.Valid {
		d.ParentID = &n.ParentID.Int64
	}
	return d
}

// toDeviceDTO exposes the secret URL and pairing code only to super admins.
func toDeviceDTO(d *store.Device, u *store.User, publicURL string) deviceDTO {
	out := deviceDTO{
		ID: d.ID, Name: d.Name, Status: d.Status, AuthMode: d.AuthMode, AuthUser: d.AuthUser,
		HasPassword: d.AuthPassHash != "", UserAgent: d.UserAgent, LastIP: d.LastIP, CreatedAt: d.CreatedAt,
		Info: d.ParsedInfo(), Orientation: d.Orientation, Storage: d.Storage, Tags: d.Tags,
		HoldUpdates: d.HoldUpdates,
	}
	if d.NodeID.Valid {
		out.NodeID = &d.NodeID.Int64
	}
	if d.UUID.Valid {
		out.Player = store.PlayerNumber(d.UUID.String)
	}
	// Clients see the device by its number, not whose hardware or software it is.
	if !auth.Staff(u) {
		out.UserAgent = ""
		if out.Info != nil {
			out.Info.Manufacturer, out.Info.Model = "", ""
		}
	}
	if d.LastSeenAt.Valid {
		out.LastSeenAt = &d.LastSeenAt.String
	}
	if d.NextCheckAt.Valid {
		out.NextCheckAt = &d.NextCheckAt.String
	}
	if d.OfflineSince.Valid {
		out.OfflineSince = &d.OfflineSince.String
	}
	if auth.Staff(u) {
		out.PairingCode = d.PairingCode
		out.URL = publicURL + "/d/" + d.Token + "/index.smil"
	}
	return out
}

// visibleRoots are the top nodes of what u may see: all clients for a super
// admin, their clients for a manager, otherwise the role nodes that are not
// inside another role node.
func (s *Server) visibleRoots(r *http.Request, u *store.User) ([]*store.Node, error) {
	if auth.Staff(u) {
		clients, err := s.store.Clients(r.Context())
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(clients, func(c *store.Node) bool { return !auth.Can(u, c, auth.PermView) }), nil
	}
	var nodes []*store.Node
	for _, role := range u.Roles {
		n, err := s.store.Node(r.Context(), role.NodeID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	var roots []*store.Node
	for _, n := range nodes {
		nested := false
		for _, other := range nodes {
			if other.ID != n.ID && n.IsUnder(other) {
				nested = true
				break
			}
		}
		if !nested {
			roots = append(roots, n)
		}
	}
	return roots, nil
}

func (s *Server) tree(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	roots, err := s.visibleRoots(r, u)
	if err != nil {
		s.fail(w, err)
		return
	}
	nodes, devices := []nodeDTO{}, []deviceDTO{}
	plans := map[int64]planDTO{}
	hub := s.hubURL(r.Context())
	for _, root := range roots {
		if _, ok := plans[root.ClientID]; !ok {
			plan, err := s.plan(r, root.ClientID)
			if err != nil {
				s.fail(w, err)
				return
			}
			plans[root.ClientID] = plan
		}
		sub, err := s.store.Subtree(r.Context(), root)
		if err != nil {
			s.fail(w, err)
			return
		}
		for _, n := range sub {
			nodes = append(nodes, toNodeDTO(n))
		}
		devs, err := s.store.DevicesUnder(r.Context(), root)
		if err != nil {
			s.fail(w, err)
			return
		}
		for _, d := range devs {
			devices = append(devices, toDeviceDTO(d, u, hub))
		}
	}
	out := map[string]any{
		"nodes": nodes, "devices": devices, "plans": plans, "server_time": time.Now().UTC().Format(time.RFC3339),
	}
	if s.version != "" {
		out["hub_version"] = s.version
	}
	if auth.Staff(u) {
		out["hub_url"] = hub
	}
	if rel, ok := s.app.Release(); ok && rel.Version != "" {
		out["player_app"] = rel.Version
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) plan(r *http.Request, clientID int64) (planDTO, error) {
	c, err := s.store.Node(r.Context(), clientID)
	if err != nil {
		return planDTO{}, err
	}
	sites, err := s.store.CountSites(r.Context(), clientID)
	return planDTO{SelfTree: c.SelfTree, MaxSites: c.MaxSites, Sites: sites}, err
}

// setPlan sets what a client's own admins may do with its tree; the hub
// operator's people (who are never bound by it) decide.
func (s *Server) setPlan(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if n.ParentID.Valid || n.House {
		writeErr(w, http.StatusBadRequest, "a plan is set on a client")
		return
	}
	if !auth.ManagesClient(u, n.ID) {
		forbidden(w)
		return
	}
	var in planDTO
	if !readJSON(w, r, &in) {
		return
	}
	if in.MaxSites < 0 || in.MaxSites > 100000 {
		writeErr(w, http.StatusBadRequest, "bad number of sites")
		return
	}
	if err := s.store.SetClientPlan(r.Context(), n.ID, in.SelfTree, in.MaxSites); err != nil {
		s.storeErr(w, err)
		return
	}
	s.audit(r, "node.plan", n.ID, "self_tree="+strconv.FormatBool(in.SelfTree)+" max_sites="+strconv.Itoa(in.MaxSites))
	plan, err := s.plan(r, n.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// treeLocked answers when the client's plan keeps u from adding or removing
// nodes of kind on it (kind "" for removing); the hub operator's people are
// never bound by it.
func (s *Server) treeLocked(w http.ResponseWriter, r *http.Request, u *store.User, clientID int64, kind string) bool {
	if auth.ManagesClient(u, clientID) {
		return false
	}
	plan, err := s.plan(r, clientID)
	if err != nil {
		s.fail(w, err)
		return true
	}
	if !plan.SelfTree {
		writeErr(w, http.StatusForbidden, "the client's units and sites are set up by the hub operator")
		return true
	}
	if kind == "site" && plan.MaxSites > 0 && plan.Sites >= plan.MaxSites {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("the plan allows up to %d sites", plan.MaxSites))
		return true
	}
	return false
}

func (s *Server) createNode(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var in struct {
		ParentID *int64 `json:"parent_id"`
		Kind     string `json:"kind"`
		Name     string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	var parent *store.Node
	if in.ParentID == nil {
		if !auth.Staff(u) {
			forbidden(w)
			return
		}
	} else {
		p, err := s.store.Node(r.Context(), *in.ParentID)
		if err != nil {
			s.storeErr(w, err)
			return
		}
		if !auth.Can(u, p, auth.PermAdmin) {
			forbidden(w)
			return
		}
		if s.treeLocked(w, r, u, p.ClientID, in.Kind) {
			return
		}
		parent = p
	}
	n, err := s.store.CreateNode(r.Context(), parent, in.Kind, in.Name)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	// A manager who opens a new client keeps working it.
	if parent == nil && u.IsManager && !u.AllClients {
		if err := s.store.AddManagerClient(r.Context(), u.ID, n.ID); err != nil {
			s.fail(w, err)
			return
		}
	}
	s.audit(r, "node.create", n.ID, n.Kind+" "+n.Name)
	writeJSON(w, http.StatusCreated, toNodeDTO(n))
}

// moveNode puts a division or a site under another node of the same client,
// with everything below it, and may at the same time turn a division without
// units into a site or a site without screens into a division. A move that
// would leave something playing out of place is refused with what stands in
// the way: a campaign of a node it leaves that aims at it, or a file of such
// a node that its campaigns use. Both are fixed by moving them up first.
func (s *Server) moveNode(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	var in struct {
		ParentID int64  `json:"parent_id"`
		Kind     string `json:"kind"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Kind == "" {
		in.Kind = n.Kind
	}
	if n.Kind == "client" || n.House || (in.Kind != "group" && in.Kind != "site") {
		writeErr(w, http.StatusBadRequest, "only a division or a site moves")
		return
	}
	ctx := r.Context()
	parent, err := s.store.Node(ctx, in.ParentID)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if parent.ClientID != n.ClientID || parent.Kind == "site" || parent.House || parent.IsUnder(n) {
		writeErr(w, http.StatusBadRequest, "a node moves under the client or a division of the same client, not under itself")
		return
	}
	from, err := s.store.Node(ctx, n.ParentID.Int64)
	if err != nil {
		s.fail(w, err)
		return
	}
	// Taking it from one place and adding it to another.
	if !auth.Can(u, from, auth.PermAdmin) || !auth.Can(u, parent, auth.PermAdmin) {
		forbidden(w)
		return
	}
	lock := "group"
	if in.Kind == "site" && n.Kind != "site" {
		lock = "site"
	}
	if s.treeLocked(w, r, u, n.ClientID, lock) {
		return
	}
	below, err := s.store.Subtree(ctx, n)
	if err != nil {
		s.fail(w, err)
		return
	}
	devices, err := s.store.DevicesUnder(ctx, n)
	if err != nil {
		s.fail(w, err)
		return
	}
	if in.Kind == "site" && len(below) > 1 {
		writeErr(w, http.StatusBadRequest, "a division with units cannot become a site")
		return
	}
	if in.Kind == "group" && n.Kind == "site" && len(devices) > 0 {
		writeErr(w, http.StatusBadRequest, "a site with screens cannot become a division")
		return
	}
	if msg, err := s.moveConflicts(r, n, parent, below, devices); err != nil {
		s.fail(w, err)
		return
	} else if msg != "" {
		writeErr(w, http.StatusConflict, msg)
		return
	}
	moved, err := s.store.MoveNode(ctx, n, parent, in.Kind)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	what := n.Name + ": " + from.Name + " → " + parent.Name
	if in.Kind != n.Kind {
		what += " (" + n.Kind + " → " + in.Kind + ")"
	}
	s.audit(r, "node.move", n.ID, what)
	writeJSON(w, http.StatusOK, toNodeDTO(moved))
}

// moveConflicts says what keeps n from moving under parent: campaigns of the
// nodes it leaves that aim at it or its screens, and files of those nodes
// its campaigns use; "" when nothing does.
func (s *Server) moveConflicts(r *http.Request, n, parent *store.Node, below []*store.Node, devices []*store.Device) (string, error) {
	stays := map[int64]bool{}
	for _, id := range parent.AncestorIDs() {
		stays[id] = true
	}
	var lost []int64
	for _, id := range n.AncestorIDs() {
		if id != n.ID && !stays[id] {
			lost = append(lost, id)
		}
	}
	inside := map[int64]bool{}
	for _, b := range below {
		inside[b.ID] = true
	}
	screens := map[int64]bool{}
	for _, d := range devices {
		screens[d.ID] = true
	}
	ctx := r.Context()
	campaigns, err := s.store.CampaignsAt(ctx, lost)
	if err != nil {
		return "", err
	}
	var names []string
	for _, c := range campaigns {
		specs := []string{c.Draft}
		versions, err := s.store.Versions(ctx, c.ID)
		if err != nil {
			return "", err
		}
		for _, v := range versions {
			if v.Status == "pending" || (c.LiveVersionID.Valid && v.ID == c.LiveVersionID.Int64) {
				specs = append(specs, v.Spec)
			}
		}
		if aimsAt(specs, inside, screens) {
			names = append(names, strconv.Quote(c.Name))
		}
	}
	files, err := s.store.MediaUsedUnder(ctx, n, lost)
	if err != nil {
		return "", err
	}
	var parts []string
	if len(names) > 0 {
		parts = append(parts, "campaigns from above play here: "+strings.Join(names, ", "))
	}
	if len(files) > 0 {
		quoted := make([]string, len(files))
		for i, f := range files {
			quoted[i] = strconv.Quote(f)
		}
		parts = append(parts, "files from above are used here: "+strings.Join(quoted, ", "))
	}
	return strings.Join(parts, "; "), nil
}

// aimsAt reports whether any of the specs targets one of the nodes or screens.
func aimsAt(specs []string, nodes, screens map[int64]bool) bool {
	for _, raw := range specs {
		spec, err := campaign.ParseSpec(raw)
		if err != nil {
			continue
		}
		for _, t := range spec.Targets {
			if nodes[t] {
				return true
			}
		}
		for _, d := range spec.Devices {
			if screens[d] {
				return true
			}
		}
	}
	return false
}

func (s *Server) renameNode(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	n, err := s.store.Node(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !auth.Can(u, n, auth.PermAdmin) {
		forbidden(w)
		return
	}
	if err := s.store.RenameNode(r.Context(), id, in.Name); err != nil {
		s.storeErr(w, err)
		return
	}
	s.audit(r, "node.rename", id, n.Name+" -> "+in.Name)
	w.WriteHeader(http.StatusNoContent)
}

// setHoldUpdates keeps the players under a node on their version, or lets
// them update again; the operator's people decide.
func (s *Server) setHoldUpdates(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Staff(u) {
		forbidden(w)
		return
	}
	if n.House {
		writeErr(w, http.StatusBadRequest, "the house has no screens")
		return
	}
	var in struct {
		Hold bool `json:"hold"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.store.SetHoldUpdates(r.Context(), n.ID, in.Hold); err != nil {
		s.storeErr(w, err)
		return
	}
	s.audit(r, holdAction(in.Hold), n.ID, "")
	w.WriteHeader(http.StatusNoContent)
}

func holdAction(hold bool) string {
	if hold {
		return "updates.hold"
	}
	return "updates.allow"
}

// setNodeTags replaces a site's labels; the site's admins set them.
func (s *Server) setNodeTags(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	n := s.pathNode(w, r)
	if n == nil {
		return
	}
	if !auth.Can(u, n, auth.PermAdmin) {
		forbidden(w)
		return
	}
	if n.Kind != "site" {
		writeErr(w, http.StatusBadRequest, "labels go on sites")
		return
	}
	var in struct{ Tags []string }
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.store.SetNodeTags(r.Context(), n.ID, in.Tags); err != nil {
		s.storeErr(w, err)
		return
	}
	s.audit(r, "node.tags", n.ID, strings.Join(store.CleanTags(in.Tags), ", "))
	w.WriteHeader(http.StatusNoContent)
}

// deleteNode needs admin rights on the parent: an admin cannot delete the
// node their own role sits on, and only super admins delete clients.
func (s *Server) deleteNode(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	n, err := s.store.Node(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	allowed := u.IsSuper
	if !allowed && n.ParentID.Valid {
		if p, err := s.store.Node(r.Context(), n.ParentID.Int64); err == nil {
			allowed = auth.Can(u, p, auth.PermAdmin)
		}
	}
	if !allowed {
		forbidden(w)
		return
	}
	if n.ParentID.Valid && s.treeLocked(w, r, u, n.ClientID, "") {
		return
	}
	if err := s.store.DeleteNode(r.Context(), id); err != nil {
		s.storeErr(w, err)
		return
	}
	// On the node above, which outlives it and shows it in its journal.
	s.audit(r, "node.delete", n.ParentID.Int64, n.Kind+" "+n.Name)
	w.WriteHeader(http.StatusNoContent)
}

// --- devices: super admins and managers (on their clients' sites) ---

func (s *Server) pendingDevices(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if !auth.Staff(u) {
		forbidden(w)
		return
	}
	devs, err := s.store.PendingDevices(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	out := []deviceDTO{}
	hub := s.hubURL(r.Context())
	for _, d := range devs {
		out = append(out, toDeviceDTO(d, u, hub))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) siteFor(w http.ResponseWriter, r *http.Request, id int64) *store.Node {
	site, err := s.store.Node(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return nil
	}
	if site.Kind != "site" {
		writeErr(w, http.StatusBadRequest, "devices can only be placed on a site")
		return nil
	}
	return site
}

// pairDevice places the pending device showing the code on a site. The
// operator's people and the client's admins pair onto the sites they admin;
// the code on the screen is the proof of being there, so wrong guesses lock
// the user out for a while.
func (s *Server) pairDevice(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var in struct {
		Code   string `json:"code"`
		SiteID int64  `json:"site_id"`
		Name   string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	site := s.siteFor(w, r, in.SiteID)
	if site == nil {
		return
	}
	if !auth.Can(u, site, auth.PermAdmin) {
		forbidden(w)
		return
	}
	key := "pair:" + strconv.FormatInt(u.ID, 10)
	if s.pairLimiter.Locked(key) {
		writeErr(w, http.StatusTooManyRequests, "too many wrong codes, try again later")
		return
	}
	d, err := s.store.PairDevice(r.Context(), in.Code, site, in.Name)
	if errors.Is(err, store.ErrNotFound) {
		if !auth.Staff(u) {
			s.pairLimiter.Fail(key)
		}
		writeErr(w, http.StatusNotFound, "no pending device with this code")
		return
	}
	if err != nil {
		s.storeErr(w, err)
		return
	}
	s.audit(r, "device.pair", site.ID, d.Name+" code="+in.Code)
	writeJSON(w, http.StatusOK, toDeviceDTO(d, u, s.hubURL(r.Context())))
}

func (s *Server) createLinkDevice(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if !auth.Staff(u) {
		forbidden(w)
		return
	}
	var in struct {
		SiteID int64  `json:"site_id"`
		Name   string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	site := s.siteFor(w, r, in.SiteID)
	if site == nil {
		return
	}
	if !auth.Can(u, site, auth.PermAdmin) {
		forbidden(w)
		return
	}
	d, err := s.store.CreateLinkDevice(r.Context(), site, in.Name)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	s.audit(r, "device.create", site.ID, d.Name)
	writeJSON(w, http.StatusCreated, toDeviceDTO(d, u, s.hubURL(r.Context())))
}

func (s *Server) updateDevice(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	var in struct {
		Name         *string   `json:"name"`
		SiteID       *int64    `json:"site_id"`
		Status       *string   `json:"status"`
		AuthMode     *string   `json:"auth_mode"`
		AuthUser     *string   `json:"auth_user"`
		AuthPassword *string   `json:"auth_password"`
		RotateToken  bool      `json:"rotate_token"`
		Orientation  *string   `json:"orientation"`
		Storage      *string   `json:"storage"`
		Tags         *[]string `json:"tags"`
		HoldUpdates  *bool     `json:"hold_updates"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	// The client's admins name, move and turn their screens; blocking,
	// access and the player's updates stay with the operator.
	if !auth.Staff(u) && (in.Status != nil || in.AuthMode != nil || in.AuthUser != nil || in.AuthPassword != nil || in.RotateToken || in.HoldUpdates != nil) {
		forbidden(w)
		return
	}
	// The others edit devices on the sites they admin and move them only
	// between those; unpaired devices belong to no client yet.
	cur, err := s.store.Device(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !u.IsSuper {
		n, err := s.store.Node(r.Context(), cur.NodeID.Int64)
		if !cur.NodeID.Valid || err != nil || !auth.Can(u, n, auth.PermAdmin) {
			forbidden(w)
			return
		}
	}
	upd := store.DeviceUpdate{Name: in.Name, Status: in.Status, AuthMode: in.AuthMode,
		AuthUser: in.AuthUser, RotateToken: in.RotateToken, Orientation: in.Orientation, Storage: in.Storage, Tags: in.Tags, HoldUpdates: in.HoldUpdates}
	if in.SiteID != nil {
		if upd.Site = s.siteFor(w, r, *in.SiteID); upd.Site == nil {
			return
		}
		if !auth.Can(u, upd.Site, auth.PermAdmin) {
			forbidden(w)
			return
		}
	}
	if in.AuthPassword != nil {
		h, err := auth.HashPassword(*in.AuthPassword)
		if err != nil {
			s.storeErr(w, err)
			return
		}
		upd.AuthPassHash = &h
	}
	d, err := s.store.UpdateDevice(r.Context(), id, upd)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	// Where the screen is now, so the client's journal shows it.
	s.audit(r, "device.update", d.NodeID.Int64, d.Name)
	if in.HoldUpdates != nil {
		s.audit(r, holdAction(*in.HoldUpdates), d.NodeID.Int64, d.Name)
	}
	writeJSON(w, http.StatusOK, toDeviceDTO(d, u, s.hubURL(r.Context())))
}

// removeDevice takes a screen off its site for good (see store.UnpairDevice);
// whoever admins that site may do it, as they may pair one there.
func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	cur, err := s.store.Device(r.Context(), id)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !cur.NodeID.Valid {
		// A device waiting to be paired is only taken off the pending list,
		// which the operator's people alone see.
		if cur.Status != "pending" || !auth.Staff(u) {
			writeErr(w, http.StatusConflict, "the device is not on a site")
			return
		}
		if err := s.store.DismissDevice(r.Context(), id); err != nil {
			s.storeErr(w, err)
			return
		}
		s.audit(r, "device.dismiss", 0, cur.Name+" code="+cur.PairingCode)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	site, err := s.store.Node(r.Context(), cur.NodeID.Int64)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if !auth.Can(u, site, auth.PermAdmin) {
		forbidden(w)
		return
	}
	if _, err := s.store.UnpairDevice(r.Context(), id); err != nil {
		s.storeErr(w, err)
		return
	}
	s.audit(r, "device.remove", site.ID, cur.Name)
	w.WriteHeader(http.StatusNoContent)
}
