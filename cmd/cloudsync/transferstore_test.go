package main

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

func TestTransferStore(t *testing.T) {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	ctx := context.Background()
	db, err := pgstate.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := transferStore{db}
	id := "t" + time.Now().Format("150405.000000")
	defer db.Pool().Exec(ctx, "DELETE FROM transfers WHERE id = $1", id) //nolint:errcheck
	st := transfer.Status{ID: id, Request: transfer.Request{SrcConn: "a", DstConn: "b", Org: pgstate.DefaultOrg,
		Items: []transfer.Item{{Path: "x\x00y", Dir: true}}}, By: "u", State: transfer.Copying, Started: time.Now().UTC()}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	find := func(runner string) *transfer.Saved {
		t.Helper()
		got, err := s.Claim(ctx, runner, time.Minute)
		must(err)
		for i := range got {
			if got[i].Status.ID == id {
				return &got[i]
			}
		}
		return nil
	}
	must(s.Create(ctx, "one", st))
	log, err := db.TransferLog(ctx, pgstate.LogQuery{By: "u", Q: "XY"})
	must(err)
	if len(log) != 1 || log[0].ID != id || log[0].Kind != "copy" {
		t.Fatalf("on the record: %+v", log)
	}
	must(s.SetName(ctx, id, "k", transfer.Name{Key: "k (2)"}))
	must(s.SetName(ctx, id, "k", transfer.Name{Key: "k (2)", Done: true}))
	if find("two") != nil {
		t.Fatal("a living transfer was taken")
	}
	st.FilesDone = 3
	if mine, err := s.Save(ctx, "one", st, 42); err != nil || !mine {
		t.Fatal(mine, err)
	}
	must(s.Release(ctx, "one"))
	got := find("two")
	if got == nil || got.Copied != 42 || got.Crashes != 0 || !got.Names["k"].Done || got.Names["k"].Key != "k (2)" ||
		got.Status.FilesDone != 3 || !reflect.DeepEqual(got.Status.Request, st.Request) {
		t.Fatalf("claimed %+v", got)
	}
	if mine, err := s.Save(ctx, "one", st, 42); err != nil || mine {
		t.Fatal("the old runner still holds it", err)
	}
	_, err = db.Pool().Exec(ctx, "UPDATE transfers SET beat = now() - interval '1 hour' WHERE id = $1", id)
	must(err)
	if got = find("three"); got == nil || got.Crashes != 1 {
		t.Fatalf("after a crash: %+v", got)
	}
	now := time.Now().UTC()
	st.State, st.Finished = transfer.Done, &now
	if mine, err := s.Save(ctx, "three", st, 50); err != nil || !mine {
		t.Fatal(mine, err)
	}
	must(s.Release(ctx, "three"))
	if find("four") != nil {
		t.Fatal("a finished transfer was resumed")
	}
	recent, err := s.Recent(ctx, 5)
	must(err)
	if len(recent) == 0 || recent[0].ID != id || recent[0].Request.Org != pgstate.DefaultOrg {
		t.Fatalf("recent = %+v", recent)
	}
}
