package pgstate

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Transfer is a stored drag-and-drop transfer. Status is opaque JSON.
type Transfer struct {
	ID       string
	Org      int64
	Status   []byte
	Copied   int64
	Crashes  int
	Started  time.Time
	Finished *time.Time
	Names    map[string]TransferName
}

// TransferName is the destination name chosen for one file.
type TransferName struct {
	Got  string
	Done bool
}

// transferDays is how long finished transfers stay in the history.
const transferDays = 30

// CreateTransfer adds a transfer run by runner and drops old finished ones.
func (db *DB) CreateTransfer(ctx context.Context, runner string, t Transfer) error {
	if _, err := db.pool.Exec(ctx, "DELETE FROM transfers WHERE finished_at < now() - make_interval(days => $1)", transferDays); err != nil {
		return err
	}
	_, err := db.pool.Exec(ctx, `INSERT INTO transfers (id, org_id, status, runner, beat, started_at)
		VALUES ($1, $2, $3, $4, now(), $5)`, t.ID, t.Org, t.Status, runner, t.Started)
	return err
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

// RecentTransfers returns the latest n finished transfers of all tenants, newest first.
func (db *DB) RecentTransfers(ctx context.Context, n int) ([]Transfer, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, org_id, status, started_at FROM transfers
		WHERE finished_at IS NOT NULL ORDER BY started_at DESC LIMIT $1`, n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (t Transfer, err error) {
		err = r.Scan(&t.ID, &t.Org, &t.Status, &t.Started)
		return t, err
	})
}
