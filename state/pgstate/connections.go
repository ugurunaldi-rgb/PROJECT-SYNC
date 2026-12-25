package pgstate

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Connection is a stored cloud credential. Sealed is ciphertext; this package
// never sees plaintext secrets.
type Connection struct {
	ID        int64
	Name      string
	Kind      string
	Meta      map[string]string
	Sealed    string
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
	// Health is "" (never checked), "ok", "reauth" (sign in again) or "error".
	Health      string
	HealthError string
	HealthAt    *time.Time
	OrgID       int64
}

var (
	ErrConnNotFound = errors.New("connection not found")
	ErrConnExists   = errors.New("a connection with this name exists")
	ErrConnInUse    = errors.New("connection is used by a pair")
)

const connCols = "id, name, kind, meta, sealed, created_by, created_at, updated_at, health, health_error, health_at, org_id"

func scanConn(row pgx.Row) (Connection, error) {
	var c Connection
	err := row.Scan(&c.ID, &c.Name, &c.Kind, &c.Meta, &c.Sealed, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt,
		&c.Health, &c.HealthError, &c.HealthAt, &c.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrConnNotFound
	}
	return c, err
}

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// CreateConnection stores a new connection and returns its id.
func (db *DB) CreateConnection(ctx context.Context, c Connection) (int64, error) {
	if c.Meta == nil {
		c.Meta = map[string]string{}
	}
	var id int64
	err := db.pool.QueryRow(ctx, `INSERT INTO connections (name, kind, meta, sealed, created_by, org_id)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, c.Name, c.Kind, c.Meta, c.Sealed, c.CreatedBy, OrgOf(ctx)).Scan(&id)
	if pgCode(err) == "23505" {
		return 0, ErrConnExists
	}
	return id, err
}

// UpdateConnectionSecret replaces the sealed secret (e.g. a rotated refresh token).
func (db *DB) UpdateConnectionSecret(ctx context.Context, id int64, sealed string) error {
	tag, err := db.pool.Exec(ctx, "UPDATE connections SET sealed = $2, updated_at = now() WHERE id = $1", id, sealed)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrConnNotFound
	}
	return err
}

// RotateConnectionSecret gives fn the stored secret with the row locked, so
// that only one caller at a time renews a sign-in, and stores what fn returns
// ("" keeps what is there).
func (db *DB) RotateConnectionSecret(ctx context.Context, id int64, fn func(sealed string) (string, error)) error {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var sealed string
	if err := tx.QueryRow(ctx, "SELECT sealed FROM connections WHERE id = $1 FOR UPDATE", id).Scan(&sealed); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConnNotFound
		}
		return err
	}
	next, err := fn(sealed)
	if err != nil || next == "" {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE connections SET sealed = $2, updated_at = now() WHERE id = $1", id, next); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetConnectionHealth records the outcome of the latest use or check of a connection.
func (db *DB) SetConnectionHealth(ctx context.Context, id int64, health, errText string) error {
	_, err := db.pool.Exec(ctx, "UPDATE connections SET health = $2, health_error = $3, health_at = now() WHERE id = $1",
		id, health, errText)
	return err
}

// ReplaceConnection stores fresh credentials for an existing connection (a new
// sign-in) and marks it healthy. Pairs keep using it under the same id.
func (db *DB) ReplaceConnection(ctx context.Context, id int64, meta map[string]string, sealed string) error {
	if meta == nil {
		meta = map[string]string{}
	}
	tag, err := db.pool.Exec(ctx, `UPDATE connections SET meta = $2, sealed = $3, updated_at = now(),
		health = 'ok', health_error = '', health_at = now() WHERE id = $1`, id, meta, sealed)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrConnNotFound
	}
	return err
}

func (db *DB) Connection(ctx context.Context, id int64) (Connection, error) {
	return scanConn(db.pool.QueryRow(ctx, "SELECT "+connCols+" FROM connections WHERE id = $1", id))
}

func (db *DB) ConnectionByName(ctx context.Context, name string) (Connection, error) {
	return scanConn(db.pool.QueryRow(ctx, "SELECT "+connCols+" FROM connections WHERE org_id = $2 AND name = $1", name, OrgOf(ctx)))
}

func (db *DB) Connections(ctx context.Context) ([]Connection, error) {
	rows, err := db.pool.Query(ctx, "SELECT "+connCols+" FROM connections WHERE org_id = $1 ORDER BY name", OrgOf(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		c, err := scanConn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ConnectionInUse reports whether a pair uses the connection.
func (db *DB) ConnectionInUse(ctx context.Context, id int64) (used bool, err error) {
	err = db.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM sync_pairs WHERE $1 IN (src_conn_id, dst_conn_id, crypt_conn_id))", id).Scan(&used)
	return used, err
}

// DeleteConnection removes a connection; it fails with ErrConnInUse while a pair uses it.
func (db *DB) DeleteConnection(ctx context.Context, id int64) error {
	tag, err := db.pool.Exec(ctx, "DELETE FROM connections WHERE id = $1", id)
	switch {
	case pgCode(err) == "23503":
		return ErrConnInUse
	case err == nil && tag.RowsAffected() == 0:
		return ErrConnNotFound
	}
	return err
}

// OAuthState is a pending sign-in. Verifier is sealed by the caller.
type OAuthState struct {
	ConnName, Kind, Verifier, Actor string
	Meta                            map[string]string
	Org                             int64 // tenant that started the sign-in (set on Take)
}

// PutOAuthState stores a pending sign-in under the hash of its state value.
func (db *DB) PutOAuthState(ctx context.Context, stateHash string, s OAuthState, ttl time.Duration) error {
	if s.Meta == nil {
		s.Meta = map[string]string{}
	}
	_, err := db.pool.Exec(ctx, `DELETE FROM oauth_states WHERE expires_at < now()`)
	if err != nil {
		return err
	}
	_, err = db.pool.Exec(ctx, `INSERT INTO oauth_states (state_hash, conn_name, kind, meta, verifier, actor, expires_at, org_id)
		VALUES ($1, $2, $3, $4, $5, $6, now() + make_interval(secs => $7), $8)`,
		stateHash, s.ConnName, s.Kind, s.Meta, s.Verifier, s.Actor, ttl.Seconds(), OrgOf(ctx))
	return err
}

// TakeOAuthState consumes a pending sign-in: it works once and only before it expires.
func (db *DB) TakeOAuthState(ctx context.Context, stateHash string) (OAuthState, error) {
	var s OAuthState
	err := db.pool.QueryRow(ctx, `DELETE FROM oauth_states WHERE state_hash = $1 AND expires_at > now()
		RETURNING conn_name, kind, meta, verifier, actor, org_id`, stateHash).Scan(&s.ConnName, &s.Kind, &s.Meta, &s.Verifier, &s.Actor, &s.Org)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, errors.New("sign-in expired or already used")
	}
	return s, err
}
