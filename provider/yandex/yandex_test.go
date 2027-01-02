package yandex

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/provider"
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

// Told to slow down, a question is asked again where it stands: after a large
// upload, giving up on the next step would mean uploading it all again.
func TestAsksAgainWhenToldToWait(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n++; n < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, `{"total_space":10,"used_space":4}`)
	}))
	defer srv.Close()
	old := pause
	pause = time.Millisecond
	defer func() { pause = old }()
	sp, err := New(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "tok"}), srv.URL, "").Space(t.Context())
	if err != nil || sp.Used != 4 || n != 3 {
		t.Fatalf("space = %+v after %d asks, %v", sp, n, err)
	}
}

// The month's upload allowance used up: waiting does not help, so it is not
// tried again, and the words say what happened.
func TestMonthlyUploadLimit(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.WriteHeader(http.StatusLocked)
		io.WriteString(w, `{"error":"DiskUploadTrafficLimitExceeded","reason":"MonthlyUploadTrafficLimitExceeded"}`)
	}))
	defer srv.Close()
	_, err := New(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "tok"}), srv.URL, "").Space(t.Context())
	if err == nil || errors.Is(err, provider.ErrRetryable) || !errors.Is(err, provider.ErrFatal) || err.Error() != "the Yandex monthly upload limit is used up" || n != 1 {
		t.Fatalf("after %d asks: %v", n, err)
	}
}

// A folder with files is removed in the background: the answer says where to
// ask, and the removal is not reported done before it is.
func TestRemoveWaitsUntilGone(t *testing.T) {
	var asked int
	status := "success"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusAccepted)
			json.NewEncoder(w).Encode(map[string]string{"href": srv.URL + "/operations/1"})
			return
		}
		if asked++; asked < 3 {
			io.WriteString(w, `{"status":"in-progress"}`)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": status})
	}))
	defer srv.Close()
	old := poll
	poll = time.Millisecond
	defer func() { poll = old }()
	f := New(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "tok"}), srv.URL, "").fs
	if err := f.Remove(t.Context(), "/d"); err != nil || asked != 3 {
		t.Fatalf("asked %d times, %v", asked, err)
	}
	asked, status = 0, "failed"
	if err := f.Remove(t.Context(), "/d"); err == nil {
		t.Fatal("a failed removal was reported done")
	}
}
