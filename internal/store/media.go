package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type Media struct {
	ID         int64         `json:"id"`
	NodeID     int64         `json:"node_id"`
	ClientID   int64         `json:"client_id"`
	Name       string        `json:"name"`
	Kind       string        `json:"kind"`
	SHA256     string        `json:"sha256"`
	Ext        string        `json:"ext"`
	Size       int64         `json:"size"`
	Width      int           `json:"width"`
	Height     int           `json:"height"`
	DurationMS int64         `json:"duration_ms"`
	VideoCodec string        `json:"video_codec"`
	AudioCodec string        `json:"audio_codec"`
	FPS        float64       `json:"fps"`
	Bitrate    int64         `json:"bitrate"`
	Status     string        `json:"status"`
	Warnings   string        `json:"-"`
	Error      string        `json:"error"`
	HasThumb   bool          `json:"has_thumb"`
	SourceID   sql.NullInt64 `json:"-"`
	UploadedBy sql.NullInt64 `json:"-"`
	Recipe     string        `json:"-"`
	Prep       string        `json:"-"`
	CreatedAt  string        `json:"created_at"`
	// Replaces is the file this upload is a new version of (ReplaceMedia).
	Replaces sql.NullInt64 `json:"-"`
}

// FileName is the blob's name in storage and in player URLs.
func (m *Media) FileName() string { return m.SHA256 + "." + m.Ext }

const mediaCols = `id, node_id, client_id, name, kind, sha256, ext, size, width, height, duration_ms,
	video_codec, audio_codec, fps, bitrate, status, warnings, error, has_thumb, source_id, uploaded_by, recipe, prep, created_at, replaces`

func scanMedia(row interface{ Scan(...any) error }) (*Media, error) {
	var m Media
	err := row.Scan(&m.ID, &m.NodeID, &m.ClientID, &m.Name, &m.Kind, &m.SHA256, &m.Ext, &m.Size, &m.Width,
		&m.Height, &m.DurationMS, &m.VideoCodec, &m.AudioCodec, &m.FPS, &m.Bitrate, &m.Status, &m.Warnings,
		&m.Error, &m.HasThumb, &m.SourceID, &m.UploadedBy, &m.Recipe, &m.Prep, &m.CreatedAt, &m.Replaces)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &m, err
}

func (s *Store) queryMedia(ctx context.Context, q string, args ...any) ([]*Media, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Media
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) Media(ctx context.Context, id int64) (*Media, error) {
	return scanMedia(s.db.QueryRowContext(ctx, `SELECT `+mediaCols+` FROM media WHERE id = ?`, id))
}

// MediaAround returns what is relevant at node n: items owned by n's ancestors
// (inherited), by n itself, and by everything below n.
func (s *Store) MediaAround(ctx context.Context, n *Node) ([]*Media, error) {
	anc := n.AncestorIDs()
	ph := strings.TrimSuffix(strings.Repeat("?,", len(anc)), ",")
	args := []any{}
	for _, id := range anc {
		args = append(args, id)
	}
	args = append(args, n.Path+"%")
	return s.queryMedia(ctx,
		`SELECT `+mediaCols+` FROM media
		 WHERE node_id IN (`+ph+`) OR node_id IN (SELECT id FROM nodes WHERE path LIKE ?)
		 ORDER BY created_at DESC, id DESC`, args...)
}

func (s *Store) MediaByStatus(ctx context.Context, status string) ([]*Media, error) {
	return s.queryMedia(ctx, `SELECT `+mediaCols+` FROM media WHERE status = ? ORDER BY id`, status)
}

// MediaBySHA finds a ready item with this content, to reuse its probe results.
func (s *Store) MediaBySHA(ctx context.Context, sha string) (*Media, error) {
	return scanMedia(s.db.QueryRowContext(ctx,
		`SELECT `+mediaCols+` FROM media WHERE sha256 = ? AND status = 'ready' LIMIT 1`, sha))
}

type NewMedia struct {
	Node       *Node
	Name       string
	Kind       string
	SHA256     string
	Ext        string
	Size       int64
	SourceID   int64
	Recipe     string
	Prep       string
	UploadedBy int64
	Replaces   int64
}

func (s *Store) CreateMedia(ctx context.Context, nm NewMedia) (*Media, error) {
	var source, by, replaces any
	if nm.SourceID != 0 {
		source = nm.SourceID
	}
	if nm.Replaces != 0 {
		replaces = nm.Replaces
	}
	if nm.UploadedBy != 0 {
		by = nm.UploadedBy
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO media (node_id, client_id, name, kind, sha256, ext, size, source_id, recipe, prep, uploaded_by, replaces)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nm.Node.ID, nm.Node.ClientID, strings.TrimSpace(nm.Name), nm.Kind, nm.SHA256, nm.Ext, nm.Size, source, nm.Recipe, nm.Prep, by, replaces)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.Media(ctx, id)
}

// MediaProbe is what processing learns about a file.
type MediaProbe struct {
	SHA256     string
	Ext        string // "" keeps the item's extension
	Size       int64
	Width      int
	Height     int
	DurationMS int64
	VideoCodec string
	AudioCodec string
	FPS        float64
	Bitrate    int64
	Warnings   string
	HasThumb   bool
}

// MarkMediaReady stores what processing found; ErrNotFound if the item was
// deleted meanwhile.
func (s *Store) MarkMediaReady(ctx context.Context, id int64, p MediaProbe) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE media SET status = 'ready', error = '', sha256 = ?, ext = COALESCE(NULLIF(?, ''), ext), size = ?, width = ?, height = ?,
		 duration_ms = ?, video_codec = ?, audio_codec = ?, fps = ?, bitrate = ?, warnings = ?, has_thumb = ?
		 WHERE id = ?`,
		p.SHA256, p.Ext, p.Size, p.Width, p.Height, p.DurationMS, p.VideoCodec, p.AudioCodec, p.FPS, p.Bitrate,
		p.Warnings, p.HasThumb, id)
	if err != nil {
		return err
	}
	s.notify()
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ReplaceMedia gives the file old the content of its new version, made
// ready: the campaigns keep the item and get the new file. The new version's
// own row goes. It returns old as it was, to drop a blob nothing serves any
// more; ErrNotFound when old was deleted meanwhile.
func (s *Store) ReplaceMedia(ctx context.Context, oldID, newID int64) (*Media, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	prev, err := scanMedia(tx.QueryRowContext(ctx, `SELECT `+mediaCols+` FROM media WHERE id = ?`, oldID))
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE media SET (sha256, ext, size, width, height, duration_ms, video_codec, audio_codec, fps, bitrate,
		        status, warnings, error, has_thumb, prep) =
		    (SELECT sha256, ext, size, width, height, duration_ms, video_codec, audio_codec, fps, bitrate,
		            status, warnings, error, has_thumb, prep FROM media WHERE id = ?)
		 WHERE id = ?`, newID, oldID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media WHERE id = ?`, newID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.notify() // the screens fetch the new file
	return prev, nil
}

// MediaUse is a campaign that uses a file: Current when its draft, live or
// waiting version does, else only older versions do.
type MediaUse struct {
	CampaignID int64  `json:"campaign_id"`
	Name       string `json:"name"`
	NodeID     int64  `json:"node_id"`
	Current    bool   `json:"current"`
}

// MediaUsage lists the campaigns that use the file in any version.
func (s *Store) MediaUsage(ctx context.Context, mediaID int64) ([]MediaUse, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.name, c.node_id,
		        MAX(cm.version_id IS NULL OR v.status = 'pending' OR cm.version_id = c.live_version_id)
		 FROM campaign_media cm
		 JOIN campaigns c ON c.id = cm.campaign_id
		 LEFT JOIN campaign_versions v ON v.id = cm.version_id
		 WHERE cm.media_id = ?
		 GROUP BY c.id ORDER BY c.name`, mediaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MediaUse{}
	for rows.Next() {
		var u MediaUse
		if err := rows.Scan(&u.CampaignID, &u.Name, &u.NodeID, &u.Current); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// MediaUseCounts tells for every file in use how many campaigns use it in
// any version; a file missing from it can be deleted.
func (s *Store) MediaUseCounts(ctx context.Context) (map[int64]int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT media_id, COUNT(DISTINCT campaign_id) FROM campaign_media GROUP BY media_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// MediaWithRecipe returns the items of kind whose recipe matches the LIKE pattern.
func (s *Store) MediaWithRecipe(ctx context.Context, kind, like string) ([]*Media, error) {
	return s.queryMedia(ctx, `SELECT `+mediaCols+` FROM media WHERE kind = ? AND recipe LIKE ?`, kind, like)
}

// SetMediaRecipe replaces the recipe of a rendered item (a board being
// edited); the worker then renders it again in place.
func (s *Store) SetMediaRecipe(ctx context.Context, id int64, recipe string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media SET recipe = ? WHERE id = ?`, recipe, id)
	return err
}

func (s *Store) MarkMediaFailed(ctx context.Context, id int64, msg string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media SET status = 'failed', error = ? WHERE id = ?`, msg, id)
	s.notify()
	return err
}

// MoveMedia makes node to the file's owner.
func (s *Store) MoveMedia(ctx context.Context, id int64, to *Node) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media SET node_id = ? WHERE id = ?`, to.ID, id)
	return err
}

func (s *Store) RenameMedia(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrInvalidArg
	}
	_, err := s.db.ExecContext(ctx, `UPDATE media SET name = ? WHERE id = ?`, name, id)
	return err
}

// DeleteMedia removes the row and reports whether its blob is now unused.
func (s *Store) DeleteMedia(ctx context.Context, m *Media) (orphan bool, err error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM media WHERE id = ?`, m.ID); err != nil {
		return false, err
	}
	if m.SHA256 == "" {
		return false, nil
	}
	var n int
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media WHERE sha256 = ?`, m.SHA256).Scan(&n)
	return n == 0, err
}

// BlobInUse reports whether any item still points at the blob.
func (s *Store) BlobInUse(ctx context.Context, sha, ext string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media WHERE sha256 = ? AND ext = ?`, sha, ext).Scan(&n)
	return n > 0, err
}

// MediaFileExists reports whether any item serves this blob, so players can
// only fetch files that are actually in the library.
func (s *Store) MediaFileExists(ctx context.Context, sha, ext string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM media WHERE sha256 = ? AND ext = ? AND status = 'ready'`, sha, ext).Scan(&n)
	return n > 0, err
}
