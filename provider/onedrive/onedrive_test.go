package onedrive_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/graphfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/onedrive"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

func tok(context.Context) (string, error) { return graphfake.Token, nil }

func newStore(t *testing.T, prefix string) (*onedrive.Store, *graphfake.Server) {
	srv := graphfake.New(t)
	return onedrive.New(nil, srv.URL, prefix, tok), srv
}

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		s, _ := newStore(t, "some/prefix")
		return s
	})
}

func TestUploadSession(t *testing.T) {
	ctx := context.Background()
	s, _ := newStore(t, "")
	s.SimpleUploadLimit, s.ChunkSize = 1<<10, 320<<10
	body := bytes.Repeat([]byte("0123456789"), 100_000) // ~1 MB -> 4 chunks
	o, err := s.Put(ctx, "dir/big.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
	if err != nil || o.Size != int64(len(body)) {
		t.Fatalf("put = %+v, %v", o, err)
	}
	rc, _, err := s.Get(ctx, "dir/big.bin", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, body) {
		t.Fatal("content mismatch")
	}
	// Unknown size above the single-request limit is refused rather than staged on disk.
	if _, err := s.Put(ctx, "x", bytes.NewReader(body), provider.PutMeta{Size: -1}); !errors.Is(err, provider.ErrUnsupported) {
		t.Fatalf("unknown-size large put err = %v", err)
	}
}

func TestDelta(t *testing.T) {
	ctx := context.Background()
	s, _ := newStore(t, "p")
	other := onedrive.New(nil, strings.TrimSuffix(s.DriveURL(), "/"), "", tok)
	put := func(k string) {
		if _, err := s.Put(ctx, k, strings.NewReader(k), provider.PutMeta{Size: int64(len(k))}); err != nil {
			t.Fatal(err)
		}
	}
	put("a")
	put("d/b")
	if _, err := other.Put(ctx, "outside", strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
		t.Fatal(err)
	}
	cs, token, err := s.Changes(ctx, "")
	if err != nil || token == "" {
		t.Fatalf("initial delta: %v %q", err, token)
	}
	if got := paths(cs); got != "+a,+d/b" {
		t.Fatalf("initial = %s", got)
	}
	put("c")
	b, _ := s.Stat(ctx, "d/b")
	if err := s.Delete(ctx, "d/b", ""); err != nil {
		t.Fatal(err)
	}
	cs, token2, err := s.Changes(ctx, token)
	if err != nil || token2 == token {
		t.Fatalf("delta: %v", err)
	}
	if got := paths(cs); got != "+c,-"+b.ID {
		t.Fatalf("incremental = %s", got)
	}
	cs, _, err = s.Changes(ctx, s.DriveURL()+"/root/delta?token=gone")
	if err != nil || !cs.Reset {
		t.Fatalf("gone token: %+v %v", cs, err)
	}
}

func paths(cs provider.ChangeSet) string {
	var out []string
	for _, c := range cs.Changes {
		switch c.Kind {
		case provider.Upsert:
			out = append(out, "+"+c.Object.Path)
		case provider.Deleted:
			out = append(out, "-"+c.Object.ID)
		}
	}
	return strings.Join(out, ",")
}

// Graph tells what lies in the recycle bin along with the quota.
func TestSpaceShowsTheRecycleBin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"quota":{"used":70,"total":100,"deleted":20}}`)
	}))
	defer srv.Close()
	sp, err := onedrive.New(nil, srv.URL, "", tok).Space(context.Background())
	if err != nil || sp != (provider.Space{Used: 70, Total: 100, Trash: 20}) {
		t.Fatalf("space = %+v, %v", sp, err)
	}
}

// cutOnce drops one chunk on the way, as Graph does with a CANCEL.
type cutOnce struct{ sent []string }

func (c *cutOnce) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/upload/") {
		if c.sent = append(c.sent, r.Header.Get("Content-Range")); len(c.sent) == 2 {
			return nil, errors.New("stream error: CANCEL; received from peer")
		}
	}
	return http.DefaultTransport.RoundTrip(r)
}

// A dropped piece is sent again: the upload goes on from where it stopped.
func TestUploadSessionGoesOnAfterADroppedPiece(t *testing.T) {
	ctx := context.Background()
	srv := graphfake.New(t)
	cut := &cutOnce{}
	s := onedrive.New(&http.Client{Transport: cut}, srv.URL, "", tok)
	s.RetryPause = time.Millisecond
	s.SimpleUploadLimit, s.ChunkSize = 1<<10, 320<<10
	body := bytes.Repeat([]byte("0123456789"), 100_000)
	o, err := s.Put(ctx, "big.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
	if err != nil || o.Size != int64(len(body)) {
		t.Fatalf("put = %+v, %v", o, err)
	}
	// the dropped piece once more, and the first one not again
	if len(cut.sent) < 3 || cut.sent[2] != cut.sent[1] || cut.sent[0] == cut.sent[1] {
		t.Fatalf("pieces sent = %q", cut.sent)
	}
	rc, _, err := s.Get(ctx, "big.bin", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, body) {
		t.Fatal("content mismatch")
	}
}

// lost delivers the n-th piece and then drops its answer; deaf also drops the
// question of what has arrived.
type lost struct {
	n, seen int
	deaf    bool
}

func (l *lost) RoundTrip(r *http.Request) (*http.Response, error) {
	chunk := strings.HasPrefix(r.URL.Path, "/upload/")
	if chunk && r.Method == http.MethodGet && l.deaf {
		return nil, errors.New("connection reset")
	}
	resp, err := http.DefaultTransport.RoundTrip(r)
	if chunk && r.Method == http.MethodPut {
		if l.seen++; l.seen == l.n && err == nil {
			resp.Body.Close()
			return nil, errors.New("connection reset")
		}
	}
	return resp, err
}

// A piece that arrived although its answer did not is never a final failure.
func TestUploadSessionWithALostAnswer(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789"), 200_000) // 4 pieces of 640 KiB
	for _, c := range []struct {
		name  string
		cut   lost
		again bool // the file may have to be sent again, but must be retryable
	}{
		{name: "middle", cut: lost{n: 2}},
		{name: "middle, deaf", cut: lost{n: 2, deaf: true}, again: true},
		{name: "last", cut: lost{n: 4}, again: true},
	} {
		srv := graphfake.New(t)
		s := onedrive.New(&http.Client{Transport: &c.cut}, srv.URL, "", tok)
		s.SimpleUploadLimit, s.ChunkSize, s.RetryPause = 1<<10, 320<<10, time.Millisecond
		_, err := s.Put(context.Background(), "big.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
		if c.again && errors.Is(err, provider.ErrRetryable) {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v (retryable %v)", c.name, err, errors.Is(err, provider.ErrRetryable))
		}
	}
}
