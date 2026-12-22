package slots

import (
	"context"
	"testing"
	"time"
)

func TestAcquire(t *testing.T) {
	s := New(1)
	release, err := s.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.Acquire(ctx); err == nil {
		t.Fatal("a second copy got the only slot")
	}
	release()
	if _, err := s.Acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestNoLimit(t *testing.T) {
	s := New(0)
	for range 100 {
		if _, err := s.Acquire(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}
