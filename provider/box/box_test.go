package box_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/boxfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/box"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

func newStore(srv *boxfake.Server, prefix string) *box.Store {
	s := box.New(&http.Client{Transport: box.Bearer("t", nil)}, "0", prefix)
	s.SetEndpoint(srv.URL)
	return s
}

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider { return newStore(boxfake.New(t), "Some/Prefix") })
	providertest.Run(t, func(t *testing.T) provider.Provider { return newStore(boxfake.New(t), "") })
}

func TestChunkedUpload(t *testing.T) {
	ctx := context.Background()
	s := newStore(boxfake.New(t), "")
	s.SimpleUploadLimit = 1 << 10
	body := bytes.Repeat([]byte("0123456789"), 30_000) // 300 KB -> 5 parts of 64 KiB
	for i := 0; i < 2; i++ {                           // new file, then a new version
		o, err := s.Put(ctx, "dir/büyük.bin", bytes.NewReader(body), provider.PutMeta{Size: int64(len(body))})
		if err != nil || o.Size != int64(len(body)) || o.Hashes[provider.HashSHA1] == "" {
			t.Fatalf("put %d = %+v, %v", i, o, err)
		}
		rc, _, err := s.Get(ctx, "dir/büyük.bin", nil)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if !bytes.Equal(got, body) {
			t.Fatal("content mismatch")
		}
	}
	if err := s.Delete(ctx, "dir/büyük.bin", "stale"); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("delete with stale etag err = %v", err)
	}
}

// Box can report nothing used while files are there: the root folder knows.
func TestSpaceWhenBoxReportsNothingUsed(t *testing.T) {
	ctx := context.Background()
	s := newStore(boxfake.New(t), "")
	if _, err := s.Put(ctx, "dir/a.txt", strings.NewReader("hello"), provider.PutMeta{Size: 5}); err != nil {
		t.Fatal(err)
	}
	sp, err := s.Space(ctx)
	if err != nil || sp.Used != 5 || sp.Total != 1<<30 {
		t.Fatalf("space = %+v, %v", sp, err)
	}
}
