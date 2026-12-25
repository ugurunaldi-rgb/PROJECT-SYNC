package schedule_test

import (
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/schedule"
)

func TestParse(t *testing.T) {
	for _, ok := range []string{"0 2 * * *", "*/5 * * * *", "@daily", "30 1 * * 1-5", "CRON_TZ=Europe/Istanbul 0 2 * * *"} {
		if _, err := schedule.Parse(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "* * * * *", "*/2 * * * *", "0,1 2 * * *", "@every 10m", "0 2 * *", "61 * * * *", "CRON_TZ=Nowhere/X 0 2 * * *"} {
		if _, err := schedule.Parse(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestNextInZone(t *testing.T) {
	from := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	n := schedule.Next("CRON_TZ=Europe/Istanbul 0 2 * * *", from)
	want := time.Date(2026, 12, 14, 23, 0, 0, 0, time.UTC) // 02:00 in Istanbul (UTC+3)
	if n == nil || !n.Equal(want) {
		t.Fatalf("next = %v, want %v", n, want)
	}
	if schedule.Next("", from) != nil {
		t.Fatal("empty schedule has a next run")
	}
}

func TestOnce(t *testing.T) {
	const expr = "@once 2027-03-01T09:00:00Z"
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	if n := schedule.Next(expr, at.Add(-time.Hour)); n == nil || !n.Equal(at) {
		t.Fatalf("before: %v", n)
	}
	if n := schedule.Next(expr, at); n != nil || !schedule.IsOnce(expr) {
		t.Fatalf("after: %v", n)
	}
	if _, err := schedule.Parse("@once tomorrow"); err == nil {
		t.Fatal("bad time accepted")
	}
}

// A repeating schedule may have a first and a last day.
func TestBetween(t *testing.T) {
	const expr = "@between 2027-03-10T00:00:00Z 2027-03-12T23:59:59Z 0 2 * * *"
	at := func(d, h int) time.Time { return time.Date(2027, 3, d, h, 0, 0, 0, time.UTC) }
	for _, c := range []struct{ from, want time.Time }{{at(1, 0), at(10, 2)}, {at(10, 2), at(11, 2)}, {at(11, 3), at(12, 2)}} {
		if n := schedule.Next(expr, c.from); n == nil || !n.Equal(c.want) {
			t.Fatalf("after %v: %v, want %v", c.from, n, c.want)
		}
	}
	if n := schedule.Next(expr, at(12, 2)); n != nil {
		t.Fatalf("after the last day: %v", n)
	}
	if n := schedule.Next("@between - 2027-03-12T00:00:00Z 0 2 * * *", at(9, 0)); n == nil || !n.Equal(at(9, 2)) {
		t.Fatalf("no first day: %v", n)
	}
	for _, bad := range []string{"@between x - 0 2 * * *", "@between - - ", "@between 2027-03-12T00:00:00Z 2027-03-10T00:00:00Z 0 2 * * *", "@between - - * * * * *"} {
		if _, err := schedule.Parse(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
