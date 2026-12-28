package api_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/connections"
)

// Google Photos end to end against a made-up Google: connect, pick, look,
// copy to another cloud; nothing can be written to it.
func TestGooglePhotos(t *testing.T) {
	srv := setup(t)
	var google *httptest.Server
	google = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/token":
			io.WriteString(w, `{"access_token":"a","refresh_token":"r","token_type":"Bearer","expires_in":3600}`)
		case r.URL.Path == "/sessions":
			io.WriteString(w, `{"id":"s1","pickerUri":"https://photos.example/pick"}`)
		case r.URL.Path == "/sessions/s1":
			io.WriteString(w, `{"id":"s1","mediaItemsSet":true}`)
		case r.URL.Path == "/mediaItems" && r.URL.Query().Get("sessionId") == "s1":
			fmt.Fprintf(w, `{"mediaItems":[{"id":"1","createTime":"2026-01-01T10:00:00Z","type":"PHOTO","mediaFile":{"baseUrl":"%s/b/1","filename":"IMG.jpg"}}]}`, google.URL)
		case r.URL.Path == "/b/1=d" && r.Header.Get("Authorization") == "Bearer a":
			io.WriteString(w, "the picture")
		default:
			http.NotFound(w, r)
		}
	}))
	defer google.Close()
	testConns.Google = connections.GoogleApp{ClientID: "g-app", ClientSecret: "g-secret", RedirectURL: "https://panel.example/cb"}
	testConns.GoogleTokenURL, testConns.PhotosAPI = google.URL+"/token", google.URL

	b, _ := newAccount(t, srv, "personal")
	code, out := b.do("POST", "/api/v1/connections/oauth/start", map[string]any{"name": "photos", "provider": "google_photos"})
	if code != 200 {
		t.Fatalf("start: %d %v", code, out)
	}
	auth, _ := url.Parse(out["url"].(string))
	if scope := auth.Query().Get("scope"); !strings.HasSuffix(scope, "photospicker.mediaitems.readonly") {
		t.Errorf("scope: %s", scope)
	}
	b.do("GET", "/api/v1/connections/oauth/callback?code=c&state="+url.QueryEscape(auth.Query().Get("state")), nil)

	const base = "/api/v1/connections/photos"
	if code, out := b.do("POST", base+"/picker", nil); code != 200 || out["url"] != "https://photos.example/pick/autoclose" {
		t.Fatalf("pick: %d %v", code, out)
	}
	if code, out := b.do("GET", base+"/picker", nil); code != 200 || out["picked"] != true {
		t.Fatalf("picked: %d %v", code, out)
	}
	if code, out := b.do("GET", base+"/browse?path=", nil); code != 200 || !strings.Contains(fmt.Sprint(out), "IMG.jpg") {
		t.Fatalf("browse: %d %v", code, out)
	}
	_, out = b.do("GET", "/api/v1/connections", nil)
	for _, c := range out["connections"].([]any) {
		if m := c.(map[string]any); m["name"] == "photos" && m["access"] != "read" {
			t.Errorf("access: %v", m["access"])
		}
	}
	folder := fmt.Sprintf("files/p-%d", time.Now().UnixNano())
	if code, _ := b.do("PUT", base+"/upload?path=&name=x.txt", "x"); code != 403 {
		t.Errorf("upload into Google Photos: %d", code)
	}
	item := []map[string]any{{"path": "IMG.jpg"}}
	if code, _ := b.do("POST", "/api/v1/transfers", map[string]any{"source_connection": "drive", "items": []map[string]any{{"path": folder}}, "destination_connection": "photos", "destination_path": ""}); code != 403 {
		t.Errorf("copy into Google Photos: %d", code)
	}
	if code, _ := b.do("POST", "/api/v1/transfers", map[string]any{"source_connection": "photos", "items": item, "destination_connection": "drive", "destination_path": folder, "move": true}); code != 403 {
		t.Errorf("move out of Google Photos: %d", code)
	}
	if code, out := b.do("POST", "/api/v1/transfers", map[string]any{"source_connection": "photos", "items": item, "destination_connection": "drive", "destination_path": folder}); code >= 300 {
		t.Fatalf("copy: %d %v", code, out)
	}
	for i := 0; ; i++ {
		_, out = b.do("GET", "/api/v1/connections/drive/browse?path="+url.QueryEscape(folder), nil)
		if strings.Contains(fmt.Sprint(out), "IMG.jpg") {
			break
		}
		if i == 100 {
			_, h := b.do("GET", "/api/v1/transfers/history", nil)
			t.Fatalf("the photo did not arrive: %v %v", out, h)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
