package dropbox_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/dropboxfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/dropbox"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

func newStore(srv *dropboxfake.Server, prefix string) *dropbox.Store {
	s := dropbox.New(&http.Client{Transport: dropbox.Bearer("t", nil)}, prefix)
	s.SetEndpoint(srv.URL + "/2")
	return s
}

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider { return newStore(dropboxfake.New(t), "Some/Prefix") })
	providertest.Run(t, func(t *testing.T) provider.Provider { return newStore(dropboxfake.New(t), "") })
}

func TestUploadSessionAndHash(t *testing.T) {
	ctx := context.Background()
	s := newStore(dropboxfake.New(t), "")
	s.SimpleUploadLimit, s.ChunkSize = 1<<10, 64<<10
	body := bytes.Repeat([]byte("0123456789"), 30_000) // 300 KB -> 5 chunks
	for _, size := range []int64{int64(len(body)), -1} {
		o, err := s.Put(ctx, "dir/büyük dosya.bin", bytes.NewReader(body), provider.PutMeta{Size: size})
		if err != nil || o.Size != int64(len(body)) || o.Path != "dir/büyük dosya.bin" {
			t.Fatalf("put(%d) = %+v, %v", size, o, err)
		}
		if o.Hashes[dropbox.HashContent] != dropboxfake.ContentHash(body) {
			t.Fatal("content hash missing")
		}
		rc, _, err := s.Get(ctx, "dir/büyük dosya.bin", nil)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if !bytes.Equal(got, body) {
			t.Fatal("content mismatch")
		}
	}
	if err := s.Delete(ctx, "dir/büyük dosya.bin", "stale"); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("delete with stale rev err = %v", err)
	}
}

func TestChanges(t *testing.T) {
	ctx := context.Background()
	srv := dropboxfake.New(t)
	s, root := newStore(srv, "p"), newStore(srv, "")
	put := func(k string) {
		if _, err := root.Put(ctx, k, strings.NewReader(k), provider.PutMeta{Size: int64(len(k))}); err != nil {
			t.Fatal(err)
		}
	}
	put("p/old")
	cs, tok, err := s.Changes(ctx, "")
	if err != nil || !cs.Reset || tok == "" {
		t.Fatalf("first changes = %+v %q %v", cs, tok, err)
	}
	put("p/a")
	put("p/d/b")
	put("outside")
	if err := root.Delete(ctx, "p/old", ""); err != nil {
		t.Fatal(err)
	}
	cs, tok, err = s.Changes(ctx, tok)
	if err != nil || cs.Reset {
		t.Fatal(cs, err)
	}
	var got []string
	for _, c := range cs.Changes {
		k := c.Object.Path
		if c.Kind == provider.Deleted {
			k = "-" + k
		}
		got = append(got, k)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != "-old,a,d/b" {
		t.Fatalf("changes = %v", got)
	}
	if cs, _, _ := s.Changes(ctx, tok); len(cs.Changes) != 0 {
		t.Fatalf("no-op changes = %+v", cs)
	}
	if cs, tok, err := s.Changes(ctx, "garbage"); err != nil || !cs.Reset || tok == "" {
		t.Fatalf("bad cursor = %+v %q %v", cs, tok, err)
	}
}
