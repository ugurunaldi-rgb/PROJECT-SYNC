package onedrive_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/flaky"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// Told to slow down in the middle of a large file: that piece waits, the file
// is not started again.
func TestAThrottledPieceWaits(t *testing.T) {
	s, _ := newStore(t, "")
	f := &flaky.Transport{Nth: 2, How: flaky.TooMany, Match: func(r *http.Request) bool { return r.Header.Get("Content-Range") != "" }}
	s.SetTransport(f)
	s.SimpleUploadLimit, s.ChunkSize, s.RetryPause = 1<<10, 320<<10, 0
	body := bytes.Repeat([]byte("0123456789"), 100_000)
	o, err := s.Put(t.Context(), "big.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
	if err != nil || !f.Broke() || o.Size != int64(len(body)) {
		t.Fatalf("%+v, %v", o, err)
	}
}

// Slow-downs do not use up the tries a piece has for real faults.
func TestADropAfterSlowDownsIsSentAgain(t *testing.T) {
	s, _ := newStore(t, "")
	seen := 0
	s.SetTransport(roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPut && r.Header.Get("Content-Range") != "" {
			switch seen++; {
			case seen >= 2 && seen <= 7:
				r.Body.Close()
				return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
			case seen == 8:
				r.Body.Close()
				return nil, errors.New("connection reset by peer")
			}
		}
		return http.DefaultTransport.RoundTrip(r)
	}))
	s.SimpleUploadLimit, s.ChunkSize, s.RetryPause = 1<<10, 320<<10, 0
	body := bytes.Repeat([]byte("0123456789"), 100_000)
	o, err := s.Put(t.Context(), "big.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
	if err != nil || o.Size != int64(len(body)) {
		t.Fatalf("%+v, %v", o, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
