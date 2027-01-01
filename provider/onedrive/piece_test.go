package onedrive_test

import (
	"bytes"
	"net/http"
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
