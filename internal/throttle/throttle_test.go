package throttle

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func cloud(t *testing.T, h http.HandlerFunc) string {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s.URL
}

func get(t *testing.T, c *http.Client, url string) (int, time.Duration) {
	t.Helper()
	t0 := time.Now()
	res, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode, time.Since(t0)
}

// told to wait once: 429 for /busy, fine otherwise
func busy(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/busy" {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	}
}

func TestEveryRequestOfTheConnectionWaits(t *testing.T) {
	url := cloud(t, busy)
	var l Limits
	a, same, other := &http.Client{Transport: l.Transport(1, nil)}, &http.Client{Transport: l.Transport(1, nil)}, &http.Client{Transport: l.Transport(2, nil)}
	if code, _ := get(t, a, url+"/busy"); code != 429 { // handed back, never repeated here
		t.Fatalf("code %d", code)
	}
	if _, d := get(t, other, url); d > 500*time.Millisecond {
		t.Fatalf("another connection waited %v", d)
	}
	if _, d := get(t, same, url); d < 900*time.Millisecond {
		t.Fatalf("the same connection waited only %v", d)
	}
}

func TestSpacingAfterATooManyThenEasingOff(t *testing.T) {
	url := cloud(t, busy)
	var l Limits
	c := &http.Client{Transport: l.Transport(1, nil)}
	get(t, c, url+"/busy")
	get(t, c, url)
	get(t, c, url)
	if _, d := get(t, c, url); d < 50*time.Millisecond {
		t.Fatalf("not spaced: %v", d)
	}
	for range 40 {
		l.lane(1).result(false, 0)
	}
	get(t, c, url)
	if _, d := get(t, c, url); d > 50*time.Millisecond {
		t.Fatalf("still spaced: %v", d)
	}
}

func TestALongHoldDoesNotHangAScreen(t *testing.T) {
	url := cloud(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/busy" {
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
		}
	})
	l := Limits{MaxWait: 300 * time.Millisecond}
	c := &http.Client{Transport: l.Transport(1, nil)}
	get(t, c, url+"/busy")
	if _, d := get(t, c, url); d > time.Second {
		t.Fatalf("waited %v", d)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	get(t, c, url+"/busy")
	if _, err := c.Do(req); err == nil {
		t.Fatal("a cancelled request went out")
	}
}

func TestDriveSaysItWith403(t *testing.T) {
	url := cloud(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		why := "insufficientPermissions"
		if strings.Contains(r.URL.Path, "rate") {
			why = "userRateLimitExceeded"
		}
		io.WriteString(w, why)
	})
	var l Limits
	c := &http.Client{Transport: l.Transport(1, nil)}
	res, err := c.Get(url + "/x")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(res.Body); string(b) != "insufficientPermissions" {
		t.Fatalf("body %q", b)
	}
	if l.lane(1).gap != 0 {
		t.Fatal("a plain refusal slowed the connection down")
	}
	res, _ = c.Get(url + "/rate")
	if b, _ := io.ReadAll(res.Body); string(b) != "userRateLimitExceeded" || l.lane(1).gap == 0 {
		t.Fatalf("body %q, gap %v", b, l.lane(1).gap)
	}
}
