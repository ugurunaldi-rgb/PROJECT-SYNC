package pgstate

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// RunRecord is one finished sync attempt of a pair.
type RunRecord struct {
	ID            int64             `json:"id"`
	StartedAt     time.Time         `json:"started_at"`
	FinishedAt    time.Time         `json:"finished_at"`
	Status        string            `json:"status"` // ok | error
	Mode          string            `json:"mode,omitempty"`
	Trigger       string            `json:"trigger,omitempty"` // "", "full", "approved"
	Copied        int64             `json:"objects_copied"`
	Deleted       int64             `json:"objects_deleted"`
	Skipped       int64             `json:"objects_skipped"`
	Bytes         int64             `json:"bytes_copied"`
	Failed        int64             `json:"objects_failed"`
	Error         string            `json:"error,omitempty"`
	FailedObjects map[string]string `json:"failed_objects,omitempty"`
	Conflicts     []syncer.Conflict `json:"conflicts,omitempty"`
}

// MaxFailedObjects caps the per-object errors kept for one run.
const MaxFailedObjects = 50

// NewRunRecord fills a record from a sync result (nil if the run failed before planning).
func NewRunRecord(started time.Time, res *syncer.Result, runErr error) RunRecord {
	r := RunRecord{StartedAt: started, Status: "ok"}
	if runErr != nil {
		r.Status, r.Error = "error", runErr.Error()
	}
	if res == nil {
		return r
	}
	r.Mode, r.Copied, r.Deleted, r.Bytes = res.Mode, int64(len(res.Copied)), int64(len(res.Deleted)), res.BytesCopied
	r.Skipped, r.Failed = int64(len(res.Plan.Skip)), int64(len(res.Errors))
	if !res.DryRun {
		r.Conflicts = res.Plan.Conflicts
	}
	keys := make([]string, 0, len(res.Errors))
	for k := range res.Errors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		if i == MaxFailedObjects {
			break
		}
		if r.FailedObjects == nil {
			r.FailedObjects = map[string]string{}
		}
		r.FailedObjects[k] = res.Errors[k].Error()
	}
	return r
}

// RecordRun appends r to the pair's run history and keeps the newest 500 rows.
func (p *Pair) RecordRun(ctx context.Context, r RunRecord) error {
	failed, _ := json.Marshal(r.FailedObjects)
	if r.FailedObjects == nil {
		failed = []byte("{}")
	}
	conflicts, _ := json.Marshal(r.Conflicts)
	if r.Conflicts == nil {
		conflicts = []byte("[]")
	}
	_, err := p.db.pool.Exec(ctx, `
		INSERT INTO run_log (pair_id, started_at, status, mode, trigger, objects_copied, objects_deleted,
			objects_skipped, bytes_copied, objects_failed, error, failed_objects, conflicts)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		p.ID, r.StartedAt, r.Status, r.Mode, r.Trigger, r.Copied, r.Deleted, r.Skipped, r.Bytes, r.Failed, r.Error, failed, conflicts)
	if err != nil {
		return err
	}
	_, err = p.db.pool.Exec(ctx, `
		DELETE FROM run_log WHERE pair_id = $1 AND id < (
			SELECT min(id) FROM (SELECT id FROM run_log WHERE pair_id = $1 ORDER BY id DESC LIMIT 500) newest)`, p.ID)
	return err
}

// RunHistory returns the pair's latest runs, newest first.
func (db *DB) RunHistory(ctx context.Context, pairID int64, limit int) ([]RunRecord, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT id, started_at, finished_at, status, mode, trigger, objects_copied, objects_deleted, objects_skipped,
		       bytes_copied, objects_failed, error, failed_objects, conflicts
		FROM run_log WHERE pair_id = $1 ORDER BY id DESC LIMIT $2`, pairID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunRecord{}
	for rows.Next() {
		var r RunRecord
		var failed, conflicts []byte
		if err := rows.Scan(&r.ID, &r.StartedAt, &r.FinishedAt, &r.Status, &r.Mode, &r.Trigger, &r.Copied, &r.Deleted,
			&r.Skipped, &r.Bytes, &r.Failed, &r.Error, &failed, &conflicts); err != nil {
			return nil, err
		}
		if len(failed) > 2 {
			_ = json.Unmarshal(failed, &r.FailedObjects)
		}
		if len(conflicts) > 2 {
			_ = json.Unmarshal(conflicts, &r.Conflicts)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
