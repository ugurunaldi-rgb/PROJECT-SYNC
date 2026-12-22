package slots

import (
	"context"
	"testing"
	"time"
)

const big = Small + 1

func tryAcquire(s *Slots, size int64) (func(), bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	release, err := s.Acquire(ctx, size)
	return release, err == nil
}

func TestAcquire(t *testing.T) {
	for _, size := range []int64{big, -1} { // an unknown size may be big
		s := New(1)
		release, ok := tryAcquire(s, size)
		if !ok {
			t.Fatal("no slot")
		}
		if _, ok := tryAcquire(s, size); ok {
			t.Fatal("a second copy got the only slot")
		}
		release()
		if _, ok := tryAcquire(s, size); !ok {
			t.Fatal("slot not given back")
		}
	}
}

// Small files hold little memory: they do not wait behind big ones.
func TestSmallFilesHaveTheirOwnSlots(t *testing.T) {
	s := New(1)
	tryAcquire(s, big)
	for i := range 2 {
		if _, ok := tryAcquire(s, 10); !ok {
			t.Fatalf("small file %d waits", i)
		}
	}
	if _, ok := tryAcquire(s, 10); ok {
		t.Fatal("small files have no cap")
	}
}

// One run may not take every slot for big files.
func TestPerRun(t *testing.T) {
	all := New(3)
	run := all.PerRun(2)
	tryAcquire(run, big)
	release, _ := tryAcquire(run, big)
	if _, ok := tryAcquire(run, big); ok {
		t.Fatal("the run passed its share")
	}
	if _, ok := tryAcquire(all.PerRun(2), big); !ok {
		t.Fatal("another run should find a slot")
	}
	if _, ok := tryAcquire(run, 10); !ok {
		t.Fatal("small files are not in the run's share")
	}
	release()
	if _, ok := tryAcquire(run, big); !ok {
		t.Fatal("share not given back")
	}
	free := New(0).PerRun(1)
	tryAcquire(free, big)
	if _, ok := tryAcquire(free, big); ok {
		t.Fatal("the share also counts without a server-wide limit")
	}
}

func TestNoLimit(t *testing.T) {
	s := New(0)
	for range 100 {
		if _, ok := tryAcquire(s, big); !ok {
			t.Fatal("no slot")
		}
	}
}
