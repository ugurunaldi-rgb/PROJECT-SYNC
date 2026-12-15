package pgstate

import (
	"context"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// Usage is what one sync run transferred. Billing is by BytesCopied.
type Usage struct {
	Bytes, Copied, Deleted int64
	Mode                   string
}

// RecordUsage appends a usage row for this pair.
func (p *Pair) RecordUsage(ctx context.Context, u Usage) error {
	_, err := p.db.pool.Exec(ctx, `
		INSERT INTO usage (pair_id, pair_name, bytes_copied, objects_copied, objects_deleted, mode, org_id)
		SELECT id, name, $2, $3, $4, $5, org_id FROM sync_pairs WHERE id = $1`,
		p.ID, u.Bytes, u.Copied, u.Deleted, u.Mode)
	return err
}

// Meter records what res transferred. Dry runs and runs that moved nothing are
// not recorded. Safe to call with a nil res or after a failed run: whatever was
// copied before the failure was transferred and is billable.
func (p *Pair) Meter(ctx context.Context, res *syncer.Result) error {
	if res == nil || res.DryRun || (len(res.Copied) == 0 && len(res.Deleted) == 0 && res.BytesCopied == 0) {
		return nil
	}
	return p.RecordUsage(ctx, Usage{Bytes: res.BytesCopied, Copied: int64(len(res.Copied)),
		Deleted: int64(len(res.Deleted)), Mode: res.Mode})
}

// UsageTotal is the sum of runs over a period, overall or for one pair.
type UsageTotal struct {
	PairID   *int64 `json:"pair_id,omitempty"`
	PairName string `json:"pair_name,omitempty"`
	Runs     int64  `json:"runs"`
	Bytes    int64  `json:"bytes"`
	Copied   int64  `json:"objects_copied"`
	Deleted  int64  `json:"objects_deleted"`
}

// MonthStart returns the first instant (UTC) of the month containing t.
func MonthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// MonthlyUsage sums usage for the UTC month starting at month, overall and per pair
// (largest first). Rows of deleted pairs are grouped by their last name.
func (db *DB) MonthlyUsage(ctx context.Context, month time.Time) (UsageTotal, []UsageTotal, error) {
	from := MonthStart(month)
	to := from.AddDate(0, 1, 0)
	rows, err := db.pool.Query(ctx, `
		SELECT pair_id, name, count(*), sum(bytes_copied)::bigint, sum(objects_copied)::bigint, sum(objects_deleted)::bigint
		FROM (SELECT pair_id, bytes_copied, objects_copied, objects_deleted,
			CASE WHEN pair_id IS NULL AND pair_name = $4 THEN $5 ELSE pair_name END AS name
			FROM usage WHERE run_at >= $1 AND run_at < $2 AND org_id = $3) u
		GROUP BY pair_id, name ORDER BY sum(bytes_copied) DESC, name`, from, to, OrgOf(ctx), legacyTransferUsageName, TransferUsageName)
	if err != nil {
		return UsageTotal{}, nil, err
	}
	defer rows.Close()
	var total UsageTotal
	per := []UsageTotal{}
	for rows.Next() {
		var u UsageTotal
		if err := rows.Scan(&u.PairID, &u.PairName, &u.Runs, &u.Bytes, &u.Copied, &u.Deleted); err != nil {
			return total, nil, err
		}
		total.Runs += u.Runs
		total.Bytes += u.Bytes
		total.Copied += u.Copied
		total.Deleted += u.Deleted
		per = append(per, u)
	}
	return total, per, rows.Err()
}

// LastTransfer is the latest run of a pair that moved data.
type LastTransfer struct {
	At      time.Time `json:"at"`
	Bytes   int64     `json:"bytes"`
	Copied  int64     `json:"objects_copied"`
	Deleted int64     `json:"objects_deleted"`
}

// LastTransfers returns each pair's latest recorded transfer, by pair id.
func (db *DB) LastTransfers(ctx context.Context) (map[int64]LastTransfer, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT DISTINCT ON (pair_id) pair_id, run_at, bytes_copied, objects_copied, objects_deleted
		FROM usage WHERE pair_id IS NOT NULL ORDER BY pair_id, run_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]LastTransfer{}
	for rows.Next() {
		var id int64
		var t LastTransfer
		if err := rows.Scan(&id, &t.At, &t.Bytes, &t.Copied, &t.Deleted); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

// TransferUsageName is the usage row name of panel drag-and-drop transfers.
const TransferUsageName = "Drag-and-drop transfers"

// legacyTransferUsageName is the name older transfer rows were stored under;
// MonthlyUsage reports them as TransferUsageName.
const legacyTransferUsageName = "S\u00fcr\u00fckle-b\u0131rak aktar\u0131mlar\u0131"

// RecordTransfer meters a one-shot transfer from the panel's file browser
// (no pair: pair_id is NULL, mode "transfer").
func (db *DB) RecordTransfer(ctx context.Context, bytes, files int64) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO usage (pair_id, pair_name, bytes_copied, objects_copied, objects_deleted, mode, org_id)
		VALUES (NULL, $1, $2, $3, 0, 'transfer', $4)`, TransferUsageName, bytes, files, OrgOf(ctx))
	return err
}
