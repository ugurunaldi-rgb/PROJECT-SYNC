package syncer

import "time"

// SetSlowStep shortens the pauses for a test and returns how to put them back.
func SetSlowStep(d time.Duration) func() {
	old := slowStep
	slowStep = d
	return func() { slowStep = old }
}
