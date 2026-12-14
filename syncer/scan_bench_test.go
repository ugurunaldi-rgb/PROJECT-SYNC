package syncer_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// MVP-SPEC §8: incremental scan of a 1,000,000-object bucket in under 15
// minutes. Measures the engine side (listing both sides, planning, manifest)
// with in-memory providers on a run where nothing changed; real runs add the
// clouds' listing latency (S3: 1,000 keys per request).
func TestScanMillionObjects(t *testing.T) {
	if os.Getenv("CLOUDSYNC_ACCEPTANCE") == "" {
		t.Skip("set CLOUDSYNC_ACCEPTANCE=1")
	}
	n := 1_000_000
	if v := os.Getenv("SCAN_N"); v != "" {
		fmt.Sscan(v, &n)
	}
	ctx := context.Background()
	src, dst := memory.New(), memory.New()
	for i := range n {
		k := fmt.Sprintf("d%03d/o%07d", i%1000, i)
		for _, p := range []provider.Provider{src, dst} {
			if _, err := p.Put(ctx, k, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := syncer.Run(ctx, src, dst, syncer.Options{Workers: 8}); err != nil { // adopts all into the manifest
		t.Fatal(err)
	}
	start := time.Now()
	res, err := syncer.Run(ctx, src, dst, syncer.Options{Workers: 8})
	took := time.Since(start)
	if err != nil || len(res.Copied) != 0 || len(res.Plan.Skip) != n {
		t.Fatalf("copied %d skipped %d err %v", len(res.Copied), len(res.Plan.Skip), err)
	}
	t.Logf("incremental scan of %d objects: %v", n, took)
	if took > 15*time.Minute {
		t.Fatalf("scan took %v (limit 15m)", took)
	}
}
