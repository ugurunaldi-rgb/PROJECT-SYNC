package api

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// slowTree lists two pages; the second comes only when released.
type slowTree struct {
	provider.Provider
	release chan struct{}
}

func (s slowTree) List(ctx context.Context, _, cursor string) (provider.Page, error) {
	if cursor == "" {
		return provider.Page{Objects: []provider.Object{{Path: "d/a.txt", Size: 3}}, NextCursor: "2"}, nil
	}
	select {
	case <-s.release:
	case <-ctx.Done():
		return provider.Page{}, ctx.Err()
	}
	return provider.Page{Objects: []provider.Object{{Path: "d/b.txt", Size: 3}}}, nil
}

func (s slowTree) Get(context.Context, string, *provider.Range) (io.ReadCloser, provider.Object, error) {
	return io.NopCloser(strings.NewReader("abc")), provider.Object{Size: 3}, nil
}

// A phone gives a download up when nothing comes for a while, and a large
// folder takes long to list: its first files are sent before the rest is known.
func TestZipStartsBeforeListingEnds(t *testing.T) {
	src := slowTree{release: make(chan struct{})}
	done := make(chan int64, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first, err := src.List(r.Context(), "d/", "")
		if err != nil {
			t.Error(err)
		}
		_, files, err := zipTree(r.Context(), w, src, "d/", first, 1<<30)
		if err != nil {
			t.Error(err)
		}
		done <- files
	}))
	defer srv.Close()
	res, err := (&http.Client{Timeout: 5 * time.Second}).Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	head := make([]byte, 30)
	if _, err := io.ReadFull(res.Body, head); err != nil {
		t.Fatalf("nothing arrived while listing: %v", err)
	}
	close(src.release)
	rest, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	all := append(head, rest...)
	z, err := zip.NewReader(bytes.NewReader(all), int64(len(all)))
	if err != nil || len(z.File) != 2 || z.File[0].Name != "a.txt" || <-done != 2 {
		t.Fatalf("zip = %v, %v", z, err)
	}
}
