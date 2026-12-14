package pgstate

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Access levels of a user on a connection.
const (
	AccessRead  = "read"  // browse and copy from
	AccessWrite = "write" // also copy into
)

// Access is one user's right on one connection.
type Access struct {
	ConnID   int64  `json:"-"`
	ConnName string `json:"connection"`
	Level    string `json:"level"`
	Root     string `json:"root"` // folder the user is limited to ("" = whole connection)
}

// UserAccess lists a user's connection rights by connection name.
func (db *DB) UserAccess(ctx context.Context, userID int64) ([]Access, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT a.conn_id, c.name, a.level, a.root FROM connection_access a JOIN connections c ON c.id = a.conn_id
		WHERE a.user_id = $1 ORDER BY c.name`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Access, error) {
		var a Access
		return a, r.Scan(&a.ConnID, &a.ConnName, &a.Level, &a.Root)
	})
}

// AccessFor returns a user's right on one connection; ok is false if none.
func (db *DB) AccessFor(ctx context.Context, userID int64, connName string) (a Access, ok bool, err error) {
	err = db.pool.QueryRow(ctx, `
		SELECT a.conn_id, c.name, a.level, a.root FROM connection_access a JOIN connections c ON c.id = a.conn_id
		WHERE a.user_id = $1 AND c.name = $2 AND c.org_id = $3`, userID, connName, OrgOf(ctx)).Scan(&a.ConnID, &a.ConnName, &a.Level, &a.Root)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

// GrantAccess gives a user a right on a connection (kept if one exists).
func (db *DB) GrantAccess(ctx context.Context, userID, connID int64, level string) error {
	_, err := db.pool.Exec(ctx, `INSERT INTO connection_access (user_id, conn_id, level) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, conn_id) DO NOTHING`, userID, connID, level)
	return err
}

// SetUserAccess replaces a user's connection rights. ConnName is resolved;
// an unknown name fails with ErrConnNotFound and nothing changes.
func (db *DB) SetUserAccess(ctx context.Context, userID int64, list []Access) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM connection_access WHERE user_id = $1`, userID); err != nil {
			return err
		}
		for _, a := range list {
			tag, err := tx.Exec(ctx, `
				INSERT INTO connection_access (user_id, conn_id, level, root)
				SELECT $1, id, $3, $4 FROM connections WHERE name = $2 AND org_id = $5`, userID, a.ConnName, a.Level, a.Root, OrgOf(ctx))
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrConnNotFound
			}
		}
		return nil
	})
}
