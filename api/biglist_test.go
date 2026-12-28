package api_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// "Gather my photos" sends up to 1000 paths in one request.
func TestThousandPathsFit(t *testing.T) {
	srv := setup(t)
	conn := fmt.Sprintf("big-%d", time.Now().UnixNano())
	code, body := call(t, srv, "POST", "/api/v1/connections", token, map[string]any{"name": conn, "kind": "s3_keys",
		"meta": map[string]string{"region": "us-east-1"}, "secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}})
	if code != 201 {
		t.Fatalf("create connection: %d %s", code, body)
	}
	t.Cleanup(func() { call(t, srv, "DELETE", "/api/v1/connections/"+conn, token, nil) })
	items := make([]map[string]any, 1000)
	for i := range items {
		items[i] = map[string]any{"path": fmt.Sprintf("files/Pictures/Camera Roll/2026/%s/IMG_%04d.jpg", strings.Repeat("x", 40), i)}
	}
	for _, route := range []string{"/api/v1/transfers/clashes", "/api/v1/transfers"} {
		code, body := call(t, srv, "POST", route, token, map[string]any{"source_connection": "nope", "destination_connection": conn,
			"destination_path": "files/out", "items": items})
		if strings.Contains(string(body), "invalid JSON") {
			t.Fatalf("%s: %d %s", route, code, body)
		}
	}
}
