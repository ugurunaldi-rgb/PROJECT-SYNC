package syncer_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// BenchmarkCopy measures the engine's own cost per byte (streaming, SHA-256
// and MD5 digests, verification) with in-memory providers, one worker.
// MVP-SPEC §8 target: >= 100 MB/s per worker. Run:
//
//	go test ./syncer -run - -bench Copy -benchtime 5x
func BenchmarkCopy(b *testing.B) {
	ctx := context.Background()
	const files, size = 16, 16 << 20
	body := bytes.Repeat([]byte("project-sync-benchmark-"), size/23+1)[:size]
	src := memory.New()
	for i := range files {
		if _, err := src.Put(ctx, fmt.Sprintf("f%02d", i), bytes.NewReader(body), provider.PutMeta{Size: size}); err != nil {
			b.Fatal(err)
		}
	}
	b.SetBytes(files * size)
	b.ResetTimer()
	for range b.N {
		res, err := syncer.Run(ctx, src, memory.New(), syncer.Options{Workers: 1})
		if err != nil || len(res.Copied) != files {
			b.Fatalf("copied %d, err %v", len(res.Copied), err)
		}
	}
}
