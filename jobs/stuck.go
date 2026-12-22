package jobs

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// settle is how long a pair must be seen idle before its job counts as
// abandoned: a run that just ended needs a moment to have its job closed.
const settle = 3 * time.Second

const stuckMsg = "the server stopped during this run"

// requeueStuck starts the runs again whose worker died (killed, out of memory,
// power cut). Their jobs stay "running" in the queue, and since a pair has one
// job at a time, the pair would never run again. A living run holds the pair's
// lock, which Postgres frees when its worker is gone; active covers this
// process's own runs should their lock connection break.
func requeueStuck(ctx context.Context, db *pgstate.DB, active *sync.Map, after time.Duration, logf func(string, ...any)) error {
	type stuck struct {
		id, pair int64
		at       time.Time
	}
	rows, err := db.Pool().Query(ctx, `
		SELECT id, (args->>'pair_id')::bigint, attempted_at FROM river_job
		WHERE kind = $1 AND state = 'running' AND attempted_at < now() - make_interval(secs => $2)`,
		SyncPairArgs{}.Kind(), after.Seconds())
	if err != nil {
		return err
	}
	var found []stuck
	for rows.Next() {
		var s stuck
		if err := rows.Scan(&s.id, &s.pair, &s.at); err != nil {
			rows.Close()
			return err
		}
		if _, mine := active.Load(s.id); !mine {
			found = append(found, s)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	free := found[:0]
	for _, s := range found {
		pair := db.OpenPair(s.pair)
		unlock, ok, err := pair.TryLock(ctx)
		if err != nil {
			return err
		}
		if ok { // nobody runs it
			unlock()
			free = append(free, s)
		}
	}
	if len(free) == 0 {
		return nil
	}
	select {
	case <-time.After(settle):
	case <-ctx.Done():
		return ctx.Err()
	}
	for _, s := range free {
		if err := requeue(ctx, db, s.id, s.pair, s.at, logf); err != nil {
			return err
		}
	}
	return nil
}

func requeue(ctx context.Context, db *pgstate.DB, id, pairID int64, at time.Time, logf func(string, ...any)) error {
	pair := db.OpenPair(pairID)
	unlock, ok, err := pair.TryLock(ctx)
	if err != nil || !ok {
		return err
	}
	defer unlock()
	// A run that takes its worker down every time ends after max_attempts.
	var state string
	var attempts int
	rows, err := db.Pool().Query(ctx, `
		UPDATE river_job SET
			state = CASE WHEN attempt >= max_attempts THEN 'discarded' ELSE 'available' END::river_job_state,
			finalized_at = CASE WHEN attempt >= max_attempts THEN now() END,
			scheduled_at = now(),
			errors = array_append(errors, jsonb_build_object('at', now(), 'attempt', attempt, 'error', $3::text, 'trace', ''))
		WHERE id = $1 AND state = 'running' AND attempted_at = $2
		RETURNING state::text, attempt`, id, at, stuckMsg)
	if err != nil {
		return err
	}
	n := 0
	for rows.Next() {
		if err := rows.Scan(&state, &attempts); err != nil {
			rows.Close()
			return err
		}
		n++
	}
	if err := rows.Err(); err != nil || n == 0 {
		return err
	}
	if logf != nil {
		logf("pair %d: %s; job %d is now %s", pairID, stuckMsg, id, state)
	}
	if state == "discarded" {
		if err := pair.SetResult(ctx, "error", fmt.Sprintf("%s (%d times)", stuckMsg, attempts)); err != nil {
			return err
		}
	}
	return db.NotifyPair(ctx, pairID)
}
