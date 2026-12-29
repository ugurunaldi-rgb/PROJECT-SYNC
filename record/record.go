// Package record keeps who moved what and when: copies between clouds,
// uploads, downloads and the runs of syncs. It knows names and sizes, never
// contents.
package record

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// Kinds of entries.
const (
	Copy     = "copy" // from one cloud to another
	Upload   = "upload"
	Download = "download"
	Sync     = "sync"
)

// MaxNames caps the names kept of one sync run (the count is always right).
const MaxNames = 100

// Entry is one line of the record.
type Entry struct {
	Kind string `json:"kind"`
	transfer.Status
	// Shared: the team may see the names until then.
	Shared *time.Time `json:"shared_until,omitempty"`
}

// Add puts st on the record. runner is the process that runs it, "" when it
// is over.
func Add(ctx context.Context, db *pgstate.DB, runner, kind string, st transfer.Status) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	paths := make([]string, len(st.Request.Items))
	for i, it := range st.Request.Items {
		paths[i] = it.Path
	}
	return db.CreateTransfer(ctx, runner, pgstate.Transfer{ID: st.ID, Org: st.Request.Org, By: st.By, Kind: kind, Paths: paths,
		Status: b, Copied: st.BytesDone, Started: st.Started, Finished: st.Finished})
}

// List returns the entries q selects, newest first.
func List(ctx context.Context, db *pgstate.DB, q pgstate.LogQuery) ([]Entry, error) {
	rows, err := db.TransferLog(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, t := range rows {
		if err := json.Unmarshal(t.Status, &out[i].Status); err != nil {
			return nil, err
		}
		out[i].Kind = t.Kind
		out[i].By = t.By // the column follows a change of email, the stored status does not
		if t.Shared != nil && t.Shared.After(time.Now()) {
			out[i].Shared = t.Shared
		}
	}
	return out, nil
}
