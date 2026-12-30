package webdav_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/davfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
	"github.com/ugurunaldi-rgb/project-sync/provider/webdav"
)

func cfg(s *davfake.Server) webdav.Config {
	return webdav.Config{URL: s.URL, User: s.User, Password: s.Password, AllowPrivate: true}
}

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		st, err := webdav.Open(cfg(davfake.Start(t)), "/data")
		if err != nil {
			t.Fatal(err)
		}
		return st
	})
}

func TestNamesNeedingEscapes(t *testing.T) {
	st, _ := webdav.Open(cfg(davfake.Start(t)), "/Yedek klasörü")
	ctx := context.Background()
	key := "Şubat 100%/a+b #1?.txt"
	if _, err := st.Put(ctx, key, strings.NewReader("merhaba"), provider.PutMeta{Size: 7}); err != nil {
		t.Fatal(err)
	}
	rc, o, err := st.Get(ctx, key, &provider.Range{Offset: 3})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "haba" || o.Size != 7 {
		t.Fatalf("got %q, %+v", b, o)
	}
	page, err := st.List(ctx, "", "")
	if err != nil || len(page.Objects) != 1 || page.Objects[0].Path != key {
		t.Fatalf("list = %+v, %v", page, err)
	}
}

// A server that stores a wrong size must not count as a successful copy, and
// the old file must survive.
func TestShortUploadIsRefused(t *testing.T) {
	s := davfake.Start(t)
	st, _ := webdav.Open(cfg(s), "/")
	ctx := context.Background()
	if _, err := st.Put(ctx, "f", strings.NewReader("old"), provider.PutMeta{Size: 3}); err != nil {
		t.Fatal(err)
	}
	s.Truncate.Store(true)
	if _, err := st.Put(ctx, "f", strings.NewReader("newer"), provider.PutMeta{Size: 5}); !errors.Is(err, provider.ErrRetryable) {
		t.Fatalf("err = %v", err)
	}
	page, err := st.List(ctx, "", "")
	if err != nil || len(page.Objects) != 1 || page.Objects[0].Size != 3 {
		t.Fatalf("after failed upload: %+v, %v", page, err)
	}
}

// A server answers 207 when some of what was in the folder stayed.
func TestPartlyErasedFolderIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		if r.Method == "PROPFIND" {
			_, _ = io.WriteString(w, `<D:multistatus xmlns:D="DAV:"><D:response><D:href>/a/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`)
		}
	}))
	defer srv.Close()
	s, err := webdav.Open(webdav.Config{URL: srv.URL, User: "u", Password: "p", AllowPrivate: true}, "/")
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.Erase(context.Background(), s, "a"); err == nil {
		t.Fatal("reported as deleted")
	}
}

func TestErrors(t *testing.T) {
	s := davfake.Start(t)
	ctx := context.Background()
	bad := cfg(s)
	bad.Password = "wrong"
	if err := webdav.Check(ctx, bad, "/"); !errors.Is(err, provider.ErrAuthExpired) {
		t.Fatalf("bad password: %v", err)
	}
	st, _ := webdav.Open(cfg(s), "/")
	for code, want := range map[int32]error{429: provider.ErrRetryable, 503: provider.ErrRetryable, 507: provider.ErrFatal,
		402: provider.ErrFatal, 403: provider.ErrFatal, 412: provider.ErrConflict} {
		s.Status.Store(code)
		if _, err := st.Stat(ctx, "x"); !errors.Is(err, want) {
			t.Errorf("%d: %v", code, err)
		}
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html>") }))
	defer web.Close()
	if err := webdav.Check(ctx, webdav.Config{URL: web.URL, AllowPrivate: true}, "/"); err == nil {
		t.Error("a web page passed as a WebDAV folder")
	}
}

func TestAddressRules(t *testing.T) {
	s := davfake.Start(t)
	c := cfg(s)
	c.AllowPrivate = false
	if _, err := webdav.Open(c, "/"); err == nil {
		t.Error("plain http accepted")
	}
	c.URL = strings.Replace(s.URL, "http://", "https://", 1)
	if err := webdav.Check(context.Background(), c, "/"); !errors.Is(err, netguard.ErrPrivate) {
		t.Errorf("loopback: %v", err)
	}
}

func TestSpace(t *testing.T) {
	body := `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/</D:href><D:propstat><D:prop>
<D:quota-used-bytes>40</D:quota-used-bytes><D:quota-available-bytes>60</D:quota-available-bytes></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, body)
	}))
	defer srv.Close()
	st, _ := webdav.Open(webdav.Config{URL: srv.URL, AllowPrivate: true}, "/")
	if sp, err := st.Space(context.Background()); err != nil || sp.Used != 40 || sp.Total != 100 {
		t.Fatalf("space = %+v, %v", sp, err)
	}
	st, _ = webdav.Open(cfg(davfake.Start(t)), "/")
	if _, err := st.Space(context.Background()); !errors.Is(err, provider.ErrUnsupported) {
		t.Fatalf("no quota: %v", err)
	}
}
