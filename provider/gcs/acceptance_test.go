package gcs_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"sync"
	"testing"

	"github.com/fsouza/fake-gcs-server/fakestorage"

	"github.com/ugurunaldi-rgb/project-sync/internal/s3fake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/gcs"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// MVP-SPEC §9 acceptance 1 and 2: an S3 -> GCS mirror moves 10,000 objects,
// every SHA-256 matches, and the second run transfers nothing.
func TestAcceptance10kS3ToGCS(t *testing.T) {
	if os.Getenv("CLOUDSYNC_ACCEPTANCE") == "" {
		t.Skip("set CLOUDSYNC_ACCEPTANCE=1 (about 2 minutes; CI runs it without -race)")
	}
	const n = 10000
	ctx := context.Background()
	src := s3p.New(s3fake.Client(t, "src"), "src", "data")
	srv, err := fakestorage.NewServerWithOptions(fakestorage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	srv.CreateBucketWithOpts(fakestorage.CreateBucketOpts{Name: "dst"})
	dst := gcs.New(srv.Client(), "dst", "backup")

	want := make(map[string]string, n)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 32)
	for i := range n {
		key := fmt.Sprintf("d%02d/obj-%05d.bin", i%50, i)
		body := make([]byte, 64+rand.IntN(4096))
		for j := range body {
			body[j] = byte(rand.Uint32())
		}
		sum := sha256.Sum256(body)
		want[key] = hex.EncodeToString(sum[:])
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			if _, err := src.Put(ctx, key, bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))}); err != nil {
				mu.Lock()
				t.Error(err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		t.FailNow()
	}

	res, err := syncer.Run(ctx, src, dst, syncer.Options{Workers: 16})
	if err != nil || !res.OK() || len(res.Copied) != n {
		t.Fatalf("first run: copied=%d err=%v errors=%d", len(res.Copied), err, len(res.Errors))
	}
	objs, err := provider.ListAll(ctx, dst, "")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range objs {
		w, ok := want[o.Path]
		if !ok {
			continue // .cloudsync manifest
		}
		rc, _, err := dst.Get(ctx, o.Path, nil)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		_, err = io.Copy(h, rc)
		rc.Close()
		if err != nil || hex.EncodeToString(h.Sum(nil)) != w {
			t.Fatalf("%s: SHA-256 mismatch (err %v)", o.Path, err)
		}
		seen++
	}
	if seen != n {
		t.Fatalf("destination has %d of %d objects", seen, n)
	}

	res, err = syncer.Run(ctx, src, dst, syncer.Options{Workers: 16})
	if err != nil || len(res.Copied) != 0 || len(res.Plan.Skip) != n {
		t.Fatalf("second run: copied=%d skipped=%d err=%v", len(res.Copied), len(res.Plan.Skip), err)
	}
}
