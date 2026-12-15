package api_test

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A write by one client reaches the tenant's open event streams; other
// tenants' announcements do not.
func TestEventsStream(t *testing.T) {
	srv := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); resp.StatusCode != 200 || ct != "text/event-stream" {
		t.Fatalf("status %d, content type %q", resp.StatusCode, ct)
	}
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				lines <- d
			}
		}
		close(lines)
	}()
	next := func() string {
		select {
		case d, ok := <-lines:
			if !ok {
				t.Fatal("stream ended")
			}
			return d
		case <-ctx.Done():
			t.Fatal("no event")
		}
		return ""
	}
	if got := next(); got != "*" { // the hub is listening
		t.Fatalf("first event %q, want *", got)
	}
	if err := testDB.Notify(ctx, 999, "pairs"); err != nil { // another tenant
		t.Fatal(err)
	}
	if code, body := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": "ev", "source": "mem://a/", "destination": "mem://b/"}); code != 201 {
		t.Fatalf("create pair: %d %s", code, body)
	}
	if got := next(); got != "pairs" {
		t.Fatalf("event %q, want pairs", got)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/pairs/ev/preview", token, nil); code == 0 {
		t.Fatal("preview")
	}
	if code, _ := call(t, srv, "DELETE", "/api/v1/pairs/ev", token, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if got := next(); got != "pairs" { // the preview announced nothing
		t.Fatalf("event %q, want pairs", got)
	}
}
