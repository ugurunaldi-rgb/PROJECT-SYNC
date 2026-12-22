package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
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

// maxFiles reads CLOUDSYNC_MAX_FILES: how many files this process copies at one
// time for all tenants together (default 5, 0 = no cap). Each file holds up to
// about 30 MB of upload chunks, so the cap is what keeps a small server alive.
func maxFiles() (slots.Slots, error) {
	v := os.Getenv("CLOUDSYNC_MAX_FILES")
	if v == "" {
		return slots.New(5), nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return nil, fmt.Errorf("CLOUDSYNC_MAX_FILES must be a whole number (0 = no cap), not %q", v)
	}
	return slots.New(n), nil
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
