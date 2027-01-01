package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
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
// time for all tenants together (default 5, 0 = no cap), and twice as many small
// ones. Each big file holds up to about 30 MB of upload chunks, so the cap is what keeps a small server alive.
func maxFiles() (*slots.Slots, error) {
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

// bufferBudget reads CLOUDSYNC_BUFFER_MB: memory of this process that makes
// copies faster by reading ahead and sending bigger chunks (default 48, 0 = none).
func bufferBudget() (*readahead.Budget, error) {
	v := os.Getenv("CLOUDSYNC_BUFFER_MB")
	if v == "" {
		return readahead.NewBudget(readahead.DefaultBudget), nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return nil, fmt.Errorf("CLOUDSYNC_BUFFER_MB must be a whole number (0 = none), not %q", v)
	}
	return readahead.NewBudget(int64(n) << 20), nil
}

// tuneHTTP keeps enough connections open for all parallel copies: by default Go
// keeps two per server and pays a new TLS handshake for every other request.
func tuneHTTP() {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.MaxIdleConnsPerHost = 32
		// as Google's library does: a connection gone dead is found, not waited on
		t.HTTP2 = &http.HTTP2Config{SendPingTimeout: 31 * time.Second}
		t.WriteBufferSize, t.ReadBufferSize = 64<<10, 64<<10
	}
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
