package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// freeTransfers reads CLOUDSYNC_FREE_TRANSFERS: how many drag-and-drop
// transfers a tenant may run at one time (default 2, 0 = no cap).
func freeTransfers() (int, error) {
	v := os.Getenv("CLOUDSYNC_FREE_TRANSFERS")
	if v == "" {
		return 2, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("CLOUDSYNC_FREE_TRANSFERS must be a whole number (0 = no cap), not %q", v)
	}
	return n, nil
}

// transferLeft adapts the tenant's monthly allowance to transfer.Manager.Left.
func transferLeft(db *pgstate.DB) func(context.Context) (int64, bool, error, error) {
	return func(ctx context.Context) (int64, bool, error, error) {
		a, err := db.Allowance(ctx)
		if err != nil || a == nil {
			return 0, false, nil, err
		}
		return a.Left(), true, a.Err(), nil
	}
}
