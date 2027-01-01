package pgstate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// ErrOverLimit means the tenant used up its free volume of the month.
var ErrOverLimit = errors.New("monthly limit reached")

// DefaultFreeGB is the free volume per tenant and month when
// CLOUDSYNC_FREE_GB_PER_MONTH is not set.
const DefaultFreeGB = 10

// FreeBytesFromEnv reads CLOUDSYNC_FREE_GB_PER_MONTH (GB = 10^9 bytes; 0 = no limit).
func FreeBytesFromEnv() (int64, error) {
	v := os.Getenv("CLOUDSYNC_FREE_GB_PER_MONTH")
	if v == "" {
		return DefaultFreeGB * 1e9, nil
	}
	gb, err := strconv.ParseFloat(v, 64)
	if err != nil || !(gb >= 0 && gb <= 1e9) {
		return 0, fmt.Errorf("CLOUDSYNC_FREE_GB_PER_MONTH must be a number of GB (0 = no limit), not %q", v)
	}
	return int64(gb * 1e9), nil
}

// Allowance is a tenant's free volume in the current UTC month.
type Allowance struct {
	Limit  int64     `json:"limit_bytes"`
	Used   int64     `json:"used_bytes"`
	Renews time.Time `json:"renews_at"`
}

// Left is what may still be moved this month.
func (a Allowance) Left() int64 { return max(a.Limit-a.Used, 0) }

// Err explains that the allowance is not enough.
func (a Allowance) Err() error {
	return fmt.Errorf("%w: this would pass the free %s GB per month (%.2f GB used); it renews on %s",
		ErrOverLimit, strconv.FormatFloat(float64(a.Limit)/1e9, 'f', -1, 64), float64(a.Used)/1e9, a.Renews.Format("2 January"))
}

// Allowance returns ctx's tenant's allowance; nil = not limited.
func (db *DB) Allowance(ctx context.Context) (*Allowance, error) {
	if db.FreeBytes <= 0 || OrgOf(ctx) == DefaultOrg {
		return nil, nil
	}
	from := MonthStart(time.Now())
	a := Allowance{Limit: db.FreeBytes, Renews: from.AddDate(0, 1, 0)}
	err := db.pool.QueryRow(ctx, `SELECT coalesce(sum(bytes_copied), 0)::bigint FROM usage WHERE org_id = $1 AND run_at >= $2`,
		OrgOf(ctx), from).Scan(&a.Used)
	if err != nil {
		return nil, err
	}
	var first int64 // what an early member was promised
	if err := db.pool.QueryRow(ctx, `SELECT coalesce(max(first_free_bytes), 0) FROM orgs WHERE id = $1`, OrgOf(ctx)).Scan(&first); err != nil {
		return nil, err
	}
	a.Limit = max(a.Limit, first)
	v, err := db.invites(ctx, OrgOf(ctx))
	if err != nil {
		return nil, err
	}
	a.Limit += v.Bonus
	return &a, nil
}

// PairOrg returns the tenant that owns pair id (workers run outside any tenant).
func (db *DB) PairOrg(ctx context.Context, id int64) (int64, error) {
	var org int64
	err := db.pool.QueryRow(ctx, `SELECT org_id FROM sync_pairs WHERE id = $1`, id).Scan(&org)
	return org, err
}
