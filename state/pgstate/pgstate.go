// Package pgstate is the Postgres state store from ADR-0001: sync pairs,
// per-object records and delta cursors. It stores metadata only (ADR-0002).
package pgstate

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

//go:embed schema.sql
var schema string

// migrationLock is a fixed advisory lock key so concurrent workers migrate once.
const migrationLock = 0x5359_4e43 // "SYNC"

type DB struct {
	pool *pgxpool.Pool
	// FreeBytes is the volume each tenant may move per UTC month (fair use).
	// 0 = no limit. DefaultOrg, the server's own tenant, is never limited.
	FreeBytes int64
}

// minConns is the pool size unless the DSN sets pool_max_conns. Each running
// pair holds a connection for its lock and needs more to work with, so pgx's
// default (4 on small servers) would let a few runs block each other for good.
const minConns = 20

// Open connects (postgres://... URL or key=value DSN) and applies the schema.
func Open(ctx context.Context, dsn string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(dsn, "pool_max_conns") {
		cfg.MaxConns = max(cfg.MaxConns, minConns)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	db := &DB{pool: pool}
	if err := db.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return db, nil
}

func (db *DB) Close() { db.pool.Close() }

func (db *DB) migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, schema)
		return err
	})
}

// Pair is one source -> destination sync relationship; it implements syncer.State.
type Pair struct {
	db *DB
	ID int64
}

// Pair returns the pair named name, creating it (and updating its URIs) as needed.
func (db *DB) Pair(ctx context.Context, name, srcURI, dstURI string) (*Pair, error) {
	p := &Pair{db: db}
	err := db.pool.QueryRow(ctx, `
		INSERT INTO sync_pairs (name, src_uri, dst_uri, org_id) VALUES ($1, $2, $3, $4)
		ON CONFLICT (org_id, name) DO UPDATE SET src_uri = EXCLUDED.src_uri, dst_uri = EXCLUDED.dst_uri
		RETURNING id`, name, srcURI, dstURI, OrgOf(ctx)).Scan(&p.ID)
	return p, err
}

func (p *Pair) Load(ctx context.Context) (map[string]syncer.Record, error) {
	rows, err := p.db.pool.Query(ctx, "SELECT path, src_etag, dst_etag, src_id, sha256 FROM objects_state WHERE pair_id = $1", p.ID)
	if err != nil {
		return nil, err
	}
	out := map[string]syncer.Record{}
	var k string
	var r syncer.Record
	_, err = pgx.ForEachRow(rows, []any{&k, &r.Src, &r.Dst, &r.SrcID, &r.SHA256}, func() error {
		out[k] = r
		return nil
	})
	return out, err
}

// Save replaces the pair's records in one transaction: bulk COPY into a temp
// table, then upsert changed rows and drop rows no longer present.
func (p *Pair) Save(ctx context.Context, records map[string]syncer.Record) error {
	return p.write(ctx, records, true)
}

// Checkpoint adds or updates records during a run (nothing is removed), so a
// killed run resumes from here (syncer.Checkpointer).
func (p *Pair) Checkpoint(ctx context.Context, records map[string]syncer.Record) error {
	return p.write(ctx, records, false)
}

func (p *Pair) write(ctx context.Context, records map[string]syncer.Record, replace bool) error {
	return pgx.BeginFunc(ctx, p.db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TEMP TABLE incoming (path text PRIMARY KEY, src_etag text NOT NULL, dst_etag text NOT NULL,
			src_id text NOT NULL, sha256 text NOT NULL) ON COMMIT DROP`); err != nil {
			return err
		}
		rows := make([][]any, 0, len(records))
		for k, r := range records {
			rows = append(rows, []any{k, r.Src, r.Dst, r.SrcID, r.SHA256})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"incoming"}, []string{"path", "src_etag", "dst_etag", "src_id", "sha256"}, pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		qs := []string{
			`INSERT INTO objects_state (pair_id, path, src_etag, dst_etag, src_id, sha256)
			 SELECT $1, path, src_etag, dst_etag, src_id, sha256 FROM incoming
			 ON CONFLICT (pair_id, path) DO UPDATE SET src_etag = EXCLUDED.src_etag, dst_etag = EXCLUDED.dst_etag,
			     src_id = EXCLUDED.src_id, sha256 = EXCLUDED.sha256, updated_at = now()
			 WHERE (objects_state.src_etag, objects_state.dst_etag, objects_state.src_id, objects_state.sha256)
			     IS DISTINCT FROM (EXCLUDED.src_etag, EXCLUDED.dst_etag, EXCLUDED.src_id, EXCLUDED.sha256)`,
		}
		if replace {
			qs = append([]string{`DELETE FROM objects_state o WHERE o.pair_id = $1 AND NOT EXISTS (SELECT 1 FROM incoming i WHERE i.path = o.path)`},
				append(qs, `UPDATE sync_pairs SET last_synced_at = now() WHERE id = $1`)...)
		}
		for _, q := range qs {
			if _, err := tx.Exec(ctx, q, p.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// Cursor returns the stored delta token for side ("src" or "dst"), "" if none.
func (p *Pair) Cursor(ctx context.Context, side string) (string, error) {
	var tok string
	err := p.db.pool.QueryRow(ctx, "SELECT delta_token FROM cursors WHERE pair_id = $1 AND side = $2", p.ID, side).Scan(&tok)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return tok, err
}

func (p *Pair) SetCursor(ctx context.Context, side, token string) error {
	_, err := p.db.pool.Exec(ctx, `
		INSERT INTO cursors (pair_id, side, delta_token) VALUES ($1, $2, $3)
		ON CONFLICT (pair_id, side) DO UPDATE SET delta_token = EXCLUDED.delta_token, updated_at = now()`, p.ID, side, token)
	return err
}

// TryLock takes a session-level advisory lock so only one run per pair executes;
// the returned func releases it. ok is false when another run holds it.
func (p *Pair) TryLock(ctx context.Context) (unlock func(), ok bool, err error) {
	conn, err := p.db.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1, $2)", migrationLock, p.ID).Scan(&ok); err != nil || !ok {
		conn.Release()
		return nil, false, err
	}
	return func() {
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1, $2)", migrationLock, p.ID)
		conn.Release()
	}, true, nil
}

var (
	_ syncer.State   = (*Pair)(nil)
	_ syncer.Cursors = (*Pair)(nil)
)

func (p *Pair) String() string { return fmt.Sprintf("pair#%d", p.ID) }
