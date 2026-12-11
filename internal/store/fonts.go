package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

// Font is a typeface a client uploaded for its brand.
type Font struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"-"`
	Name     string `json:"name"`
	SHA256   string `json:"-"`
	Ext      string `json:"-"`
}

// Key is how a brand or a recipe names the font, beside the built-in ones.
func (f *Font) Key() string { return FontKeyPrefix + strconv.FormatInt(f.ID, 10) }

const FontKeyPrefix = "f:"

// FontID is the font a key names; 0 for the built-in fonts.
func FontID(key string) int64 {
	if !strings.HasPrefix(key, FontKeyPrefix) {
		return 0
	}
	id, _ := strconv.ParseInt(key[len(FontKeyPrefix):], 10, 64)
	return id
}

// AddFont keeps a font for the client; the same file again is the same font.
func (s *Store) AddFont(ctx context.Context, clientID int64, name, sha, ext string) (*Font, error) {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO fonts (client_id, name, sha256, ext) VALUES (?, ?, ?, ?)
		 ON CONFLICT (client_id, sha256) DO UPDATE SET name = excluded.name`,
		clientID, strings.TrimSpace(name), sha, ext); err != nil {
		return nil, err
	}
	return scanFont(s.db.QueryRowContext(ctx,
		`SELECT id, client_id, name, sha256, ext FROM fonts WHERE client_id = ? AND sha256 = ?`, clientID, sha))
}

func (s *Store) Font(ctx context.Context, id int64) (*Font, error) {
	return scanFont(s.db.QueryRowContext(ctx, `SELECT id, client_id, name, sha256, ext FROM fonts WHERE id = ?`, id))
}

// Fonts lists the client's fonts by name.
func (s *Store) Fonts(ctx context.Context, clientID int64) ([]*Font, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, client_id, name, sha256, ext FROM fonts WHERE client_id = ? ORDER BY name`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Font{}
	for rows.Next() {
		f, err := scanFont(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func scanFont(row interface{ Scan(...any) error }) (*Font, error) {
	var f Font
	err := row.Scan(&f.ID, &f.ClientID, &f.Name, &f.SHA256, &f.Ext)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &f, err
}
