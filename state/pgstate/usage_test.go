package pgstate_test

import (
	"context"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

func TestMonthlyUsage(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	name := pairName(t)
	p, err := db.Pair(ctx, name, "onedrive://me/", "s3://b")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []pgstate.Usage{{Bytes: 100, Copied: 2, Mode: "full"}, {Bytes: 50, Copied: 1, Deleted: 3, Mode: "delta"}} {
		if err := p.RecordUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	find := func(per []pgstate.UsageTotal) *pgstate.UsageTotal {
		for i := range per {
			if per[i].PairName == name {
				return &per[i]
			}
		}
		return nil
	}
	last, err := db.LastTransfers(ctx)
	if lt := last[p.ID]; err != nil || lt.Bytes != 50 || lt.Copied != 1 || lt.Deleted != 3 {
		t.Fatalf("last transfer = %+v %v", lt, err)
	}
	total, per, err := db.MonthlyUsage(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got := find(per)
	if got == nil || got.Runs != 2 || got.Bytes != 150 || got.Copied != 3 || got.Deleted != 3 || got.PairID == nil || *got.PairID != p.ID {
		t.Fatalf("pair usage = %+v", got)
	}
	if total.Bytes < 150 || total.Runs < 2 {
		t.Fatalf("total = %+v", total)
	}
	// Last month has none of these rows.
	_, per, err = db.MonthlyUsage(ctx, pgstate.MonthStart(time.Now()).AddDate(0, -1, 0))
	if err != nil || find(per) != nil {
		t.Fatalf("previous month: %v %v", per, err)
	}
	// Usage outlives the pair (billing history), keeping its name.
	if err := db.DeletePair(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	_, per, _ = db.MonthlyUsage(ctx, time.Now())
	if got := find(per); got == nil || got.Bytes != 150 || got.PairID != nil {
		t.Fatalf("after delete = %+v", got)
	}
}
