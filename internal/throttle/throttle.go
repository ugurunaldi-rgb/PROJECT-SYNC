// Package throttle keeps the requests to one cloud account in a queue once the
// cloud says they come too fast. It repeats nothing: the answer goes back to
// the caller, who decides whether to try again.
package throttle

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	firstGap = 100 * time.Millisecond
	maxGap   = 5 * time.Second
	maxWait  = 30 * time.Second // a screen that lists a folder waits no longer
)

// Limits holds one queue per connection. The zero value is ready to use.
type Limits struct {
	MaxWait time.Duration // 0: maxWait
	lanes   sync.Map      // connection -> *lane
}

type lane struct {
	mu    sync.Mutex
	gap   time.Duration // between two requests; 0 until the cloud complains
	next  time.Time     // the next free turn
	until time.Time     // the cloud asked to be left alone until then
}

func (l *Limits) lane(key any) *lane {
	v, _ := l.lanes.LoadOrStore(key, &lane{})
	return v.(*lane)
}

// Transport sends key's requests over base (nil: the default), in their turn.
func (l *Limits) Transport(key any, base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	wait := l.MaxWait
	if wait == 0 {
		wait = maxWait
	}
	return &transport{base, l.lane(key), wait}
}

type transport struct {
	base http.RoundTripper
	lane *lane
	max  time.Duration
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if d := t.lane.turn(t.max); d > 0 {
		select {
		case <-time.After(d):
		case <-req.Context().Done():
			if req.Body != nil {
				req.Body.Close()
			}
			return nil, req.Context().Err()
		}
	}
	res, err := t.base.RoundTrip(req)
	if err == nil {
		slow, after := tooMany(res)
		if slow || res.StatusCode < 400 {
			t.lane.result(slow, after)
		}
	}
	return res, err
}

// turn takes the next place in the queue and says how long until it.
func (l *lane) turn(longest time.Duration) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	at := now
	for _, t := range []time.Time{l.next, l.until} {
		if t.After(at) {
			at = t
		}
	}
	if at.Sub(now) > longest {
		at = now.Add(longest)
	}
	l.next = at.Add(l.gap)
	return at.Sub(now)
}

// result widens the gap when told to slow down and narrows it as requests pass.
func (l *lane) result(slow bool, after time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !slow {
		if l.gap = l.gap * 9 / 10; l.gap < firstGap/5 {
			l.gap = 0
		}
		return
	}
	now := time.Now()
	if !now.Before(l.until) { // answers to requests sent together count once
		l.gap = min(max(l.gap*2, firstGap), maxGap)
	}
	if u := now.Add(max(after, l.gap)); u.After(l.until) {
		l.until = u
	}
}

// tooMany reads the ways a cloud says the requests come too fast.
func tooMany(res *http.Response) (bool, time.Duration) {
	secs, _ := strconv.Atoi(res.Header.Get("Retry-After"))
	after := time.Duration(max(secs, 0)) * time.Second
	switch res.StatusCode {
	case http.StatusTooManyRequests, http.StatusLocked:
		return true, after
	case http.StatusServiceUnavailable:
		return after > 0, after
	case http.StatusForbidden: // Google Drive
		head, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		res.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(head), res.Body), res.Body}
		return strings.Contains(string(head), "ateLimitExceeded"), after
	}
	return false, 0
}
