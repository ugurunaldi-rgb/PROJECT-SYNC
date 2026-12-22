package syncer_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// Runs share Slots: a run copies nothing while another one holds the only slot.
func TestSlots(t *testing.T) {
	for name, run := range map[string]func(context.Context, *memory.Store, *memory.Store, syncer.Options) (*syncer.Result, error){
		"mirror": func(ctx context.Context, a, b *memory.Store, o syncer.Options) (*syncer.Result, error) {
			return syncer.Run(ctx, a, b, o)
		},
		"both ways": func(ctx context.Context, a, b *memory.Store, o syncer.Options) (*syncer.Result, error) {
			return syncer.RunBidirectional(ctx, a, b, o)
		},
	} {
		t.Run(name, func(t *testing.T) {
			src, dst := memory.New(), memory.New()
			one, two := strings.Repeat("1", slots.Small+1), strings.Repeat("2", slots.Small+1)
			put(t, src, "a", one, "b", two)
			s := slots.New(1)
			release, _ := s.Acquire(context.Background(), -1)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()
			if res, err := run(ctx, src, dst, syncer.Options{MaxDelete: -1, Slots: s}); err == nil && len(res.Copied) > 0 {
				t.Fatalf("copied %v without a slot", res.Copied)
			}
			release()
			res, err := run(context.Background(), src, dst, syncer.Options{MaxDelete: -1, Slots: s})
			if err != nil || len(res.Copied) != 2 {
				t.Fatalf("res = %+v, err = %v", res, err)
			}
		})
	}
}
