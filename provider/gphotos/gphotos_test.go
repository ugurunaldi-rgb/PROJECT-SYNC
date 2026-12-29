package gphotos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// A video Google is still preparing is asked about again; a failed one is not.
func TestVideoStatus(t *testing.T) {
	var srv *httptest.Server
	status := "PROCESSING"
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sessions/s1":
			io.WriteString(w, `{"mediaItemsSet":true}`)
		case "/mediaItems":
			fmt.Fprintf(w, `{"mediaItems":[{"id":"v","type":"VIDEO","mediaFile":{"baseUrl":"%s/b/v","filename":"v.mp4","mediaFileMetadata":{"videoMetadata":{"processingStatus":%q}}}}]}`, srv.URL, status)
		default:
			io.WriteString(w, "video")
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	s := New(srv.Client(), srv.URL, "s1")
	if _, _, err := s.Get(ctx, "v.mp4", nil); !errors.Is(err, provider.ErrRetryable) {
		t.Fatalf("processing: %v", err)
	}
	status = "READY"
	r, _, err := s.Get(ctx, "v.mp4", nil)
	if err != nil {
		t.Fatalf("ready: %v", err)
	}
	r.Close()
	status = "FAILED"
	if _, _, err := New(srv.Client(), srv.URL, "s1").Get(ctx, "v.mp4", nil); !errors.Is(err, provider.ErrUnsupported) || errors.Is(err, provider.ErrRetryable) {
		t.Errorf("failed: %v", err)
	}
}

// Two pages of picked items, two of them with the same name, and a video.
func TestPicked(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		media := func(id, day, kind, file string) string {
			return fmt.Sprintf(`{"id":%q,"createTime":"2026-01-%sT10:00:00Z","type":%q,"mediaFile":{"baseUrl":"%s/b/%s","filename":%q}}`, id, day, kind, srv.URL, id, file)
		}
		switch {
		case r.URL.Path == "/sessions/s1":
			io.WriteString(w, `{"mediaItemsSet":true}`)
		case r.URL.Path == "/sessions/open":
			io.WriteString(w, `{"mediaItemsSet":false}`)
		case r.URL.Path == "/mediaItems" && r.URL.Query().Get("sessionId") != "s1":
			http.Error(w, "not picked", http.StatusBadRequest)
		case r.URL.Path == "/mediaItems" && r.URL.Query().Get("pageToken") == "":
			fmt.Fprintf(w, `{"mediaItems":[%s],"nextPageToken":"2"}`, media("b", "02", "PHOTO", "IMG.jpg"))
		case r.URL.Path == "/mediaItems":
			fmt.Fprintf(w, `{"mediaItems":[%s,%s]}`, media("a", "01", "PHOTO", "IMG.jpg"), media("v", "03", "VIDEO", "a/b.mp4"))
		case strings.HasPrefix(r.URL.Path, "/b/"):
			io.WriteString(w, r.URL.Path)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	s := New(srv.Client(), srv.URL, "s1")
	list, err := provider.ListDir(ctx, s, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, o := range list {
		names = append(names, o.Path)
		if o.Size != -1 {
			t.Errorf("size of %s: %d", o.Path, o.Size)
		}
	}
	if got := strings.Join(names, "|"); got != "IMG.jpg|IMG (2).jpg|a_b.mp4" {
		t.Fatalf("names: %s", got)
	}
	for p, want := range map[string]string{"IMG.jpg": "/b/a=d", "IMG (2).jpg": "/b/b=d", "a_b.mp4": "/b/v=dv"} {
		r, o, err := s.Get(ctx, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		if o.Size != int64(len(want)) {
			t.Errorf("%s: size %d with the download", p, o.Size)
		}
		b, _ := io.ReadAll(r)
		r.Close()
		if string(b) != want {
			t.Errorf("%s: %s, want %s", p, b, want)
		}
	}
	// A server that sends the whole file for a part is refused.
	if _, _, err := s.Get(ctx, "IMG.jpg", &provider.Range{Offset: 2}); err == nil {
		t.Error("whole file taken for a part")
	}
	if _, err := s.Stat(ctx, "nothing"); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("unknown name: %v", err)
	}
	// never picked, picker closed without picking, session forgotten
	for _, session := range []string{"", "open", "gone"} {
		if list, err := provider.ListDir(ctx, New(srv.Client(), srv.URL, session), ""); err != nil || len(list) != 0 {
			t.Errorf("session %q: %v %v", session, list, err)
		}
	}
}
