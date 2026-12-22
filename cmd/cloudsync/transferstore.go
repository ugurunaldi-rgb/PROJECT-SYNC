package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// transferStore keeps drag-and-drop transfers in Postgres (transfer.Store).
type transferStore struct{ db *pgstate.DB }

func (s transferStore) Create(ctx context.Context, runner string, st transfer.Status) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.db.CreateTransfer(ctx, runner, pgstate.Transfer{ID: st.ID, Org: st.Request.Org, Status: b, Started: st.Started})
}

func (s transferStore) Save(ctx context.Context, runner string, st transfer.Status, copied int64) (bool, error) {
	b, err := json.Marshal(st)
	if err != nil {
		return false, err
	}
	return s.db.SaveTransfer(ctx, runner, pgstate.Transfer{ID: st.ID, Status: b, Copied: copied, Finished: st.Finished})
}

func (s transferStore) SetName(ctx context.Context, id, want string, n transfer.Name) error {
	return s.db.SetTransferName(ctx, id, want, pgstate.TransferName{Got: n.Key, Done: n.Done})
}

func (s transferStore) Release(ctx context.Context, runner string) error {
	return s.db.ReleaseTransfers(ctx, runner)
}

func (s transferStore) Claim(ctx context.Context, runner string, stale time.Duration) ([]transfer.Saved, error) {
	rows, err := s.db.ClaimTransfers(ctx, runner, stale)
	if err != nil {
		return nil, err
	}
	out := make([]transfer.Saved, 0, len(rows))
	for _, t := range rows {
		st, err := transferStatus(t)
		if err != nil {
			return nil, err
		}
		names := make(map[string]transfer.Name, len(t.Names))
		for want, n := range t.Names {
			names[want] = transfer.Name{Key: n.Got, Done: n.Done}
		}
		out = append(out, transfer.Saved{Status: st, Copied: t.Copied, Names: names, Crashes: t.Crashes})
	}
	return out, nil
}

func (s transferStore) Recent(ctx context.Context, n int) ([]transfer.Status, error) {
	rows, err := s.db.RecentTransfers(ctx, n)
	if err != nil {
		return nil, err
	}
	out := make([]transfer.Status, 0, len(rows))
	for _, t := range rows {
		st, err := transferStatus(t)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

func transferStatus(t pgstate.Transfer) (st transfer.Status, err error) {
	err = json.Unmarshal(t.Status, &st)
	st.Request.Org = t.Org
	return st, err
}
