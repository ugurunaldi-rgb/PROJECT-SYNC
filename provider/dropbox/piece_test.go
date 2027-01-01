package dropbox_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/dropboxfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/flaky"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/dropbox"
)

// A large file is not started again because one piece of it went wrong.
func TestOnePieceIsSentAgain(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789"), 30_000)
	for _, how := range []string{flaky.Dropped, flaky.Lost, flaky.TooMany} {
		srv := dropboxfake.New(t)
		f := &flaky.Transport{Base: dropbox.Bearer("t", nil), Nth: 1, How: how,
			Match: func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "append_v2") }}
		s := dropbox.New(&http.Client{Transport: f}, "")
		s.SetEndpoint(srv.URL + "/2")
		s.SimpleUploadLimit, s.ChunkSize, s.RetryPause = 1<<10, 64<<10, 0
		o, err := s.Put(t.Context(), "big.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
		if err != nil || !f.Broke() || o.Size != int64(len(body)) || o.Hashes[dropbox.HashContent] != dropboxfake.ContentHash(body) {
			t.Fatalf("%s: %+v, %v", how, o, err)
		}
	}
}
