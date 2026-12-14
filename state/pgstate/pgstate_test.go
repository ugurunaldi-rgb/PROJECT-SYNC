package pgstate_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// Needs a Postgres: PGSTATE_TEST_URL=postgres://user:pass@localhost:5432/db (CI sets it).
func open(t *testing.T) *pgstate.DB {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	db, err := pgstate.Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func pairName(t *testing.T) string { return fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano()) }

func TestRecordsAndCursors(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	p, err := db.Pair(ctx, pairName(t), "s3://a", "gs://b")
	if err != nil {
		t.Fatal(err)
	}
	if m, err := p.Load(ctx); err != nil || len(m) != 0 {
		t.Fatalf("empty load = %v, %v", m, err)
	}
	recs := map[string]syncer.Record{"a": {Src: "1", Dst: "x", SrcID: "id-a"}, "b/c": {Src: "2", Dst: "y"}}
	if err := p.Save(ctx, recs); err != nil {
		t.Fatal(err)
	}
	delete(recs, "a")
	recs["b/c"] = syncer.Record{Src: "3", Dst: "z"}
	recs["d"] = syncer.Record{Src: "4", Dst: "w", SrcID: "id-d", SHA256: "abc"}
	if err := p.Save(ctx, recs); err != nil {
		t.Fatal(err)
	}
	// A checkpoint adds without removing.
	if err := p.Checkpoint(ctx, map[string]syncer.Record{"e": {Src: "5", Dst: "v"}}); err != nil {
		t.Fatal(err)
	}
	recs["e"] = syncer.Record{Src: "5", Dst: "v"}
	got, err := p.Load(ctx)
	if err != nil || fmt.Sprint(got) != fmt.Sprint(recs) {
		t.Fatalf("load = %v, want %v (%v)", got, recs, err)
	}
	if tok, _ := p.Cursor(ctx, "src"); tok != "" {
		t.Fatalf("cursor before set = %q", tok)
	}
	for _, tok := range []string{"t1", "t2"} {
		if err := p.SetCursor(ctx, "src", tok); err != nil {
			t.Fatal(err)
		}
	}
	if tok, err := p.Cursor(ctx, "src"); tok != "t2" || err != nil {
		t.Fatalf("cursor = %q, %v", tok, err)
	}
	unlock, ok, err := p.TryLock(ctx)
	if !ok || err != nil {
		t.Fatalf("lock: %v %v", ok, err)
	}
	if _, ok2, _ := p.TryLock(ctx); ok2 {
		t.Fatal("second lock acquired")
	}
	unlock()
	if u, ok3, _ := p.TryLock(ctx); !ok3 {
		t.Fatal("lock not released")
	} else {
		u()
	}
}

// The engine keeps no manifest in the destination when Postgres holds the state.
func TestSyncWithPostgresState(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	p, err := db.Pair(ctx, pairName(t), "mem://src", "mem://dst")
	if err != nil {
		t.Fatal(err)
	}
	src, dst := memory.New(), memory.New()
	for _, k := range []string{"a", "d/b"} {
		if _, err := src.Put(ctx, k, strings.NewReader(k), provider.PutMeta{Size: int64(len(k))}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := syncer.Run(ctx, src, dst, syncer.Options{State: p})
	if err != nil || len(res.Copied) != 2 {
		t.Fatalf("first run: %v %v", res, err)
	}
	if _, err := dst.Stat(ctx, syncer.ManifestKey); err == nil {
		t.Fatal("manifest written to destination")
	}
	res, err = syncer.Run(ctx, src, dst, syncer.Options{State: p})
	if err != nil || len(res.Copied) != 0 || len(res.Plan.Skip) != 2 {
		t.Fatalf("second run copied %v, skipped %v, %v", res.Copied, res.Plan.Skip, err)
	}
}
