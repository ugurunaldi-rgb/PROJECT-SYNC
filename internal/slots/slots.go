// Package slots caps how many files one process copies at the same time. Each
// copy of a big file holds upload chunks in memory, so without a cap a few
// tenants' big files together can use up a small server.
package slots

import "context"

// Small is the largest file that needs no upload chunks. Small files spend
// their time waiting for the clouds' answers, so more of them run at one time.
const Small = 1 << 20

// Slots is a server-wide limit shared by everything that copies files; nil = no limit.
// Waiting copies get a slot in the order they asked.
type Slots struct {
	big, small chan struct{} // nil = no limit
	parent     *Slots
}

// New returns n slots for big files and 2n for small ones, or no limit for n <= 0.
func New(n int) *Slots {
	if n <= 0 {
		return nil
	}
	return &Slots{big: make(chan struct{}, n), small: make(chan struct{}, 2*n)}
}

// Big is the number of slots for big files; 0 = no limit.
func (s *Slots) Big() int {
	if s == nil {
		return 0
	}
	return cap(s.big)
}

// PerRun returns s for one run (a transfer or a sync) that may copy at most n
// big files at one time, so that it leaves slots for others.
func (s *Slots) PerRun(n int) *Slots {
	return &Slots{big: make(chan struct{}, n), parent: s}
}

// Acquire waits for a slot for a file of size bytes (negative = unknown).
// Call release once when the copy ends.
func (s *Slots) Acquire(ctx context.Context, size int64) (release func(), err error) {
	if s == nil {
		return func() {}, ctx.Err()
	}
	q := s.big
	if size >= 0 && size <= Small {
		q = s.small
	}
	if q == nil {
		return s.parent.Acquire(ctx, size)
	}
	select {
	case q <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	up, err := s.parent.Acquire(ctx, size)
	if err != nil {
		<-q
		return nil, err
	}
	return func() { up(); <-q }, nil
}
