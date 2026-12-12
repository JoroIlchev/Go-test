package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"marquee/internal/i18n"
	"strconv"
	"strings"
)

type Node struct {
	ID        int64         `json:"id"`
	ParentID  sql.NullInt64 `json:"-"`
	ClientID  int64         `json:"client_id"`
	Kind      string        `json:"kind"`
	Name      string        `json:"name"`
	Path      string        `json:"-"`
	CreatedAt string        `json:"created_at"`
	// House marks the hub operator's own ads: a client node whose campaigns
	// play on other clients' screens, seen only by super admins.
	House bool `json:"house"`
	// SelfTree and MaxSites are a client's plan, read on client nodes: may
	// its own admins add and remove divisions and sites, and how many sites
	// it may have (0 = no limit).
	SelfTree bool `json:"self_tree"`
	MaxSites int  `json:"max_sites"`
	// Tags label a site ("Мол", "Голяма зала") so a campaign can play on
	// every site with the label, whatever division it is in.
	Tags []string `json:"tags"`
	// HoldUpdates keeps every player under the node on the Marquee Player
	// version it has: the hub stops offering its own.
	HoldUpdates bool `json:"hold_updates"`
}

var (
	ErrNotEmpty   = errors.New("node is not empty")
	ErrBadParent  = errors.New("invalid parent")
	ErrDuplicate  = errors.New("already exists")
	ErrInvalidArg = errors.New("invalid argument")
)

// AncestorIDs returns the node's ancestor chain from the root down to the node itself.
func (n *Node) AncestorIDs() []int64 {
	var ids []int64
	for _, part := range strings.Split(strings.Trim(n.Path, "/"), "/") {
		if id, err := strconv.ParseInt(part, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// IsUnder reports whether n is anc or one of its descendants.
func (n *Node) IsUnder(anc *Node) bool { return strings.HasPrefix(n.Path, anc.Path) }

const nodeCols = `id, parent_id, client_id, kind, name, path, created_at, house, self_tree, max_sites, tags, hold_updates`

func scanNode(row interface{ Scan(...any) error }) (*Node, error) {
	var n Node
	var tags string
	err := row.Scan(&n.ID, &n.ParentID, &n.ClientID, &n.Kind, &n.Name, &n.Path, &n.CreatedAt, &n.House, &n.SelfTree, &n.MaxSites, &tags, &n.HoldUpdates)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	n.Tags = []string{}
	json.Unmarshal([]byte(tags), &n.Tags)
	return &n, err
}

func (s *Store) Node(ctx context.Context, id int64) (*Node, error) {
	return scanNode(s.db.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE id = ?`, id))
}

// Subtree returns root and all its descendants, parents before children.
func (s *Store) Subtree(ctx context.Context, root *Node) ([]*Node, error) {
	return s.queryNodes(ctx,
		`SELECT `+nodeCols+` FROM nodes WHERE path LIKE ? ORDER BY length(path), name`, root.Path+"%")
}

func (s *Store) Clients(ctx context.Context) ([]*Node, error) {
	return s.queryNodes(ctx,
		`SELECT `+nodeCols+` FROM nodes WHERE parent_id IS NULL ORDER BY name`)
}

func (s *Store) queryNodes(ctx context.Context, q string, args ...any) ([]*Node, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// HouseNode returns the operator's ads node, creating it on first use.
func (s *Store) HouseNode(ctx context.Context) (*Node, error) {
	n, err := scanNode(s.db.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE house = 1 ORDER BY id LIMIT 1`))
	if !errors.Is(err, ErrNotFound) {
		return n, err
	}
	if n, err = s.CreateNode(ctx, nil, "client", i18n.T("Моята реклама")); err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE nodes SET house = 1 WHERE id = ?`, n.ID); err != nil {
		return nil, err
	}
	n.House = true
	return n, nil
}

// CreateNode adds a client (parent nil, kind "client") or a child node.
func (s *Store) CreateNode(ctx context.Context, parent *Node, kind, name string) (*Node, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidArg
	}
	switch {
	case parent == nil && kind != "client":
		return nil, ErrBadParent
	case parent != nil && kind != "group" && kind != "site":
		return nil, ErrBadParent
	case parent != nil && parent.House:
		// The operator's ads hold campaigns and media only.
		return nil, ErrBadParent
	case parent != nil && parent.Kind == "site":
		// Sites are leaves: devices hang off them, not further nodes.
		return nil, ErrBadParent
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var parentID any
	var clientID int64
	if parent != nil {
		parentID, clientID = parent.ID, parent.ClientID
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO nodes (parent_id, client_id, kind, name) VALUES (?, ?, ?, ?)`,
		parentID, clientID, kind, name)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	path := "/" + strconv.FormatInt(id, 10) + "/"
	if parent != nil {
		path = parent.Path + strconv.FormatInt(id, 10) + "/"
	} else {
		clientID = id
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE nodes SET path = ?, client_id = ? WHERE id = ?`, path, clientID, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Node(ctx, id)
}

// SetClientPlan stores what client's own admins may do with its tree.
func (s *Store) SetClientPlan(ctx context.Context, client int64, selfTree bool, maxSites int) error {
	if maxSites < 0 {
		return ErrInvalidArg
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE nodes SET self_tree = ?, max_sites = ? WHERE id = ? AND parent_id IS NULL`, selfTree, maxSites, client)
	return err
}

// CountSites returns how many sites client has.
func (s *Store) CountSites(ctx context.Context, client int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM nodes WHERE client_id = ? AND kind = 'site'`, client).Scan(&n)
	return n, err
}

func (s *Store) RenameNode(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrInvalidArg
	}
	_, err := s.db.ExecContext(ctx, `UPDATE nodes SET name = ? WHERE id = ?`, name, id)
	return err
}

// Limits for a site's labels.
const (
	MaxTags   = 20
	MaxTagLen = 40
)

// CleanTags trims the labels, folds runs of spaces and drops empty ones and
// repeats that differ only in case, keeping the first spelling.
func CleanTags(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	return out
}

// SetNodeTags replaces a site's labels.
func (s *Store) SetNodeTags(ctx context.Context, id int64, tags []string) error {
	tags = CleanTags(tags)
	if len(tags) > MaxTags {
		return ErrInvalidArg
	}
	for _, t := range tags {
		if len([]rune(t)) > MaxTagLen {
			return ErrInvalidArg
		}
	}
	js, _ := json.Marshal(tags)
	if _, err := s.db.ExecContext(ctx, `UPDATE nodes SET tags = ? WHERE id = ?`, string(js), id); err != nil {
		return err
	}
	s.notify() // the site's screens may now get campaigns aimed at a label
	return nil
}

// SetHoldUpdates keeps the players under a node on the version they have,
// or lets them update again.
func (s *Store) SetHoldUpdates(ctx context.Context, id int64, hold bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE nodes SET hold_updates = ? WHERE id = ?`, hold, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.notify() // a player waiting on its sync stops or starts being offered the update
	return nil
}

// UpdatesHeld tells whether the device is kept on its player version, by
// itself or by its site or a node above it.
func (s *Store) UpdatesHeld(ctx context.Context, d *Device, site *Node) (bool, error) {
	if d.HoldUpdates {
		return true, nil
	}
	if site == nil {
		return false, nil
	}
	for _, id := range site.AncestorIDs() {
		var hold bool
		if err := s.db.QueryRowContext(ctx, `SELECT hold_updates FROM nodes WHERE id = ?`, id).Scan(&hold); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if hold {
			return true, nil
		}
	}
	return false, nil
}

// MoveNode puts n under parent as kind ("group" or "site"), with everything
// below it; the caller has checked the move keeps the tree sound (the same
// client, parent not a site nor under n, a site without units, a division
// without screens). A division that becomes one drops a site's labels.
func (s *Store) MoveNode(ctx context.Context, n, parent *Node, kind string) (*Node, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE nodes SET parent_id = ?, kind = ? WHERE id = ?`, parent.ID, kind, n.ID); err != nil {
		return nil, err
	}
	if kind != "site" {
		if _, err := tx.ExecContext(ctx, `UPDATE nodes SET tags = '[]' WHERE id = ?`, n.ID); err != nil {
			return nil, err
		}
	}
	// The paths below n start with n's own: swap that start for the new one.
	newPath := parent.Path + strconv.FormatInt(n.ID, 10) + "/"
	if _, err := tx.ExecContext(ctx,
		`UPDATE nodes SET path = ? || substr(path, ?) WHERE path LIKE ?`,
		newPath, len(n.Path)+1, n.Path+"%"); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.notify() // the screens below get what plays at the new place
	return s.Node(ctx, n.ID)
}

// HasTag reports whether the node carries any of tags, ignoring case.
func (n *Node) HasTag(tags []string) bool {
	for _, a := range n.Tags {
		for _, b := range tags {
			if strings.EqualFold(a, b) {
				return true
			}
		}
	}
	return false
}

// DeleteNode removes an empty node. Anything with children, devices,
// campaigns or files is refused so a mis-click cannot wipe a customer's
// setup (and the last two would trip their foreign keys anyway).
func (s *Store) DeleteNode(ctx context.Context, id int64) error {
	var children, devices, campaigns, files int
	if err := s.db.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM nodes WHERE parent_id = ?),
		        (SELECT COUNT(*) FROM devices WHERE node_id = ?),
		        (SELECT COUNT(*) FROM campaigns WHERE node_id = ?),
		        (SELECT COUNT(*) FROM media WHERE node_id = ?)`, id, id, id, id).Scan(&children, &devices, &campaigns, &files); err != nil {
		return err
	}
	if children > 0 || devices > 0 || campaigns > 0 || files > 0 {
		return ErrNotEmpty
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, id)
	return err
}
