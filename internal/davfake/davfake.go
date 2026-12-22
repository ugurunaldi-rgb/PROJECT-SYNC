// Package davfake runs an in-process WebDAV server for adapter tests.
package davfake

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/net/webdav"
)

// Server is a running fake; its WebDAV folder is URL.
type Server struct {
	URL, User, Password string
	// Status, when set, is returned for every authorised request.
	Status atomic.Int32
	// Truncate stores uploads as empty files, like servers that mishandle chunked bodies.
	Truncate atomic.Bool
}

// Start serves an empty in-memory tree under /remote.php/webdav (the path has
// a space-free prefix like Nextcloud's). Downloads are redirected to another
// host name without credentials, as Yandex Disk does.
func Start(t testing.TB) *Server {
	t.Helper()
	s := &Server{User: "ali@example.com", Password: "app-pass"}
	const prefix = "/remote.php/webdav"
	h := &webdav.Handler{Prefix: prefix, FileSystem: webdav.NewMemFS(), LockSystem: webdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := strings.CutPrefix(r.URL.Path, "/download"); ok && r.Method == http.MethodGet {
			if r.Header.Get("Authorization") != "" {
				http.Error(w, "password sent to the download host", http.StatusBadRequest)
				return
			}
			r.URL.Path = prefix + p
			h.ServeHTTP(w, r)
			return
		}
		if u, p, _ := r.BasicAuth(); u != s.User || p != s.Password {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if c := s.Status.Load(); c != 0 {
			w.WriteHeader(int(c))
			return
		}
		if r.Method == http.MethodPut {
			if r.ContentLength < 0 {
				w.WriteHeader(http.StatusLengthRequired)
				return
			}
			if s.Truncate.Load() {
				r.Body = http.NoBody
			}
		}
		if r.Method == http.MethodGet {
			if _, err := h.FileSystem.Stat(r.Context(), strings.TrimPrefix(r.URL.Path, prefix)); err == nil {
				u := *r.URL
				u.Path = "/download" + strings.TrimPrefix(r.URL.Path, prefix)
				http.Redirect(w, r, "http://"+strings.Replace(r.Host, "127.0.0.1", "localhost", 1)+u.EscapedPath(), http.StatusFound)
				return
			}
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	s.URL = srv.URL + prefix
	return s
}
