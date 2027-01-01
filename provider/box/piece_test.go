package box_test

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/boxfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/flaky"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/box"
)

// A large file is not started again because one piece of it went wrong.
func TestOnePieceIsSentAgain(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789"), 30_000)
	for _, how := range []string{flaky.Dropped, flaky.Lost, flaky.TooMany} {
		srv := boxfake.New(t)
		f := &flaky.Transport{Base: box.Bearer("t", nil), Nth: 2, How: how, Match: func(r *http.Request) bool {
			return r.Method == http.MethodPut && strings.Contains(r.URL.Path, "upload_sessions/")
		}}
		s := box.New(&http.Client{Transport: f}, "0", "")
		s.SetEndpoint(srv.URL)
		s.SimpleUploadLimit, s.RetryPause = 1<<10, 0
		o, err := s.Put(t.Context(), "big.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
		if err != nil || !f.Broke() || o.Size != int64(len(body)) {
			t.Fatalf("%s: %+v, %v", how, o, err)
		}
		rc, _, err := s.Get(t.Context(), "big.bin", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(rc); !bytes.Equal(got, body) {
			t.Fatalf("%s: content mismatch", how)
		}
		rc.Close()
	}
}
