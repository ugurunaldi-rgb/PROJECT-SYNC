// Package flaky breaks one request on its way, for tests of large uploads.
package flaky

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

// How the request goes wrong.
const (
	Dropped = "dropped" // it never arrives
	Lost    = "lost"    // it arrives, the answer does not
	TooMany = "429"     // the cloud says to slow down
)

// Transport breaks the Nth request for which Match is true.
type Transport struct {
	Base  http.RoundTripper
	Match func(*http.Request) bool
	Nth   int64
	How   string
	seen  atomic.Int64
}

// Broke reports whether the request came that was to be broken.
func (t *Transport) Broke() bool { return t.seen.Load() >= t.Nth }

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if !t.Match(req) || t.seen.Add(1) != t.Nth {
		return base.RoundTrip(req)
	}
	switch t.How {
	case TooMany:
		req.Body.Close()
		return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{},
			Body: io.NopCloser(strings.NewReader("{}")), Request: req}, nil
	case Lost:
		res, err := base.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		res.Body.Close()
	default:
		req.Body.Close()
	}
	return nil, errors.New("connection reset by peer")
}
