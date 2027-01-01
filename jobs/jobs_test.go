package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ugurunaldi-rgb/project-sync/provider/crypt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/ugurunaldi-rgb/project-sync/jobs"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/registry"
	"github.com/ugurunaldi-rgb/project-sync/record"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

func setup(t *testing.T) *pgstate.DB {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	ctx := context.Background()
	db, err := pgstate.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := jobs.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	return db
}

func dirs(t *testing.T, files ...string) (string, string) {
	src, dst := t.TempDir(), t.TempDir()
	for _, f := range files {
		p := filepath.Join(src, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return src, dst
}

func pairOf(e *river.Event) int64 {
	var a jobs.SyncPairArgs
	_ = json.Unmarshal(e.Job.EncodedArgs, &a)
	return a.PairID
}

func wait(t *testing.T, events <-chan *river.Event, n int) []*river.Event {
	var got []*river.Event
	timeout := time.After(30 * time.Second)
	for len(got) < n {
		select {
		case e := <-events:
			if e.Job.Kind == (jobs.SyncPairArgs{}).Kind() {
				got = append(got, e)
			}
		case <-timeout:
			t.Fatalf("timed out after %d/%d sync jobs", len(got), n)
		}
	}
	return got
}

// Two pairs scheduled together run on two workers; results land in the state DB.
func TestScheduledPairsRun(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	var ids []int64
	var dsts []string
	for i := range 2 {
		src, dst := dirs(t, "a.txt", fmt.Sprintf("d%d/b.txt", i))
		id, err := db.SavePair(ctx, pgstate.PairConfig{Name: fmt.Sprintf("%s-%d-%d", t.Name(), time.Now().UnixNano(), i),
			Src: src, Dst: dst, MaxDelete: -1, Interval: time.Hour, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		ids, dsts = append(ids, id), append(dsts, dst)
	}
	client, err := jobs.NewClient(db, registry.Open, jobs.Config{Workers: 2, ScheduleEvery: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)

	// Other tests' pairs may be due too; wait until both of ours completed.
	done := map[int64]bool{}
	for len(done) < 2 {
		for _, e := range wait(t, events, 1) {
			for _, id := range ids {
				if pairOf(e) == id {
					if e.Kind != river.EventKindJobCompleted {
						t.Fatalf("pair %d failed: %v", id, e.Job.Errors)
					}
					done[id] = true
				}
			}
		}
	}
	for i, id := range ids {
		cfg, err := db.PairConfig(ctx, id)
		if err != nil || cfg.LastStatus != "ok" || cfg.LastEnqueued == nil {
			t.Fatalf("pair %d: %+v %v", id, cfg, err)
		}
		if b, err := os.ReadFile(filepath.Join(dsts[i], fmt.Sprintf("d%d/b.txt", i))); err != nil || string(b) != fmt.Sprintf("d%d/b.txt", i) {
			t.Fatalf("pair %d not synced: %q %v", id, b, err)
		}
	}
	// Each run is metered for billing.
	_, per, err := db.MonthlyUsage(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	metered := 0
	for _, u := range per {
		if u.PairID != nil && (*u.PairID == ids[0] || *u.PairID == ids[1]) && u.Runs == 1 && u.Copied == 2 && u.Bytes > 0 {
			metered++
		}
	}
	if metered != 2 {
		t.Fatalf("usage not metered: %+v", per)
	}
	// Interval of an hour: claiming again finds neither pair due.
	due, err := db.ClaimDue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range due {
		if d == ids[0] || d == ids[1] {
			t.Fatalf("pair %d claimed twice within its interval", d)
		}
	}
}

func TestEnqueueIsUniquePerPair(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	src, dst := dirs(t, "x")
	id, err := db.SavePair(ctx, pgstate.PairConfig{Name: fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano()),
		Src: src, Dst: dst, MaxDelete: -1, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if dup, err := jobs.Enqueue(ctx, db, jobs.SyncPairArgs{PairID: id}); err != nil || dup {
		t.Fatalf("first enqueue: dup=%v %v", dup, err)
	}
	if dup, err := jobs.Enqueue(ctx, db, jobs.SyncPairArgs{PairID: id, Full: true}); err != nil || !dup {
		t.Fatalf("second enqueue should be a duplicate: dup=%v %v", dup, err)
	}
	// A run waiting out a retry backoff is started now by another enqueue.
	if _, err := db.Pool().Exec(ctx, `UPDATE river_job SET state = 'retryable', attempt = 3, max_attempts = 3,
		scheduled_at = now() + interval '1 hour' WHERE kind = 'sync_pair' AND (args->>'pair_id')::bigint = $1`, id); err != nil {
		t.Fatal(err)
	}
	if dup, err := jobs.Enqueue(ctx, db, jobs.SyncPairArgs{PairID: id}); err != nil || dup {
		t.Fatalf("enqueue over a retry wait: dup=%v %v", dup, err)
	}
	var state string
	var due bool
	if err := db.Pool().QueryRow(ctx, `SELECT state, scheduled_at <= now() FROM river_job
		WHERE kind = 'sync_pair' AND (args->>'pair_id')::bigint = $1`, id).Scan(&state, &due); err != nil || state != "available" || !due {
		t.Fatalf("job after run-now: %s due=%v %v", state, due, err)
	}
	client, err := jobs.NewClient(db, registry.Open, jobs.Config{Workers: 1, ScheduleEvery: -1})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	for {
		e := wait(t, events, 1)[0]
		if pairOf(e) == id {
			if e.Kind != river.EventKindJobCompleted {
				t.Fatalf("failed: %v", e.Job.Errors)
			}
			break
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "x")); err != nil {
		t.Fatal(err)
	}
}

// Processes started together (API + workers) must not race on River's schema.
func TestConcurrentMigrate(t *testing.T) {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	ctx := context.Background()
	admin, err := pgstate.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("mig_%d", time.Now().UnixNano())
	if _, err := admin.Pool().Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Pool().Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") //nolint:errcheck
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	errs := make(chan error, 4)
	for range 4 {
		go func() {
			db, err := pgstate.Open(ctx, dsn+sep+"search_path="+schema)
			if err == nil {
				defer db.Close()
				err = jobs.Migrate(ctx, db)
			}
			errs <- err
		}()
	}
	for range 4 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func TestPairWithStoredConnection(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	src, dst := dirs(t, "x")
	name := fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano())
	connID, err := db.CreateConnection(ctx, pgstate.Connection{Name: name, Kind: "s3_keys", Sealed: "sealed"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.SavePair(ctx, pgstate.PairConfig{Name: name, Src: src, Dst: dst, MaxDelete: -1, Enabled: true, DstConn: &connID})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteConnection(ctx, connID); err != pgstate.ErrConnInUse {
		t.Fatalf("deleting a connection in use: %v", err)
	}
	var mu sync.Mutex
	var opened []string
	openConn := func(ctx context.Context, conn int64, uri, endpoint string) (provider.Provider, error) {
		mu.Lock()
		opened = append(opened, fmt.Sprintf("%d %s", conn, uri))
		mu.Unlock()
		return registry.Open(ctx, uri, endpoint)
	}
	client, err := jobs.NewClient(db, registry.Open, jobs.Config{Workers: 1, ScheduleEvery: -1, OpenConn: openConn})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	if _, err := jobs.Enqueue(ctx, db, jobs.SyncPairArgs{PairID: id}); err != nil {
		t.Fatal(err)
	}
	for {
		e := wait(t, events, 1)[0]
		if pairOf(e) == id {
			if e.Kind != river.EventKindJobCompleted {
				t.Fatalf("failed: %v", e.Job.Errors)
			}
			break
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(opened) != 1 || opened[0] != fmt.Sprintf("%d %s", connID, dst) {
		t.Fatalf("opened with connection: %v", opened)
	}
	if _, err := os.Stat(filepath.Join(dst, "x")); err != nil {
		t.Fatal(err)
	}
	if err := db.DeletePair(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteConnection(ctx, connID); err != nil {
		t.Fatalf("delete after pair is gone: %v", err)
	}
}

// What a sync copied is on the record of whoever made it, with the names.
func TestRunsAreOnRecord(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	name := fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano())
	connID, err := db.CreateConnection(ctx, pgstate.Connection{Name: name, Kind: "webdav_login", Sealed: "sealed"})
	if err != nil {
		t.Fatal(err)
	}
	src, dst := dirs(t, "Fatura.pdf", "a/b.txt")
	id, err := db.SavePair(ctx, pgstate.PairConfig{Name: name, Src: src, Dst: "webdav://root/yedek", MaxDelete: -1, Enabled: true, DstConn: &connID, CreatedBy: name})
	if err != nil {
		t.Fatal(err)
	}
	openConn := func(ctx context.Context, _ int64, _, _ string) (provider.Provider, error) {
		return registry.Open(ctx, dst, "")
	}
	client, err := jobs.NewClient(db, registry.Open, jobs.Config{Workers: 1, ScheduleEvery: -1, OpenConn: openConn})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	run := func() {
		t.Helper()
		if _, err := jobs.Enqueue(ctx, db, jobs.SyncPairArgs{PairID: id}); err != nil {
			t.Fatal(err)
		}
		for {
			if e := wait(t, events, 1)[0]; pairOf(e) == id {
				if e.Kind != river.EventKindJobCompleted {
					t.Fatalf("failed: %v", e.Job.Errors)
				}
				return
			}
		}
	}
	run()
	run() // nothing new: no line of its own
	log, err := record.List(ctx, db, pgstate.LogQuery{By: name})
	if err != nil || len(log) != 1 {
		t.Fatalf("record: %+v %v", log, err)
	}
	e, paths := log[0], []string{}
	for _, it := range log[0].Request.Items {
		paths = append(paths, it.Path)
	}
	slices.Sort(paths)
	if e.Kind != record.Sync || e.State != transfer.Done || e.FilesDone != 2 || e.Request.DstConn != name || e.Request.DstPath != "yedek" ||
		!slices.Equal(paths, []string{src + "/Fatura.pdf", src + "/a/b.txt"}) {
		t.Fatalf("record: %+v, files %v", e, paths)
	}
	if log, err := record.List(ctx, db, pgstate.LogQuery{By: name, Q: "fatura"}); err != nil || len(log) != 1 {
		t.Fatalf("search: %+v %v", log, err)
	}
}

type chanNotifier chan jobs.Event

func (c chanNotifier) Notify(_ context.Context, e jobs.Event) error { c <- e; return nil }

// A failing pair announces run_failed once (not on every retry), then
// run_recovered when a retry succeeds.
func TestNotifyOnStatusChange(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	src, dst := dirs(t, "a.txt")
	var broken atomic.Bool
	broken.Store(true)
	open := func(ctx context.Context, uri, endpoint string) (provider.Provider, error) {
		if broken.Load() && uri == src {
			return nil, errors.New("source offline")
		}
		return registry.Open(ctx, uri, endpoint)
	}
	id, err := db.SavePair(ctx, pgstate.PairConfig{Name: fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano()),
		Src: src, Dst: dst, MaxDelete: -1, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	notes := make(chanNotifier, 10)
	client, err := jobs.NewClient(db, open, jobs.Config{Workers: 1, ScheduleEvery: -1, Notify: notes})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	if _, err := client.Insert(ctx, jobs.SyncPairArgs{PairID: id}, nil); err != nil {
		t.Fatal(err)
	}
	next := func() jobs.Event {
		select {
		case e := <-notes:
			return e
		case <-time.After(30 * time.Second):
			t.Fatal("no notification")
		}
		return jobs.Event{}
	}
	if e := next(); e.Event != "run_failed" || e.PairID != id || e.Error == "" {
		t.Fatalf("first event %+v", e)
	}
	broken.Store(false) // the retry now succeeds
	if e := next(); e.Event != "run_recovered" || e.PairID != id {
		t.Fatalf("second event %+v", e)
	}
	// Both attempts are in the run history, newest first.
	h, err := db.RunHistory(ctx, id, 10)
	if err != nil || len(h) != 2 || h[0].Status != "ok" || h[0].Copied != 1 || h[0].Bytes == 0 ||
		h[1].Status != "error" || !strings.Contains(h[1].Error, "source offline") {
		t.Fatalf("history = %+v, %v", h, err)
	}
}

// A bisync pair copies both ways; a key edited on both sides is a conflict:
// resolved, kept under .conflict/, recorded in history and announced.
func TestBisyncPair(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	a, b := dirs(t, "from-a.txt")
	if err := os.WriteFile(filepath.Join(b, "from-b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := db.SavePair(ctx, pgstate.PairConfig{Name: fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano()),
		Src: a, Dst: b, MaxDelete: -1, Enabled: true, Mode: pgstate.ModeBisync})
	if err != nil {
		t.Fatal(err)
	}
	notes := make(chanNotifier, 10)
	client, err := jobs.NewClient(db, registry.Open, jobs.Config{Workers: 1, ScheduleEvery: -1, Notify: notes})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	runOnce := func() {
		if _, err := client.Insert(ctx, jobs.SyncPairArgs{PairID: id}, nil); err != nil {
			t.Fatal(err)
		}
		for {
			if e := wait(t, events, 1)[0]; pairOf(e) == id {
				if e.Kind != river.EventKindJobCompleted {
					t.Fatalf("run failed: %v", e.Job.Errors)
				}
				return
			}
		}
	}
	runOnce()
	for _, f := range []string{filepath.Join(a, "from-b.txt"), filepath.Join(b, "from-a.txt")} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("not copied: %v", err)
		}
	}
	_ = os.WriteFile(filepath.Join(a, "from-a.txt"), []byte("edit on a"), 0o644)
	time.Sleep(20 * time.Millisecond)
	_ = os.WriteFile(filepath.Join(b, "from-a.txt"), []byte("edit on b"), 0o644)
	runOnce()
	if got, _ := os.ReadFile(filepath.Join(a, "from-a.txt")); string(got) != "edit on b" {
		t.Fatalf("winner not applied: %q", got)
	}
	select {
	case e := <-notes:
		if e.Event != "conflict" || !strings.Contains(e.Error, "from-a.txt") {
			t.Fatalf("event %+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no conflict notification")
	}
	h, err := db.RunHistory(ctx, id, 1)
	if err != nil || len(h) != 1 || len(h[0].Conflicts) != 1 || h[0].Conflicts[0].Winner != "destination" {
		t.Fatalf("history %+v %v", h, err)
	}
}

// A pair with client-side encryption writes ciphertext to the destination; a
// restore pair (encrypted source) gives the original content back.
func TestEncryptedBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	cid, err := db.CreateConnection(ctx, pgstate.Connection{Name: fmt.Sprintf("key-%d", time.Now().UnixNano()), Kind: "encryption_key", Sealed: "x"})
	if err != nil {
		t.Fatal(err)
	}
	k := []byte(strings.Repeat("k", 32))
	src, vault := dirs(t, "doc.txt")
	restored := t.TempDir()
	stamp := time.Now().UnixNano()
	backup, err := db.SavePair(ctx, pgstate.PairConfig{Name: fmt.Sprintf("enc-%d", stamp), Src: src, Dst: vault, MaxDelete: -1,
		Enabled: true, CryptConn: &cid, CryptSide: "dst"})
	if err != nil {
		t.Fatal(err)
	}
	restore, err := db.SavePair(ctx, pgstate.PairConfig{Name: fmt.Sprintf("dec-%d", stamp), Src: vault, Dst: restored, MaxDelete: -1,
		Enabled: true, CryptConn: &cid, CryptSide: "src"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewClient(db, registry.Open, jobs.Config{Workers: 1, ScheduleEvery: -1,
		Key: func(context.Context, int64) (crypt.Key, error) { return crypt.Key{Local: k}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	for _, id := range []int64{backup, restore} {
		if _, err := client.Insert(ctx, jobs.SyncPairArgs{PairID: id}, nil); err != nil {
			t.Fatal(err)
		}
		for {
			if e := wait(t, events, 1)[0]; pairOf(e) == id {
				if e.Kind != river.EventKindJobCompleted {
					t.Fatalf("pair %d failed: %v", id, e.Job.Errors)
				}
				break
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(vault, "doc.txt"))
	if err != nil || strings.Contains(string(raw), "doc.txt") {
		t.Fatalf("destination not encrypted: %q %v", raw, err)
	}
	if got, err := os.ReadFile(filepath.Join(restored, "doc.txt")); err != nil || string(got) != "doc.txt" {
		t.Fatalf("restore = %q %v", got, err)
	}
}

// A tenant's syncs stop at its monthly volume and do not retry.
func TestPairStopsAtFairUse(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	db.FreeBytes = 9
	var org int64
	if err := db.Pool().QueryRow(ctx, `INSERT INTO orgs (name) VALUES ('fair use') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	src, dst := dirs(t, "a.txt", "b.txt") // 5 bytes each
	id, err := db.SavePair(pgstate.WithOrg(ctx, org), pgstate.PairConfig{Name: "fair", Src: src, Dst: dst, MaxDelete: -1, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewClient(db, registry.Open, jobs.Config{Workers: 1, ScheduleEvery: -1})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed, river.EventKindJobCancelled)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	for run, want := range []int{1, 1} { // the second run has 4 bytes left: nothing fits
		if _, err := client.Insert(ctx, jobs.SyncPairArgs{PairID: id}, nil); err != nil {
			t.Fatal(err)
		}
		for {
			if e := wait(t, events, 1)[0]; pairOf(e) == id {
				if e.Kind != river.EventKindJobCancelled {
					t.Fatalf("run %d: %s %v", run, e.Kind, e.Job.Errors)
				}
				break
			}
		}
		files, _ := filepath.Glob(filepath.Join(dst, "*.txt"))
		if len(files) != want {
			t.Fatalf("run %d copied %v", run, files)
		}
		if p, err := db.PairConfig(ctx, id); err != nil || p.LastStatus != "error" || !strings.Contains(p.LastError, "monthly limit reached") {
			t.Fatalf("run %d: %+v %v", run, p, err)
		}
	}
}

// fullCloud takes no more files, the way Dropbox says it.
type fullCloud struct{ provider.Provider }

func (fullCloud) Put(context.Context, string, io.Reader, provider.PutMeta) (provider.Object, error) {
	return provider.Object{}, fmt.Errorf("%w: dropbox 409: path/insufficient_space/", provider.ErrFatal)
}

// A full destination is said in our words and the run is not tried again.
func TestFullCloudIsNotRetried(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	src, dst := dirs(t, "a.txt", "b.txt")
	id, err := db.SavePair(ctx, pgstate.PairConfig{Name: "full", Src: src, Dst: dst, MaxDelete: -1, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	open := func(ctx context.Context, uri, endpoint string) (provider.Provider, error) {
		p, err := registry.Open(ctx, uri, endpoint)
		if err == nil && uri == dst {
			p = fullCloud{p}
		}
		return p, err
	}
	client, err := jobs.NewClient(db, open, jobs.Config{Workers: 1, ScheduleEvery: -1})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed, river.EventKindJobCancelled)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(ctx)
	if _, err := client.Insert(ctx, jobs.SyncPairArgs{PairID: id}, nil); err != nil {
		t.Fatal(err)
	}
	for {
		if e := wait(t, events, 1)[0]; pairOf(e) == id {
			if e.Kind != river.EventKindJobCancelled {
				t.Fatalf("%s %v", e.Kind, e.Job.Errors)
			}
			break
		}
	}
	if p, err := db.PairConfig(ctx, id); err != nil || p.LastError != "there is not enough space in this cloud" {
		t.Fatalf("%q %v", p.LastError, err)
	}
}

// A customer's failing pair must not reach the operator's webhook.
func TestNoNotificationForCustomers(t *testing.T) {
	ctx := context.Background()
	db := setup(t)
	var org int64
	if err := db.Pool().QueryRow(ctx, `INSERT INTO orgs (name) VALUES ('customer') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	src, dst := dirs(t, "a.txt")
	id, err := db.SavePair(pgstate.WithOrg(ctx, org), pgstate.PairConfig{Name: "secret", Src: src, Dst: dst, MaxDelete: -1, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	open := func(context.Context, string, string) (provider.Provider, error) {
		return nil, errors.New("source offline")
	}
	notes := make(chanNotifier, 10)
	client, err := jobs.NewClient(db, open, jobs.Config{Workers: 1, ScheduleEvery: -1, Notify: notes})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Insert(ctx, jobs.SyncPairArgs{PairID: id}, nil); err != nil {
		t.Fatal(err)
	}
	for wait := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		h, err := db.RunHistory(ctx, id, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(h) == 1 {
			break
		}
		if time.Now().After(wait) {
			t.Fatal("the pair did not run")
		}
	}
	client.Stop(ctx) // waits for the run, so a notification would be in by now
	if len(notes) != 0 {
		t.Fatalf("notified: %+v", <-notes)
	}
}
