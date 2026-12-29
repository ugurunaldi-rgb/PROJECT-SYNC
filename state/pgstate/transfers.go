package pgstate

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// Transfer is a stored transfer: a copy that may still run, or the record of
// one that is over (package record). Status is opaque JSON.
type Transfer struct {
	ID       string
	Org      int64
	By       string   // email address of the user, "" = the server itself
	Kind     string   // see package record; "" = copy
	Paths    []string // what was chosen, for the search
	Status   []byte
	Copied   int64
	Crashes  int
	Started  time.Time
	Finished *time.Time
	Names    map[string]TransferName
	Shared   *time.Time // the team may see its names until then
}

// TransferName is the destination name chosen for one file.
type TransferName struct {
	Got  string
	Done bool
}

// transferDays is how long the record of a transfer is kept. The privacy
// policy (web/src/Privacy.tsx) names this number.
const transferDays = 90

// CreateTransfer adds a transfer run by runner and drops the old ones.
func (db *DB) CreateTransfer(ctx context.Context, runner string, t Transfer) error {
	if _, err := db.pool.Exec(ctx, "DELETE FROM transfers WHERE started_at < now() - make_interval(days => $1) AND finished_at IS NOT NULL", transferDays); err != nil {
		return err
	}
	// Postgres refuses these two in a text; clouds allow them in names.
	names := strings.ReplaceAll(strings.ToValidUTF8(provider.FoldName(strings.Join(t.Paths, "\n")), "\uFFFD"), "\x00", "")
	_, err := db.pool.Exec(ctx, `INSERT INTO transfers (id, org_id, by_email, kind, names, status, copied, runner, beat, started_at, finished_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), $9, $10)`,
		t.ID, t.Org, t.By, cmp.Or(t.Kind, "copy"), names, t.Status, t.Copied, runner, t.Started, t.Finished)
	return err
}

// LogQuery selects from the record of transfers.
type LogQuery struct {
	Org    int64     // one account; 0 = all
	By     string    // one person; "" = everybody
	Q      string    // words that all occur in the names; "" = all
	Ref    string    // start of the number, or part of a cloud's name; "" = all. For the team, who do not search names
	Before time.Time // only older ones; zero = from the latest on
	From   time.Time // none older than this; zero = no lower end
	Limit  int       // 0 = no limit
}

// TransferLog returns the transfers q selects, newest first, running ones too.
func (db *DB) TransferLog(ctx context.Context, q LogQuery) ([]Transfer, error) {
	var before *time.Time
	if !q.Before.IsZero() {
		before = &q.Before
	}
	var from *time.Time
	if !q.From.IsZero() {
		from = &q.From
	}
	rows, err := db.pool.Query(ctx, `SELECT id, org_id, COALESCE(by_email, ''), kind, status, started_at, finished_at, shared_until FROM transfers
		WHERE ($1 = 0 OR org_id = $1) AND ($2 = '' OR by_email = $2) AND ($3::timestamptz IS NULL OR started_at < $3)
		  AND ($7::timestamptz IS NULL OR started_at >= $7)
		  AND status::text NOT LIKE '%"state":"held"%'
		  AND NOT EXISTS (SELECT 1 FROM unnest($4::text[]) word WHERE strpos(names, word) = 0)
		  AND ($6 = '' OR strpos(id, $6) = 1
		    OR strpos(lower(status->'request'->>'source_connection'), $6) > 0
		    OR strpos(lower(status->'request'->>'destination_connection'), $6) > 0)
		ORDER BY started_at DESC LIMIT NULLIF($5, 0)`, q.Org, q.By, before, strings.Fields(provider.FoldName(q.Q)), q.Limit, strings.ToLower(q.Ref), from)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (t Transfer, err error) {
		err = r.Scan(&t.ID, &t.Org, &t.By, &t.Kind, &t.Status, &t.Started, &t.Finished, &t.Shared)
		return t, err
	})
}

// SaveTransfer stores progress and renews runner's hold. mine is false when
// the transfer no longer exists or runs elsewhere.
func (db *DB) SaveTransfer(ctx context.Context, runner string, t Transfer) (mine bool, err error) {
	tag, err := db.pool.Exec(ctx, `UPDATE transfers SET status = $3, copied = $4, finished_at = $5, beat = now()
		WHERE id = $1 AND runner = $2`, t.ID, runner, t.Status, t.Copied, t.Finished)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if t.Finished != nil {
		_, err = db.pool.Exec(ctx, "DELETE FROM transfer_names WHERE transfer_id = $1", t.ID)
	}
	return true, err
}

// SetTransferName records the name chosen for the file wanted at want.
func (db *DB) SetTransferName(ctx context.Context, id, want string, n TransferName) error {
	_, err := db.pool.Exec(ctx, `INSERT INTO transfer_names (transfer_id, want, got, done) VALUES ($1, $2, $3, $4)
		ON CONFLICT (transfer_id, want) DO UPDATE SET got = EXCLUDED.got, done = EXCLUDED.done`, id, want, n.Got, n.Done)
	return err
}

// ShareTransfer lets the team see the names of one transfer of by until then
// (nil takes it back). found is false when by has no such transfer.
func (db *DB) ShareTransfer(ctx context.Context, org int64, by, id string, until *time.Time) (found bool, err error) {
	tag, err := db.pool.Exec(ctx, "UPDATE transfers SET shared_until = $4 WHERE id = $1 AND org_id = $2 AND by_email = $3", id, org, by, until)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// MovedBytes is what an account has copied: since a day, and ever.
func (db *DB) MovedBytes(ctx context.Context, org int64, since time.Time) (month, total int64, err error) {
	err = db.pool.QueryRow(ctx, `SELECT coalesce(sum(bytes_copied) FILTER (WHERE run_at >= $2), 0)::bigint, coalesce(sum(bytes_copied), 0)::bigint
		FROM usage WHERE org_id = $1`, org, since).Scan(&month, &total)
	return month, total, err
}

// Cloud is a connected cloud as the team sees it: never its keys.
type Cloud struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Clouds lists the clouds connected in an account.
func (db *DB) Clouds(ctx context.Context, org int64) ([]Cloud, error) {
	rows, err := db.pool.Query(ctx, "SELECT name, kind FROM connections WHERE org_id = $1 ORDER BY name", org)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Cloud])
}

// Copying reports whether a copy from connection conn is still running.
func (db *DB) Copying(ctx context.Context, conn string) (busy bool, err error) {
	err = db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM transfers WHERE org_id = $1 AND finished_at IS NULL
		AND status->'request'->>'source_connection' = $2)`, OrgOf(ctx), conn).Scan(&busy)
	return busy, err
}

// ReleaseTransfers gives up runner's unfinished transfers (clean shutdown).
func (db *DB) ReleaseTransfers(ctx context.Context, runner string) error {
	_, err := db.pool.Exec(ctx, "UPDATE transfers SET beat = NULL WHERE runner = $1 AND finished_at IS NULL", runner)
	return err
}

// ClaimTransfers hands runner the unfinished transfers that were released or
// whose runner has been silent for stale (which counts as a crash).
func (db *DB) ClaimTransfers(ctx context.Context, runner string, stale time.Duration) ([]Transfer, error) {
	rows, err := db.pool.Query(ctx, `
		UPDATE transfers SET runner = $1, beat = now(), crashes = crashes + CASE WHEN beat IS NULL THEN 0 ELSE 1 END
		WHERE finished_at IS NULL AND (beat IS NULL OR beat < now() - make_interval(secs => $2))
		RETURNING id, org_id, status, copied, crashes, started_at`, runner, stale.Seconds())
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (t Transfer, err error) {
		err = r.Scan(&t.ID, &t.Org, &t.Status, &t.Copied, &t.Crashes, &t.Started)
		return t, err
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Names = map[string]TransferName{}
		rows, err := db.pool.Query(ctx, "SELECT want, got, done FROM transfer_names WHERE transfer_id = $1", out[i].ID)
		if err != nil {
			return nil, err
		}
		var want string
		var n TransferName
		if _, err := pgx.ForEachRow(rows, []any{&want, &n.Got, &n.Done}, func() error {
			out[i].Names[want] = n
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// RecentTransfers returns the latest n finished copies of all tenants, newest first.
func (db *DB) RecentTransfers(ctx context.Context, n int) ([]Transfer, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, org_id, status, started_at FROM transfers
		WHERE finished_at IS NOT NULL AND kind = 'copy' ORDER BY started_at DESC LIMIT $1`, n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (t Transfer, err error) {
		err = r.Scan(&t.ID, &t.Org, &t.Status, &t.Started)
		return t, err
	})
}
