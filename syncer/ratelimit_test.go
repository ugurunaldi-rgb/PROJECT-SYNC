package syncer_test

import (
	"context"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// limited refuses the first upload of a file with a rate limit.
type limited struct {
	*memory.Store
	refused atomic.Bool
}

func (l *limited) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	if key == "a" && l.refused.CompareAndSwap(false, true) {
		return provider.Object{}, &provider.RateLimitedError{RetryAfter: time.Millisecond}
	}
	return l.Store.Put(ctx, key, r, meta)
}

// Being told to slow down is not a failure: the run waits and tries again.
func TestWaitsOutRateLimits(t *testing.T) {
	src, dst := memory.New(), &limited{Store: memory.New()}
	put(t, src, "a", "1")
	res, err := syncer.Run(context.Background(), src, dst, syncer.Options{MaxDelete: -1})
	if err != nil || len(res.Copied) != 1 || len(res.Errors) != 0 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

// throttled refuses the first uploads, as a cloud under load does for a while.
type throttled struct {
	*memory.Store
	left atomic.Int64
}

func (l *throttled) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	if l.left.Add(-1) >= 0 {
		return provider.Object{}, &provider.RateLimitedError{RetryAfter: time.Millisecond}
	}
	return l.Store.Put(ctx, key, r, meta)
}

func TestWaitsOutALongRateLimit(t *testing.T) {
	defer syncer.SetSlowStep(time.Millisecond)()
	src, dst := memory.New(), &throttled{Store: memory.New()}
	dst.left.Store(20)
	put(t, src, "a", "1")
	res, err := syncer.Run(context.Background(), src, dst, syncer.Options{MaxDelete: -1})
	if err != nil || len(res.Copied) != 1 || len(res.Errors) != 0 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}
