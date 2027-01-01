package provider

import (
	"context"
	"errors"
	"time"
)

// SendPiece sends one piece of a large upload until it arrives, so that a
// dropped connection or a "slow down" does not start the whole file again.
// send must be safe to repeat; pause is the wait after the first failure.
func SendPiece(ctx context.Context, pause time.Duration, send func(try int) error) error {
	const faults, slowDowns = 8, 30
	for a, failed := 1, 0; ; a++ {
		err := send(a)
		var rl *RateLimitedError
		switch {
		case err == nil || ctx.Err() != nil || !errors.Is(err, ErrRetryable):
			return err
		case errors.As(err, &rl):
			if a-failed >= slowDowns {
				return err
			}
		default:
			if failed++; failed >= faults {
				return err
			}
		}
		wait := min(time.Duration(a)*pause, time.Minute)
		if rl != nil && pause > 0 {
			wait = max(wait, rl.RetryAfter)
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
