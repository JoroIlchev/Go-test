package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// SlideshowStyle is a saved look for "Video from images"; Style is the JSON
// of media.SlideshowStyle.
type SlideshowStyle struct {
	ID        int64           `json:"id"`
	NodeID    int64           `json:"node_id"`
	Name      string          `json:"name"`
	Style     json.RawMessage `json:"style"`
	CreatedAt string          `json:"created_at"`
}

const styleCols = `id, node_id, name, style, created_at`

func scanStyle(sc interface{ Scan(...any) error }) (*SlideshowStyle, error) {
	var st SlideshowStyle
	var raw string
	if err := sc.Scan(&st.ID, &st.NodeID, &st.Name, &raw, &st.CreatedAt); err != nil {
		return nil, err
	}
	st.Style = json.RawMessage(raw)
	return &st, nil
}

// StylesOn returns the styles saved on the given nodes, by name.
func (s *Store) StylesOn(ctx context.Context, nodeIDs []int64) ([]*SlideshowStyle, error) {
	out := []*SlideshowStyle{}
	if len(nodeIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(nodeIDs))
	for i, id := range nodeIDs {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+styleCols+` FROM slideshow_styles WHERE node_id IN (`+
		placeholders(len(nodeIDs))+`) ORDER BY name COLLATE NOCASE, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		st, err := scanStyle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) Style(ctx context.Context, id int64) (*SlideshowStyle, error) {
	st, err := scanStyle(s.db.QueryRowContext(ctx, `SELECT `+styleCols+` FROM slideshow_styles WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return st, err
}

func (s *Store) CreateStyle(ctx context.Context, nodeID int64, name, style string, by int64) (*SlideshowStyle, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO slideshow_styles (node_id, name, style, created_by, created_at) VALUES (?, ?, ?, ?, ?)`,
		nodeID, strings.TrimSpace(name), style, by, now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.Style(ctx, id)
}

func (s *Store) DeleteStyle(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM slideshow_styles WHERE id = ?`, id)
	return err
}
