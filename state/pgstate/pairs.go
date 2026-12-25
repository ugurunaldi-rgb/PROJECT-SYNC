package pgstate

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ugurunaldi-rgb/project-sync/schedule"
)

// PairConfig is a stored sync pair. URIs and endpoints only, never credentials:
// workers resolve credentials from their own environment.
type PairConfig struct {
	ID                       int64
	Name, Src, Dst           string
	SrcEndpoint, DstEndpoint string
	Delete                   bool
	MaxDelete                int           // -1 = no limit
	Interval                 time.Duration // 0 = manual only (unless Cron)
	Cron                     string        // cron schedule (schedule.Parse); "" = none
	NextRun                  *time.Time    // next cron run (read-only)
	Enabled                  bool
	LastSynced, LastEnqueued *time.Time
	LastStatus, LastError    string
	SrcConn, DstConn         *int64   // stored connections; nil = worker environment
	Mode                     string   // ModeMirror (default) or ModeBisync
	ConflictPolicy           string   // bisync only; "" = last_writer_wins
	CryptConn                *int64   // encryption_key connection; nil = no client-side encryption
	CryptSide                string   // "dst" (encrypt on write) or "src" (decrypt on read)
	Only                     []string // chosen files and folders; empty = all
	Progress                 *int     // percent of the running run; nil = none
	CreatedBy                string   // email address of the user, kept when others change the pair; "" = the server itself
}

// Pair modes.
const (
	ModeMirror = "mirror"
	ModeBisync = "bisync"
)

const pairCols = `id, name, src_uri, dst_uri, src_endpoint, dst_endpoint, delete_missing, max_delete,
	interval_seconds, enabled, last_synced_at, last_enqueued_at, last_status, last_error, src_conn_id, dst_conn_id, mode, conflict_policy, crypt_conn_id, crypt_side, cron, next_run_at, COALESCE(created_by, ''), only_paths, progress`

func scanPair(row pgx.Row) (PairConfig, error) {
	var c PairConfig
	var secs int
	err := row.Scan(&c.ID, &c.Name, &c.Src, &c.Dst, &c.SrcEndpoint, &c.DstEndpoint, &c.Delete, &c.MaxDelete,
		&secs, &c.Enabled, &c.LastSynced, &c.LastEnqueued, &c.LastStatus, &c.LastError, &c.SrcConn, &c.DstConn, &c.Mode, &c.ConflictPolicy, &c.CryptConn, &c.CryptSide, &c.Cron, &c.NextRun, &c.CreatedBy, &c.Only, &c.Progress)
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
		INSERT INTO sync_pairs (name, src_uri, dst_uri, src_endpoint, dst_endpoint, delete_missing, max_delete, interval_seconds, enabled, src_conn_id, dst_conn_id, mode, conflict_policy, crypt_conn_id, crypt_side, org_id, cron, next_run_at, created_by, only_paths)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, COALESCE($20::text[], '{}'))
		ON CONFLICT (org_id, name) DO UPDATE SET src_uri = EXCLUDED.src_uri, dst_uri = EXCLUDED.dst_uri,
			src_endpoint = EXCLUDED.src_endpoint, dst_endpoint = EXCLUDED.dst_endpoint,
			delete_missing = EXCLUDED.delete_missing, max_delete = EXCLUDED.max_delete,
			interval_seconds = EXCLUDED.interval_seconds, enabled = EXCLUDED.enabled,
			src_conn_id = EXCLUDED.src_conn_id, dst_conn_id = EXCLUDED.dst_conn_id,
			mode = EXCLUDED.mode, conflict_policy = EXCLUDED.conflict_policy,
			crypt_conn_id = EXCLUDED.crypt_conn_id, crypt_side = EXCLUDED.crypt_side,
			next_run_at = CASE WHEN sync_pairs.cron = EXCLUDED.cron THEN sync_pairs.next_run_at ELSE EXCLUDED.next_run_at END,
			cron = EXCLUDED.cron, only_paths = EXCLUDED.only_paths
		RETURNING id`,
		c.Name, c.Src, c.Dst, c.SrcEndpoint, c.DstEndpoint, c.Delete, c.MaxDelete, int(c.Interval/time.Second), c.Enabled,
		c.SrcConn, c.DstConn, cmp.Or(c.Mode, ModeMirror), c.ConflictPolicy, c.CryptConn, c.CryptSide, OrgOf(ctx), c.Cron, schedule.Next(c.Cron, time.Now()), c.CreatedBy, c.Only).Scan(&id)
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

// ClaimDue marks every enabled pair that is due (its interval elapsed, or its
// cron time passed) as enqueued now, moves cron pairs to their next run, and
// returns their ids. Concurrent schedulers never claim the same pair.
func (db *DB) ClaimDue(ctx context.Context) ([]int64, error) {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		UPDATE sync_pairs SET last_enqueued_at = now()
		WHERE id IN (
			SELECT id FROM sync_pairs
			WHERE enabled AND (
			  (cron = '' AND interval_seconds > 0
			   AND (last_enqueued_at IS NULL OR last_enqueued_at + make_interval(secs => interval_seconds) <= now()))
			  OR (cron <> '' AND (next_run_at IS NULL OR next_run_at <= now())))
			  -- not for an account whose users are all blocked or disabled
			  AND (org_id = $1 OR EXISTS (SELECT 1 FROM users u WHERE u.org_id = sync_pairs.org_id AND NOT u.disabled AND NOT u.blocked))
			FOR UPDATE SKIP LOCKED)
		RETURNING id, cron`, DefaultOrg)
	if err != nil {
		return nil, err
	}
	type due struct {
		ID   int64
		Cron string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[due])
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(list))
	now := time.Now()
	for _, d := range list {
		if d.Cron != "" {
			next := schedule.Next(d.Cron, now)
			_, bad := schedule.Parse(d.Cron) // a single run, or the last of a dated schedule, is fine
			invalid := next == nil && bad != nil
			if next == nil { // a single run that is now due, or stored by hand: park it instead of retrying every tick
				far := now.AddDate(100, 0, 0)
				next = &far
			}
			if _, err := tx.Exec(ctx, "UPDATE sync_pairs SET next_run_at = $2 WHERE id = $1", d.ID, next); err != nil {
				return nil, err
			}
			if invalid {
				continue
			}
		}
		ids = append(ids, d.ID)
	}
	return ids, tx.Commit(ctx)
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

// SetProgress records how far the running run of a pair is; nil ends it.
func (db *DB) SetProgress(ctx context.Context, id int64, percent *int) error {
	_, err := db.pool.Exec(ctx, "UPDATE sync_pairs SET progress = $2 WHERE id = $1", id, percent)
	return err
}

// DropCursors forgets where a pair's change feeds were, so the next run lists
// everything.
func (db *DB) DropCursors(ctx context.Context, id int64) error {
	_, err := db.pool.Exec(ctx, "DELETE FROM cursors WHERE pair_id = $1", id)
	return err
}
