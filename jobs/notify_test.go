package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTransition(t *testing.T) {
	for _, c := range []struct{ prev, cur, want string }{
		{"", "error", "run_failed"}, {"ok", "error", "run_failed"}, {"error", "error", ""},
		{"error", "ok", "run_recovered"}, {"ok", "ok", ""}, {"", "ok", ""},
	} {
		if got := transition(c.prev, c.cur); got != c.want {
			t.Errorf("%q->%q: got %q want %q", c.prev, c.cur, got, c.want)
		}
	}
}

func TestWebhook(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type %q", r.Header.Get("Content-Type"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
	}))
	defer srv.Close()
	e := Event{Event: "run_failed", PairID: 7, PairName: "yedek", Src: "onedrive://me/a/", Dst: "s3://b/", Error: "boom"}
	if err := (Webhook{URL: srv.URL}).Notify(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if got["event"] != "run_failed" || got["pair_id"] != float64(7) || got["error"] != "boom" ||
		!strings.Contains(got["text"].(string), "yedek") || got["content"] != got["text"] {
		t.Fatalf("payload %v", got)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()
	if err := (Webhook{URL: bad.URL}).Notify(context.Background(), e); err == nil {
		t.Fatal("want error on HTTP 500")
	}
}
