package transfer

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// slowPut counts how many uploads run at one time.
type slowPut struct {
	provider.Provider
	now, most atomic.Int64
}

func (s *slowPut) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	n := s.now.Add(1)
	defer s.now.Add(-1)
	for m := s.most.Load(); n > m && !s.most.CompareAndSwap(m, n); m = s.most.Load() {
	}
	time.Sleep(2 * time.Millisecond)
	return s.Provider.Put(ctx, key, r, meta)
}

// Slots is one limit for the files of all transfers, not one per transfer.
func TestSlotsShared(t *testing.T) {
	m, c, _ := setup()
	slow := &slowPut{Provider: c["b"]}
	c["b"] = slow
	m.Meter = nil // the test one is not made for several transfers at one time
	m.Slots = slots.New(3)
	var ids []string
	for i := range 5 {
		dir := fmt.Sprintf("d%d", i)
		for j := range 6 {
			put(t, c["a"], fmt.Sprintf("%s/%d.txt", dir, j), strings.Repeat("x", slots.Small+1))
		}
	}
	for i := range 5 {
		st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to",
			Items: []Item{{Path: fmt.Sprintf("d%d", i), Dir: true}}}, "u")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, st.ID)
	}
	for _, id := range ids {
		if st := wait(t, m, id); st.State != Done || st.FilesDone != 6 {
			t.Fatalf("status = %+v", st)
		}
	}
	if n := slow.most.Load(); n != 3 {
		t.Fatalf("%d files at one time, want 3", n)
	}
}

// A transfer waiting for a slot can be canceled.
func TestCancelWaiting(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "x.txt", strings.Repeat("x", slots.Small+1))
	m.Slots = slots.New(1)
	if _, err := m.Slots.Acquire(context.Background(), -1); err != nil {
		t.Fatal(err)
	}
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "x.txt"}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	m.Cancel(st.ID)
	if st = wait(t, m, st.ID); st.State != Canceled {
		t.Fatalf("status = %+v", st)
	}
}
