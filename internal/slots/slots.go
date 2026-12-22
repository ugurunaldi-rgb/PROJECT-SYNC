// Package slots caps how many files one process copies at the same time. Each
// copy holds upload chunks in memory, so without a cap a few tenants' big
// files together can use up a small server.
package slots

import "context"

// Slots is a server-wide limit shared by everything that copies files; nil = no limit.
// Waiting copies get a slot in the order they asked.
type Slots chan struct{}

// New returns n slots, or no limit for n <= 0.
func New(n int) Slots {
	if n <= 0 {
		return nil
	}
	return make(Slots, n)
}

// Acquire waits for a slot. Call release once when the copy ends.
func (s Slots) Acquire(ctx context.Context) (release func(), err error) {
	if s == nil {
		return func() {}, ctx.Err()
	}
	select {
	case s <- struct{}{}:
		return func() { <-s }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
