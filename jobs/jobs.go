// Package jobs runs sync pairs on the River job queue (ADR-0001 §3): one
// SyncPair job per run, unique per pair while queued or running, and a
// periodic scheduler that enqueues pairs whose interval has elapsed. Any
// number of worker processes can share the queue.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/crypt"
	"github.com/ugurunaldi-rgb/project-sync/record"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// Opener resolves a pair URI to an adapter (provider/registry.Open in production).
type Opener func(ctx context.Context, uri, endpoint string) (provider.Provider, error)

// KeyFunc returns the customer key of an encryption_key connection (connections.Manager.Key).
type KeyFunc func(ctx context.Context, connID int64) (crypt.Key, error)

// ConnOpener opens uri with a stored connection's credentials (connections.Manager.Open).
type ConnOpener func(ctx context.Context, connID int64, uri, endpoint string) (provider.Provider, error)

// SyncPairArgs runs one sync of a pair.
type SyncPairArgs struct {
	PairID int64 `json:"pair_id" river:"unique"`
	Full   bool  `json:"full,omitempty"`
	// AllowDeletes: a person approved this run's deletes, so the delete
	// limits (max_delete and the 10% guard) are lifted for it.
	AllowDeletes bool `json:"allow_deletes,omitempty"`
}

// DeleteGuardPercent: scheduled runs stop and wait for approval when they
// would delete more than this share of a pair's synced objects (MVP-SPEC §5).
const DeleteGuardPercent = 10

func (SyncPairArgs) Kind() string { return "sync_pair" }

func (SyncPairArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 10, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
		rivertype.JobStateScheduled, rivertype.JobStateRetryable}}}
}

// ScheduleArgs enqueues SyncPair jobs for every due pair.
type ScheduleArgs struct{}

func (ScheduleArgs) Kind() string { return "schedule_due_pairs" }

type syncWorker struct {
	river.WorkerDefaults[SyncPairArgs]
	db        *pgstate.DB
	open      Opener
	openConn  ConnOpener
	key       KeyFunc
	transfers int
	slots     *slots.Slots
	notify    Notifier
	logf      func(format string, args ...any)
	active    *sync.Map // ids of the jobs this process runs now
}

// Timeout: large pairs can run for hours; cancellation comes from shutdown.
// River never rescues jobs without a timeout, so requeueStuck does.
func (*syncWorker) Timeout(*river.Job[SyncPairArgs]) time.Duration { return -1 }

func (w *syncWorker) Work(ctx context.Context, job *river.Job[SyncPairArgs]) error {
	w.active.Store(job.ID, true)
	defer w.active.Delete(job.ID)
	cfg, err := w.db.PairConfig(ctx, job.Args.PairID)
	if err != nil && ctx.Err() != nil {
		return ctx.Err() // shutting down, not a missing pair
	}
	if err != nil {
		return river.JobCancel(err)
	}
	if !cfg.Enabled {
		return nil
	}
	pair := w.db.OpenPair(cfg.ID)
	unlock, ok, err := pair.TryLock(ctx)
	if err != nil {
		return err
	}
	if !ok { // a CLI run holds the pair
		return river.JobSnooze(30 * time.Second)
	}
	defer unlock()
	_ = w.db.NotifyPair(ctx, cfg.ID) // panels and apps show the run at once
	defer func() { _ = w.db.NotifyPair(context.WithoutCancel(ctx), cfg.ID) }()

	started := time.Now()
	res, err := w.run(ctx, cfg, pair, job.Args)
	if err != nil && ctx.Err() != nil {
		// The worker is shutting down. That is no failure of the pair: River
		// makes the job available again without using up an attempt, and the
		// next worker continues from the last checkpoint.
		return ctx.Err()
	}
	rec := pgstate.NewRunRecord(started, res, err)
	switch {
	case job.Args.AllowDeletes:
		rec.Trigger = "approved"
	case job.Args.Full:
		rec.Trigger = "full"
	}
	if rerr := pair.RecordRun(ctx, rec); rerr != nil && w.logf != nil {
		w.logf("run history pair %d: %v", cfg.ID, rerr)
	}
	if rerr := w.record(ctx, cfg, started, res); rerr != nil && w.logf != nil {
		w.logf("record pair %d: %v", cfg.ID, rerr)
	}
	status, msg := "ok", ""
	if err != nil {
		status, msg = "error", provider.Plain(err.Error())
	}
	if errors.Is(err, errCloudFull) {
		msg = errCloudFull.Error() // short, so a phone shows all of it
	}
	if serr := pair.SetResult(ctx, status, msg); serr != nil && err == nil {
		err = serr
	}
	w.announce(ctx, cfg, status, msg)
	if res != nil && len(res.Plan.Conflicts) > 0 {
		w.send(ctx, conflictEvent(cfg, res.Plan.Conflicts))
	}
	if errors.Is(err, syncer.ErrTooManyDeletes) || errors.Is(err, pgstate.ErrOverLimit) || errors.Is(err, errCloudFull) {
		return river.JobCancel(err) // needs a person (or next month): retrying will not help
	}
	return err
}

// record puts what a run copied on the record of whoever made the pair.
func (w *syncWorker) record(ctx context.Context, cfg pgstate.PairConfig, started time.Time, res *syncer.Result) error {
	if res == nil || res.DryRun || len(res.Copied) == 0 {
		return nil
	}
	org, err := w.db.PairOrg(ctx, cfg.ID)
	if err != nil {
		return err
	}
	side := func(id *int64, uri string) (conn, folder string) {
		if id == nil {
			return "", uri // the server's own disk or credentials
		}
		c, err := w.db.Connection(ctx, *id)
		if err != nil {
			return "", uri
		}
		if f, ok := connections.FolderOf(c.Kind, uri); ok {
			return c.Name, f
		}
		return c.Name, uri
	}
	n, now := int64(len(res.Copied)), time.Now().UTC()
	st := transfer.Status{ID: transfer.NewID(), By: cfg.CreatedBy, State: transfer.Done, Files: n + int64(len(res.Errors)), FilesDone: n,
		Bytes: res.BytesCopied, BytesDone: res.BytesCopied, Started: started.UTC(), Finished: &now}
	if len(res.Errors) > 0 {
		st.State = transfer.Partial
	}
	st.Request.Org = org
	var from string
	st.Request.SrcConn, from = side(cfg.SrcConn, cfg.Src)
	st.Request.DstConn, st.Request.DstPath = side(cfg.DstConn, cfg.Dst)
	if from != "" && !strings.HasSuffix(from, "/") {
		from += "/"
	}
	for _, key := range res.Copied[:min(len(res.Copied), record.MaxNames)] {
		st.Request.Items = append(st.Request.Items, transfer.Item{Path: from + key})
	}
	return record.Add(ctx, w.db, "", record.Sync, st)
}

// announce sends a webhook event when the pair's status changed. A delivery
// failure is logged and does not fail the run.
func (w *syncWorker) announce(ctx context.Context, cfg pgstate.PairConfig, status, msg string) {
	ev := transition(cfg.LastStatus, status)
	if w.notify == nil || ev == "" {
		return
	}
	w.send(ctx, Event{Event: ev, PairID: cfg.ID, PairName: cfg.Name, Src: cfg.Src, Dst: cfg.Dst, Error: msg, Time: time.Now().UTC()})
}

func (w *syncWorker) send(ctx context.Context, e Event) {
	if w.notify == nil {
		return
	}
	// The webhook belongs to the operator: customers' pair names and paths
	// must not reach it. When the owner is unknown, send nothing.
	if org, err := w.db.PairOrg(ctx, e.PairID); err != nil || org != pgstate.DefaultOrg {
		return
	}
	if err := w.notify.Notify(ctx, e); err != nil && w.logf != nil {
		w.logf("notify pair %d: %v", e.PairID, err)
	}
}

func conflictEvent(cfg pgstate.PairConfig, cs []syncer.Conflict) Event {
	keys := make([]string, 0, 5)
	for i, c := range cs {
		if i == 5 {
			keys = append(keys, "…")
			break
		}
		keys = append(keys, c.Key)
	}
	return Event{Event: "conflict", PairID: cfg.ID, PairName: cfg.Name, Src: cfg.Src, Dst: cfg.Dst, Time: time.Now().UTC(),
		Error: fmt.Sprintf("%d conflict(s) resolved, losing versions kept under %s: %s", len(cs), syncer.ConflictDir, strings.Join(keys, ", "))}
}

func (w *syncWorker) run(ctx context.Context, cfg pgstate.PairConfig, pair *pgstate.Pair, args SyncPairArgs) (*syncer.Result, error) {
	org, err := w.db.PairOrg(ctx, cfg.ID)
	if err != nil {
		return nil, err
	}
	// Fair use: what the tenant has left bounds this run. Runs of one tenant
	// side by side each see the same rest, so they can pass it a little.
	free, err := w.db.Allowance(pgstate.WithOrg(ctx, org))
	if err != nil {
		return nil, err
	}
	if free != nil && free.Left() == 0 {
		return nil, free.Err()
	}
	src, dst, err := openSides(ctx, cfg, w.open, w.openConn, w.key)
	if err != nil {
		return nil, err
	}
	opts := syncer.Options{State: pair, Cursors: pair, Full: args.Full,
		Only: cfg.Only, Delete: cfg.Delete, MaxDelete: cfg.MaxDelete, MaxDeletePercent: DeleteGuardPercent, Workers: w.transfers, Slots: w.slots}
	if free != nil {
		opts.MaxBytes = free.Left()
	}
	opts.Progress = w.progress(ctx, cfg.ID)
	defer func() { _ = w.db.SetProgress(context.WithoutCancel(ctx), cfg.ID, nil) }()
	if args.AllowDeletes {
		opts.MaxDelete, opts.MaxDeletePercent = -1, 0
	}
	var res *syncer.Result
	if cfg.Mode == pgstate.ModeBisync {
		opts.Cursors, opts.ConflictPolicy = nil, cfg.ConflictPolicy
		res, err = syncer.RunBidirectional(ctx, src, dst, opts)
	} else {
		opts.ConflictPolicy = cfg.ConflictPolicy
		res, err = syncer.Run(ctx, src, dst, opts)
	}
	if uerr := pair.Meter(context.WithoutCancel(ctx), res); uerr != nil && err == nil {
		err = fmt.Errorf("record usage: %w", uerr)
	}
	if errors.Is(err, syncer.ErrByteLimit) {
		free.Used += res.BytesCopied
		return res, free.Err()
	}
	if err != nil {
		return res, err
	}
	if !res.OK() {
		var keys []string
		for k := range res.Errors {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if !slices.ContainsFunc(keys, func(k string) bool { return !provider.NoSpace(res.Errors[k]) }) {
			return res, fmt.Errorf("%w (%d files did not fit, first: %s)", errCloudFull, len(keys), keys[0])
		}
		return res, fmt.Errorf("%d objects failed (first: %s: %v)", len(keys), keys[0], res.Errors[keys[0]])
	}
	return res, nil
}

// errCloudFull: every file that failed did so for lack of room, so trying
// again only sends them to a full cloud once more.
var errCloudFull = errors.New("there is not enough space in this cloud")

// openSides opens both ends of a pair: each with its stored connection, or
// else with this process's own environment credentials.
func openSides(ctx context.Context, cfg pgstate.PairConfig, open Opener, openConn ConnOpener, key KeyFunc) (src, dst provider.Provider, err error) {
	side := func(conn *int64, uri, endpoint string) (provider.Provider, error) {
		if conn == nil {
			return open(ctx, uri, endpoint)
		}
		if openConn == nil {
			return nil, errors.New("pair uses a stored connection: set CLOUDSYNC_SECRET_KEY")
		}
		return openConn(ctx, *conn, uri, endpoint)
	}
	if src, err = side(cfg.SrcConn, cfg.Src, cfg.SrcEndpoint); err != nil {
		return nil, nil, fmt.Errorf("open source: %w", err)
	}
	if dst, err = side(cfg.DstConn, cfg.Dst, cfg.DstEndpoint); err != nil {
		return nil, nil, fmt.Errorf("open destination: %w", err)
	}
	if cfg.CryptConn == nil || cfg.CryptSide == "" {
		return src, dst, nil
	}
	if key == nil {
		return nil, nil, errors.New("pair uses client-side encryption: set CLOUDSYNC_SECRET_KEY")
	}
	k, err := key(ctx, *cfg.CryptConn)
	if err != nil {
		return nil, nil, fmt.Errorf("encryption key: %w", err)
	}
	switch cfg.CryptSide {
	case "dst":
		dst, err = k.Open(dst)
	case "src":
		src, err = k.Open(src)
	default:
		err = fmt.Errorf("unknown crypt side %q", cfg.CryptSide)
	}
	return src, dst, err
}

type scheduleWorker struct {
	river.WorkerDefaults[ScheduleArgs]
	db     *pgstate.DB
	active *sync.Map
	after  time.Duration
	logf   func(format string, args ...any)
}

func (w *scheduleWorker) Work(ctx context.Context, _ *river.Job[ScheduleArgs]) error {
	if err := requeueStuck(ctx, w.db, w.active, w.after, w.logf); err != nil && w.logf != nil {
		w.logf("restart interrupted runs: %v", err) // due pairs still get their runs
	}
	ids, err := w.db.ClaimDue(ctx)
	if err != nil || len(ids) == 0 {
		return err
	}
	client, err := river.ClientFromContextSafely[pgx.Tx](ctx)
	if err != nil {
		return err
	}
	params := make([]river.InsertManyParams, len(ids))
	for i, id := range ids {
		params[i] = river.InsertManyParams{Args: SyncPairArgs{PairID: id}}
	}
	_, err = client.InsertMany(ctx, params)
	return err
}

// migrateLock serializes River migrations across processes started together.
const migrateLock = 0x5359_4e44

// Migrate applies River's own schema (the state schema migrates in pgstate.Open).
// It is safe to call from several processes at once.
func Migrate(ctx context.Context, db *pgstate.DB) error {
	conn, err := db.Pool().Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrateLock); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrateLock) //nolint:errcheck
	m, err := rivermigrate.New(riverpgxv5.New(db.Pool()), nil)
	if err != nil {
		return err
	}
	_, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

type Config struct {
	Workers       int           // concurrent pair runs in this process (default 4)
	Transfers     int           // parallel transfers inside one run (default 4)
	Slots         *slots.Slots  // files copied at one time by all runs together; nil = no limit
	ScheduleEvery time.Duration // scheduler period (default 30s); <0 disables it
	OpenConn      ConnOpener    // stored connections; nil = environment credentials only
	Key           KeyFunc       // encryption keys of pairs with client-side encryption
	Notify        Notifier      // status-change events (failed / recovered); nil = none
	Logf          func(format string, args ...any)
	StuckAfter    time.Duration // age from which a run whose worker died is started again (default 2m)
}

// softStop is how long runs may go on at shutdown before they are interrupted
// (Docker kills the process 10 s after asking it to stop, unless told otherwise).
const softStop = 4 * time.Second

// NewClient builds a River client that works the queue. Call Start to begin.
func NewClient(db *pgstate.DB, open Opener, cfg Config) (*river.Client[pgx.Tx], error) {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.StuckAfter <= 0 {
		cfg.StuckAfter = 2 * time.Minute
	}
	active := &sync.Map{}
	workers := river.NewWorkers()
	river.AddWorker(workers, &syncWorker{db: db, open: open, openConn: cfg.OpenConn, key: cfg.Key, transfers: cfg.Transfers, slots: cfg.Slots,
		notify: cfg.Notify, logf: cfg.Logf, active: active})
	river.AddWorker(workers, &scheduleWorker{db: db, active: active, after: cfg.StuckAfter, logf: cfg.Logf})
	rc := &river.Config{Queues: map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: cfg.Workers}}, Workers: workers,
		SoftStopTimeout: softStop}
	if cfg.ScheduleEvery == 0 {
		cfg.ScheduleEvery = 30 * time.Second
	}
	if cfg.ScheduleEvery > 0 {
		rc.PeriodicJobs = []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(cfg.ScheduleEvery),
			func() (river.JobArgs, *river.InsertOpts) { return ScheduleArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true})}
	}
	return river.NewClient(riverpgxv5.New(db.Pool()), rc)
}

// Enqueue inserts a run for the pair; a run already queued or running is reused.
// A run waiting for a retry or a later time is started now instead ("run now"
// must not wait out a retry backoff); duplicate is then false.
func Enqueue(ctx context.Context, db *pgstate.DB, args SyncPairArgs) (duplicate bool, err error) {
	pairID := args.PairID
	client, err := river.NewClient(riverpgxv5.New(db.Pool()), &river.Config{})
	if err != nil {
		return false, err
	}
	res, err := client.Insert(ctx, args, nil)
	if err != nil || !res.UniqueSkippedAsDuplicate {
		return false, err
	}
	tag, err := db.Pool().Exec(ctx, `
		UPDATE river_job SET state = 'available', scheduled_at = now(), max_attempts = GREATEST(max_attempts, attempt + 1)
		WHERE kind = $1 AND (args->>'pair_id')::bigint = $2 AND state IN ('retryable', 'scheduled')`,
		SyncPairArgs{}.Kind(), pairID)
	if err != nil {
		return true, err
	}
	return tag.RowsAffected() == 0, nil
}

// Run is one queued or finished sync of a pair.
type Run struct {
	ID         int64      `json:"id"`
	State      string     `json:"state"`
	Attempt    int        `json:"attempt"`
	Full       bool       `json:"full"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// Runs lists the latest runs of a pair, newest first.
func Runs(ctx context.Context, db *pgstate.DB, pairID int64, limit int) ([]Run, error) {
	rows, err := db.Pool().Query(ctx, `
		SELECT id, state, attempt, COALESCE((args->>'full')::boolean, false), created_at, finalized_at,
		       COALESCE(errors[array_length(errors, 1)]->>'error', '')
		FROM river_job WHERE kind = $1 AND (args->>'pair_id')::bigint = $2
		ORDER BY id DESC LIMIT $3`, SyncPairArgs{}.Kind(), pairID, limit)
	if err != nil {
		return nil, err
	}
	out := []Run{}
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.State, &r.Attempt, &r.Full, &r.CreatedAt, &r.FinishedAt, &r.Error); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Active returns, by pair id, the state of each pair's unfinished run:
// "running", or "queued" for one waiting (available, scheduled or retrying).
func Active(ctx context.Context, db *pgstate.DB) (map[int64]string, error) {
	rows, err := db.Pool().Query(ctx, `
		SELECT (args->>'pair_id')::bigint, bool_or(state = 'running')
		FROM river_job WHERE kind = $1 AND state IN ('available', 'scheduled', 'retryable', 'running', 'pending')
		GROUP BY 1`, SyncPairArgs{}.Kind())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var running bool
		if err := rows.Scan(&id, &running); err != nil {
			return nil, err
		}
		out[id] = "queued"
		if running {
			out[id] = "running"
		}
	}
	return out, rows.Err()
}

// progress writes the percent of a run, at most once a second.
func (w *syncWorker) progress(ctx context.Context, id int64) func(done, total int) {
	var mu sync.Mutex
	var at time.Time
	return func(done, total int) {
		mu.Lock()
		defer mu.Unlock()
		if total == 0 || done < total && time.Since(at) < time.Second {
			return
		}
		at = time.Now()
		p := done * 100 / total
		_ = w.db.SetProgress(ctx, id, &p)
	}
}
