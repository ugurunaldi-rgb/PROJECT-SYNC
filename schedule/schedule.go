// Package schedule parses cron schedules of sync pairs (MVP-SPEC §3:
// "scheduled runs (cron, min. 5 min)").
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

// "@once 2026-12-31T21:00:00Z" runs a single time.
const oncePrefix = "@once "

// IsOnce tells whether expr is a single run.
func IsOnce(expr string) bool { return strings.HasPrefix(strings.TrimSpace(expr), oncePrefix) }

type once time.Time

// Next is the zero time once the run is over.
func (o once) Next(t time.Time) time.Time {
	if t.Before(time.Time(o)) {
		return time.Time(o)
	}
	return time.Time{}
}

// "@between FIRST LAST cron…" repeats only between two moments; "-" leaves a
// side open.
const betweenPrefix = "@between "

type between struct {
	inner       cron.Schedule
	first, last time.Time
}

// Next is the zero time once the last moment is past.
func (b between) Next(t time.Time) time.Time {
	if t.Before(b.first) {
		t = b.first.Add(-time.Second)
	}
	n := b.inner.Next(t)
	if !b.last.IsZero() && n.After(b.last) {
		return time.Time{}
	}
	return n
}

func parseBetween(rest string) (cron.Schedule, error) {
	part := strings.SplitN(rest, " ", 3)
	if len(part) != 3 || strings.HasPrefix(strings.TrimSpace(part[2]), "@between") || IsOnce(part[2]) {
		return nil, errors.New("cron: use @between FIRST LAST and a repeating schedule")
	}
	var at [2]time.Time
	for i := range at {
		if part[i] == "-" {
			continue
		}
		t, err := time.Parse(time.RFC3339, part[i])
		if err != nil {
			return nil, fmt.Errorf("cron: %w", err)
		}
		at[i] = t
	}
	if !at[1].IsZero() && at[1].Before(at[0]) {
		return nil, errors.New("cron: the last day is before the first")
	}
	inner, err := Parse(part[2])
	if err != nil {
		return nil, err
	}
	return between{inner, at[0], at[1]}, nil
}

// Parse validates expr and returns its schedule.
func Parse(expr string) (cron.Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, errors.New("empty cron expression")
	}
	if at, ok := strings.CutPrefix(expr, oncePrefix); ok {
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, fmt.Errorf("cron: %w", err)
		}
		return once(t), nil
	}
	if rest, ok := strings.CutPrefix(expr, betweenPrefix); ok {
		return parseBetween(rest)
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
