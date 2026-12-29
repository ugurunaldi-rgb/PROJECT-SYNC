package yandex

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

// A folder is listed and a file read, and only the API is told the sign-in.
func TestListAndOpen(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/api/resources":
			if auth != "OAuth tok" || r.URL.Query().Get("path") != "disk:/docs" {
				t.Errorf("list: %q %q", auth, r.URL.Query().Get("path"))
			}
			json.NewEncoder(w).Encode(map[string]any{"type": "dir", "_embedded": map[string]any{"total": 1,
				"items": []map[string]any{{"name": "a.txt", "type": "file", "size": 5, "md5": "x"}}}})
		case "/api/resources/download":
			json.NewEncoder(w).Encode(map[string]string{"href": srv.URL + "/bytes"})
		case "/bytes":
			if auth != "" {
				t.Error("the sign-in went to the file host")
			}
			io.WriteString(w, "hello")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := New(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "tok"}), srv.URL+"/api", "docs")
	objs, err := s.ListDir(t.Context(), "")
	if err != nil || len(objs) != 1 || !strings.HasSuffix(objs[0].Path, "a.txt") || objs[0].Size != 5 {
		t.Fatalf("%v %v", objs, err)
	}
	f := s.fs
	rc, err := f.Open(t.Context(), "/docs/a.txt", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if b, _ := io.ReadAll(rc); string(b) != "hello" {
		t.Fatalf("%q", b)
	}
}
