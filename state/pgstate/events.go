package pgstate

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Live updates: every process (API server, workers) announces changes on one
// Postgres channel as "ORG:TOPIC" (e.g. "3:pairs"); API servers listen and
// push them to the open panels and mobile apps of that tenant, which then
// reload what changed. Payloads carry no data, so a client refetches with
// its own permissions.
const eventChannel = "cloudsync_events"

// Notify announces that topic changed for org.
func (d *DB) Notify(ctx context.Context, org int64, topic string) error {
	_, err := d.pool.Exec(ctx, "SELECT pg_notify($1, $2)", eventChannel, fmt.Sprintf("%d:%s", org, topic))
	return err
}

// NotifyPair announces a change of a pair (run started or finished) to its tenant.
func (d *DB) NotifyPair(ctx context.Context, pairID int64) error {
	_, err := d.pool.Exec(ctx, "SELECT pg_notify($1, org_id::text || ':pairs') FROM sync_pairs WHERE id = $2", eventChannel, pairID)
	return err
}

// Listen calls fn for each announcement until ctx ends, reconnecting after
// errors. Each time it starts listening it calls fn(0, "*"): announcements
// may have been missed, so every client should reload.
func (d *DB) Listen(ctx context.Context, fn func(org int64, topic string)) error {
	for {
		_ = d.listenOnce(ctx, fn)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (d *DB) listenOnce(ctx context.Context, fn func(int64, string)) error {
	c, err := d.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := c.Hijack() // LISTEN state must not go back to the pool
	defer conn.Close(context.WithoutCancel(ctx))
	if _, err := conn.Exec(ctx, "LISTEN "+eventChannel); err != nil {
		return err
	}
	fn(0, "*")
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		org, topic, ok := strings.Cut(n.Payload, ":")
		id, perr := strconv.ParseInt(org, 10, 64)
		if ok && perr == nil && id > 0 && topic != "" {
			fn(id, topic)
		}
	}
}
