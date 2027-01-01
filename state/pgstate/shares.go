package pgstate

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Share is an open link to a file or folder that we close at Expires.
type Share struct {
	ID       int64     `json:"id"`
	Org      int64     `json:"-"`
	ConnID   int64     `json:"-"`
	ConnName string    `json:"connection"`
	Path     string    `json:"path"`
	LinkID   string    `json:"-"`
	By       string    `json:"by"`
	Expires  time.Time `json:"expires_at"`
}

const shareCols = `s.id, s.org_id, s.conn_id, c.name, s.path, s.link_id, s.created_by, s.expires_at`

func collectShares(rows pgx.Rows, err error) ([]Share, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (s Share, err error) {
		err = r.Scan(&s.ID, &s.Org, &s.ConnID, &s.ConnName, &s.Path, &s.LinkID, &s.By, &s.Expires)
		return s, err
	})
}

// Shares lists the tenant's open links, the first to end first.
func (db *DB) Shares(ctx context.Context) ([]Share, error) {
	return collectShares(db.pool.Query(ctx, `SELECT `+shareCols+` FROM share_links s JOIN connections c ON c.id = s.conn_id
		WHERE s.org_id = $1 ORDER BY s.expires_at, s.id`, OrgOf(ctx)))
}

// ShareAt finds the open link of one file or folder.
func (db *DB) ShareAt(ctx context.Context, connID int64, path string) (s Share, ok bool, err error) {
	list, err := collectShares(db.pool.Query(ctx, `SELECT `+shareCols+` FROM share_links s JOIN connections c ON c.id = s.conn_id
		WHERE s.conn_id = $1 AND s.path = $2 ORDER BY s.id DESC LIMIT 1`, connID, path))
	if err != nil || len(list) == 0 {
		return s, false, err
	}
	return list[0], true, nil
}

// SaveShare stores an open link; for a link that is stored already only the
// owner and the end change.
func (db *DB) SaveShare(ctx context.Context, s Share) (id int64, err error) {
	err = db.pool.QueryRow(ctx, `INSERT INTO share_links (org_id, conn_id, path, link_id, created_by, expires_at) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (conn_id, link_id) DO UPDATE SET path = EXCLUDED.path, created_by = EXCLUDED.created_by, expires_at = EXCLUDED.expires_at, try_at = now()
		RETURNING id`, OrgOf(ctx), s.ConnID, s.Path, s.LinkID, s.By, s.Expires).Scan(&id)
	return id, err
}

// DeleteShare forgets a link that is closed. A link renewed after s was read stays.
func (db *DB) DeleteShare(ctx context.Context, s Share) error {
	_, err := db.pool.Exec(ctx, "DELETE FROM share_links WHERE id = $1 AND expires_at = $2", s.ID, s.Expires)
	return err
}

// ClaimEndedShares returns links whose time is over, of all tenants, and holds
// them for retry so that no other process closes them meanwhile.
func (db *DB) ClaimEndedShares(ctx context.Context, retry time.Duration) ([]Share, error) {
	return collectShares(db.pool.Query(ctx, `UPDATE share_links s SET try_at = now() + make_interval(secs => $1) FROM connections c
		WHERE c.id = s.conn_id AND s.id IN (SELECT id FROM share_links WHERE expires_at <= now() AND try_at <= now()
			ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED)
		RETURNING `+shareCols, retry.Seconds()))
}

// ErrShareNotFound: no such open link in this tenant.
var ErrShareNotFound = errors.New("no such link")

// LiveShare finds, in all tenants, the open link with this link_id: whoever
// has a link of ours is not signed in. A blocked maker's links stay shut.
func (db *DB) LiveShare(ctx context.Context, linkID string) (Share, error) {
	list, err := collectShares(db.pool.Query(ctx, `SELECT `+shareCols+` FROM share_links s JOIN connections c ON c.id = s.conn_id
		WHERE s.link_id = $1 AND s.expires_at > now()
		AND NOT EXISTS (SELECT 1 FROM users u WHERE u.org_id = s.org_id AND u.email = s.created_by AND (u.blocked OR u.disabled))`, linkID))
	if err == nil && len(list) == 0 {
		err = ErrShareNotFound
	}
	if err != nil {
		return Share{}, err
	}
	return list[0], nil
}

// ShareByID finds one of the tenant's open links.
func (db *DB) ShareByID(ctx context.Context, id int64) (Share, error) {
	list, err := collectShares(db.pool.Query(ctx, `SELECT `+shareCols+` FROM share_links s JOIN connections c ON c.id = s.conn_id
		WHERE s.org_id = $1 AND s.id = $2`, OrgOf(ctx), id))
	if err == nil && len(list) == 0 {
		err = ErrShareNotFound
	}
	if err != nil {
		return Share{}, err
	}
	return list[0], nil
}
