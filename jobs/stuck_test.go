package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/ugurunaldi-rgb/project-sync/jobs"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/registry"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// abandon makes a job of pair look like its worker was killed during attempt n.
func abandon(t *testing.T, db *pgstate.DB, pairID int64, n int) (jobID int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := jobs.Enqueue(ctx, db, jobs.SyncPairArgs{PairID: pairID}); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool().QueryRow(ctx, `UPDATE river_job SET state = 'running', attempt = $2, attempted_at = now() - interval '1 hour'
		WHERE kind = 'sync_pair' AND (args->>'pair_id')::bigint = $1 AND state = 'available' RETURNING id`, pairID, n).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	return jobID
}

func state(t *testing.T, db *pgstate.DB, jobID int64) (s string, attempt int) {
	t.Helper()
	if err := db.Pool().QueryRow(context.Background(), "SELECT state::text, attempt FROM river_job WHERE id = $1", jobID).Scan(&s, &attempt); err != nil {
		t.Fatal(err)
	}
	return s, attempt
}

func reach(t *testing.T, db *pgstate.DB, jobID int64, want string) {
	t.Helper()
	var s string
	for range 300 {
		if s, _ = state(t, db, jobID); s == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("job %d is %s, want %s", jobID, s, want)
}

func manualPair(t *testing.T, db *pgstate.DB, name string) *pgstate.Pair {
	t.Helper()
	src, dst := dirs(t, "a.txt")
	p, err := db.Pair(context.Background(), name+time.Now().Format("150405.000000"), "file://"+src, "file://"+dst)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Runs whose worker was killed start again; one that somebody still runs is
// left alone, and one that was killed on every attempt ends as failed.
func TestStuckRunsRestart(t *testing.T) {
	db := setup(t)
	ctx := context.Background()
	dead, held, hopeless := manualPair(t, db, "dead"), manualPair(t, db, "held"), manualPair(t, db, "hopeless")
	deadJob, heldJob, hopelessJob := abandon(t, db, dead.ID, 1), abandon(t, db, held.ID, 1), abandon(t, db, hopeless.ID, 10)
	unlock, ok, err := held.TryLock(ctx)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	defer unlock()

	client, err := jobs.NewClient(db, registry.Open, jobs.Config{ScheduleEvery: time.Second, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx) //nolint:errcheck
	reach(t, db, deadJob, "completed")
	reach(t, db, hopelessJob, "discarded")
	if s, _ := state(t, db, heldJob); s != "running" {
		t.Fatalf("a living run was taken over: %s", s)
	}
	if cfg, err := db.PairConfig(ctx, hopeless.ID); err != nil || cfg.LastStatus != "error" {
		t.Fatalf("hopeless pair: %+v, %v", cfg, err)
	}
	_, _ = db.Pool().Exec(ctx, "DELETE FROM river_job WHERE id = $1", heldJob)
}

// hang is a provider whose listing ends only with its context.
type hang struct {
	provider.Provider
	in chan struct{}
}

func (h hang) List(ctx context.Context, _, _ string) (provider.Page, error) {
	select {
	case h.in <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return provider.Page{}, ctx.Err()
}

// A worker that is told to stop hands its run back at once: no attempt is
// used, no failure is recorded or announced.
func TestShutdownHandsRunBack(t *testing.T) {
	db := setup(t)
	pair := manualPair(t, db, "shutdown")
	if _, err := jobs.Enqueue(context.Background(), db, jobs.SyncPairArgs{PairID: pair.ID}); err != nil {
		t.Fatal(err)
	}
	in := make(chan struct{}, 1)
	open := func(ctx context.Context, uri, ep string) (provider.Provider, error) {
		p, err := registry.Open(ctx, uri, ep)
		return hang{p, in}, err
	}
	client, err := jobs.NewClient(db, open, jobs.Config{ScheduleEvery: -1, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	events, cancelSub := client.Subscribe(river.EventKindJobFailed)
	defer cancelSub()
	ctx, stop := context.WithCancel(context.Background())
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-in:
	case <-time.After(20 * time.Second):
		t.Fatal("run did not start")
	}
	stop()
	select {
	case <-client.Stopped():
	case <-time.After(9 * time.Second):
		t.Fatal("worker did not stop in Docker's 10 seconds")
	}
	var jobID int64
	if err := db.Pool().QueryRow(context.Background(), "SELECT id FROM river_job WHERE (args->>'pair_id')::bigint = $1", pair.ID).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	if s, n := state(t, db, jobID); s != "available" || n != 0 {
		t.Fatalf("job is %s after %d attempts", s, n)
	}
	if cfg, err := db.PairConfig(context.Background(), pair.ID); err != nil || cfg.LastStatus != "" {
		t.Fatalf("pair: %+v, %v", cfg, err)
	}
	select {
	case e := <-events:
		if e != nil {
			t.Fatalf("failure event: %+v", e.Job)
		}
	default:
	}
	_, _ = db.Pool().Exec(context.Background(), "DELETE FROM river_job WHERE id = $1", jobID)
}
