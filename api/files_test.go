package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestBrowseAndTransfer(t *testing.T) {
	srv := setup(t)
	conn := func(prefix string) string {
		name := fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
		code, body := call(t, srv, "POST", "/api/v1/connections", token, map[string]any{"name": name, "kind": "s3_keys",
			"meta": map[string]string{"region": "us-east-1"}, "secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}})
		if code != 201 {
			t.Fatalf("create connection: %d %s", code, body)
		}
		t.Cleanup(func() { call(t, srv, "DELETE", "/api/v1/connections/"+name, token, nil) })
		return name
	}
	a, b := conn("src"), conn("dst")
	stamp := fmt.Sprint(time.Now().UnixNano())
	if code, body := call(t, srv, "GET", "/api/v1/connections/"+a+"/browse?path=files/"+stamp, token, nil); code != 200 || !strings.Contains(string(body), `"entries":[]`) {
		t.Fatalf("browse empty: %d %s", code, body)
	}
	if code, body := call(t, srv, "GET", "/api/v1/connections/"+a+"/size?path=files/"+stamp, token, nil); code != 200 || !strings.Contains(string(body), `"bytes":0`) {
		t.Fatalf("size empty: %d %s", code, body)
	}
	if code, body := call(t, srv, "GET", "/api/v1/connections/"+a+"/space", token, nil); code != 200 || !strings.Contains(string(body), `"known":false`) {
		t.Fatalf("space of S3: %d %s", code, body)
	}
	if code, _ := call(t, srv, "GET", "/api/v1/connections/nope-x/browse", token, nil); code != 404 {
		t.Fatalf("browse missing connection: %d", code)
	}
	if code, body := call(t, srv, "POST", "/api/v1/transfers", token, map[string]any{"source_connection": a, "destination_connection": b,
		"destination_path": "files/out", "items": []any{}}); code != 400 {
		t.Fatalf("empty transfer: %d %s", code, body)
	}
	if code, body := call(t, srv, "POST", "/api/v1/transfers", token, map[string]any{"source_connection": a, "destination_connection": b,
		"destination_path": "", "items": []map[string]any{{"path": "files/x"}}}); code != 400 {
		t.Fatalf("drop on bucket list: %d %s", code, body)
	}
	code, body := call(t, srv, "POST", "/api/v1/transfers", token, map[string]any{"source_connection": a, "destination_connection": b,
		"destination_path": "files/out-" + stamp, "items": []map[string]any{{"path": "files/missing-" + stamp, "dir": true}}})
	if code != 202 {
		t.Fatalf("start: %d %s", code, body)
	}
	var st struct {
		ID    string `json:"id"`
		State string `json:"state"`
	}
	_ = json.Unmarshal(body, &st)
	for range 200 {
		_, body = call(t, srv, "GET", "/api/v1/transfers", token, nil)
		if strings.Contains(string(body), `"id":"`+st.ID+`","request"`) && strings.Contains(string(body), `"finished"`) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(string(body), `"state":"done"`) {
		t.Fatalf("transfers: %s", body)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/transfers/nope/cancel", token, nil); code != 404 {
		t.Fatalf("cancel missing: %d", code)
	}
}
