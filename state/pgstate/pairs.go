package pgstate

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PairConfig is a stored sync pair. URIs and endpoints only, never credentials:
// workers resolve credentials from their own environment.
type PairConfig struct {
	ID                       int64
	Name, Src, Dst           string
	SrcEndpoint, DstEndpoint string
	Delete                   bool
	MaxDelete                int           // -1 = no limit
	Interval                 time.Duration // 0 = manual only
	Enabled                  bool
	LastSynced, LastEnqueued *time.Time
	LastStatus, LastError    string
	SrcConn, DstConn         *int64 // stored connections; nil = worker environment
	Mode                     string // ModeMirror (default) or ModeBisync
	ConflictPolicy           string // bisync only; "" = last_writer_wins
	CryptConn                *int64 // encryption_key connection; nil = no client-side encryption
	CryptSide                string // "dst" (encrypt on write) or "src" (decrypt on read)
}

// Pair modes.
const (
	ModeMirror = "mirror"
	ModeBisync = "bisync"
)

const pairCols = `id, name, src_uri, dst_uri, src_endpoint, dst_endpoint, delete_missing, max_delete,
	interval_seconds, enabled, last_synced_at, last_enqueued_at, last_status, last_error, src_conn_id, dst_conn_id, mode, conflict_policy, crypt_conn_id, crypt_side`

func scanPair(row pgx.Row) (PairConfig, error) {
	var c PairConfig
	var secs int
	err := row.Scan(&c.ID, &c.Name, &c.Src, &c.Dst, &c.SrcEndpoint, &c.DstEndpoint, &c.Delete, &c.MaxDelete,
		&secs, &c.Enabled, &c.LastSynced, &c.LastEnqueued, &c.LastStatus, &c.LastError, &c.SrcConn, &c.DstConn, &c.Mode, &c.ConflictPolicy, &c.CryptConn, &c.CryptSide)
	c.Interval = time.Duration(secs) * time.Second
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrPairNotFound
	}
	return c, err
}

// Pool exposes the connection pool (the job queue shares it).
func (db *DB) Pool() *pgxpool.Pool { return db.pool }

// SavePair creates or updates the pair with c.Name and returns its id.
func (db *DB) SavePair(ctx context.Context, c PairConfig) (int64, error) {
	var id int64
	err := db.pool.QueryRow(ctx, `
		INSERT INTO sync_pairs (name, src_uri, dst_uri, src_endpoint, dst_endpoint, delete_missing, max_delete, interval_seconds, enabled, src_conn_id, dst_conn_id, mode, conflict_policy, crypt_conn_id, crypt_side, org_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (org_id, name) DO UPDATE SET src_uri = EXCLUDED.src_uri, dst_uri = EXCLUDED.dst_uri,
			src_endpoint = EXCLUDED.src_endpoint, dst_endpoint = EXCLUDED.dst_endpoint,
			delete_missing = EXCLUDED.delete_missing, max_delete = EXCLUDED.max_delete,
			interval_seconds = EXCLUDED.interval_seconds, enabled = EXCLUDED.enabled,
			src_conn_id = EXCLUDED.src_conn_id, dst_conn_id = EXCLUDED.dst_conn_id,
			mode = EXCLUDED.mode, conflict_policy = EXCLUDED.conflict_policy,
			crypt_conn_id = EXCLUDED.crypt_conn_id, crypt_side = EXCLUDED.crypt_side
		RETURNING id`,
		c.Name, c.Src, c.Dst, c.SrcEndpoint, c.DstEndpoint, c.Delete, c.MaxDelete, int(c.Interval/time.Second), c.Enabled,
		c.SrcConn, c.DstConn, cmp.Or(c.Mode, ModeMirror), c.ConflictPolicy, c.CryptConn, c.CryptSide, OrgOf(ctx)).Scan(&id)
	return id, err
}

func (db *DB) PairConfig(ctx context.Context, id int64) (PairConfig, error) {
	return scanPair(db.pool.QueryRow(ctx, "SELECT "+pairCols+" FROM sync_pairs WHERE id = $1", id))
}

func (db *DB) PairByName(ctx context.Context, name string) (PairConfig, error) {
	return scanPair(db.pool.QueryRow(ctx, "SELECT "+pairCols+" FROM sync_pairs WHERE org_id = $2 AND name = $1", name, OrgOf(ctx)))
}

func (db *DB) Pairs(ctx context.Context) ([]PairConfig, error) {
	rows, err := db.pool.Query(ctx, "SELECT "+pairCols+" FROM sync_pairs WHERE org_id = $1 ORDER BY name", OrgOf(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PairConfig
	for rows.Next() {
		c, err := scanPair(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// OpenPair returns the state handle (records, cursors, lock) for pair id.
func (db *DB) OpenPair(id int64) *Pair { return &Pair{db: db, ID: id} }

// ClaimDue marks every enabled, scheduled pair whose interval has elapsed as
// enqueued now and returns their ids. Concurrent schedulers never claim the same pair.
func (db *DB) ClaimDue(ctx context.Context) ([]int64, error) {
	rows, err := db.pool.Query(ctx, `
		UPDATE sync_pairs SET last_enqueued_at = now()
		WHERE id IN (
			SELECT id FROM sync_pairs
			WHERE enabled AND interval_seconds > 0
			  AND (last_enqueued_at IS NULL OR last_enqueued_at + make_interval(secs => interval_seconds) <= now())
			FOR UPDATE SKIP LOCKED)
		RETURNING id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// SetResult records the outcome of the latest run.
func (p *Pair) SetResult(ctx context.Context, status, errText string) error {
	_, err := p.db.pool.Exec(ctx, "UPDATE sync_pairs SET last_status = $2, last_error = $3 WHERE id = $1", p.ID, status, errText)
	return err
}

// DeletePair removes the pair and, by cascade, its records and cursors.
func (db *DB) DeletePair(ctx context.Context, id int64) error {
	tag, err := db.pool.Exec(ctx, "DELETE FROM sync_pairs WHERE id = $1", id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrPairNotFound
	}
	return err
}

// ErrPairNotFound is returned (wrapped) when a pair does not exist.
var ErrPairNotFound = errors.New("pair not found")
