// Package schedule parses cron schedules of sync pairs (MVP-SPEC §3:
// "zamanlanmış çalışma (cron, min. 5 dk)").
//
// Expressions have five fields (minute hour day-of-month month day-of-week)
// or a descriptor such as @daily, and may start with CRON_TZ=Area/City; the
// default zone is UTC. Runs must be at least MinGap apart.
package schedule

import (
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // CRON_TZ in distroless images

	"github.com/robfig/cron/v3"
)

// MinGap is the shortest allowed time between two scheduled runs.
const MinGap = 5 * time.Minute

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// Parse validates expr and returns its schedule.
func Parse(expr string) (cron.Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, errors.New("empty cron expression")
	}
	if strings.HasPrefix(expr, "@every") {
		return nil, errors.New("use every_seconds instead of @every")
	}
	s, err := parser.Parse(expr)
	if err != nil {
		return nil, fmt.Errorf("cron: %w", err)
	}
	// Check the gaps over a week of runs (covers hour and weekday patterns).
	t := s.Next(time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC))
	if t.IsZero() {
		return nil, errors.New("cron: never runs")
	}
	for range 7 * 24 * 12 {
		n := s.Next(t)
		if n.IsZero() {
			break
		}
		if n.Sub(t) < MinGap {
			return nil, fmt.Errorf("cron: runs must be at least %v apart", MinGap)
		}
		if n.Sub(t) > 8*24*time.Hour {
			break
		}
		t = n
	}
	return s, nil
}

// Next returns the first run of expr after from, or nil for "" or an invalid
// expression.
func Next(expr string, from time.Time) *time.Time {
	if strings.TrimSpace(expr) == "" {
		return nil
	}
	s, err := Parse(expr)
	if err != nil {
		return nil
	}
	n := s.Next(from)
	if n.IsZero() {
		return nil
	}
	return &n
}
