package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestConnections(t *testing.T) {
	srv := setup(t)
	name := fmt.Sprintf("conn-%d", time.Now().UnixNano())
	const secret = "very-secret-value-123"
	s3conn := map[string]any{"name": name, "kind": "s3_keys", "meta": map[string]string{"region": "eu-west-1"},
		"secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": secret}}

	for _, bad := range []map[string]any{
		{"name": name, "kind": "s3_keys", "secret": map[string]string{"access_key_id": "a"}},
		{"name": "../x", "kind": "s3_keys", "secret": map[string]string{"access_key_id": "a", "secret_access_key": "b"}},
		{"name": name, "kind": "s3_keys", "secret": map[string]string{"password": secret}},
		{"name": name, "kind": "onedrive_oauth"},
	} {
		code, body := call(t, srv, "POST", "/api/v1/connections", token, bad)
		if code != 400 || strings.Contains(string(body), secret) {
			t.Fatalf("invalid %v: %d %s", bad, code, body)
		}
	}
	code, body := call(t, srv, "POST", "/api/v1/connections", token, s3conn)
	if code != 201 || strings.Contains(string(body), secret) || !strings.Contains(string(body), `"account":"AKIA…0000"`) {
		t.Fatalf("create: %d %s", code, body)
	}
	t.Cleanup(func() { call(t, srv, "DELETE", "/api/v1/connections/"+name, token, nil) })
	if code, _ := call(t, srv, "POST", "/api/v1/connections/"+name+"/check", token, nil); code != 400 {
		t.Fatalf("check of key connection: %d", code)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/connections/nope-missing/check", token, nil); code != 404 {
		t.Fatalf("check of missing connection: %d", code)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/connections/oauth/start", token, map[string]any{"name": name, "reconnect": true}); code != 400 {
		t.Fatalf("reconnect of key connection: %d", code)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/connections", token, s3conn); code != 409 {
		t.Fatalf("duplicate: %d", code)
	}

	// Pairs reference connections by name, only for matching schemes.
	pair := fmt.Sprintf("conn-pair-%d", time.Now().UnixNano())
	if code, body := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": pair, "source": "/tmp/s",
		"destination": "/tmp/d", "destination_connection": name}); code != 400 || !strings.Contains(string(body), "s3://") {
		t.Fatalf("scheme mismatch: %d %s", code, body)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": pair, "source": "/tmp/s",
		"destination": "s3://b/x", "destination_connection": "nope"}); code != 400 {
		t.Fatalf("unknown connection: %d", code)
	}
	code, body = call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": pair, "source": "/tmp/s",
		"destination": "s3://b/x", "destination_connection": name})
	if code != 201 || !strings.Contains(string(body), `"destination_connection":"`+name+`"`) {
		t.Fatalf("pair with connection: %d %s", code, body)
	}
	var list struct {
		Connections []struct {
			Name   string   `json:"name"`
			UsedBy []string `json:"used_by"`
		} `json:"connections"`
		SignIn bool `json:"microsoft_sign_in"`
	}
	code, body = call(t, srv, "GET", "/api/v1/connections", token, nil)
	if err := json.Unmarshal(body, &list); code != 200 || err != nil || !list.SignIn || strings.Contains(string(body), secret) {
		t.Fatalf("list: %d %s", code, body)
	}
	found := false
	for _, c := range list.Connections {
		found = found || (c.Name == name && len(c.UsedBy) == 1 && c.UsedBy[0] == pair)
	}
	if !found {
		t.Fatalf("connection not listed with its pair: %s", body)
	}
	if code, _ := call(t, srv, "DELETE", "/api/v1/connections/"+name, token, nil); code != 409 {
		t.Fatalf("delete in use: %d", code)
	}
	if code, _ := call(t, srv, "DELETE", "/api/v1/pairs/"+pair, token, nil); code != 204 {
		t.Fatal("delete pair")
	}
	if code, _ := call(t, srv, "DELETE", "/api/v1/connections/"+name, token, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
}

func TestOAuthStartAndCallback(t *testing.T) {
	srv := setup(t)
	name := fmt.Sprintf("ms-%d", time.Now().UnixNano())
	code, body := call(t, srv, "POST", "/api/v1/connections/oauth/start", token, map[string]string{"name": name})
	var out struct{ URL string }
	if err := json.Unmarshal(body, &out); code != 200 || err != nil {
		t.Fatalf("start: %d %s", code, body)
	}
	u, _ := url.Parse(out.URL)
	state := u.Query().Get("state")
	if state == "" || u.Query().Get("code_challenge") == "" {
		t.Fatalf("authorize URL: %s", out.URL)
	}
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(q string) string {
		resp, err := noFollow.Get(srv.URL + "/api/v1/connections/oauth/callback?" + q)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("callback status %d", resp.StatusCode)
		}
		return resp.Header.Get("Location")
	}
	if loc := get("state=forged&code=x"); !strings.HasPrefix(loc, "/?tab=connections&conn_error=") {
		t.Fatalf("forged state: %s", loc)
	}
	// The user declined at Microsoft: the state is consumed and cannot be used later.
	if loc := get("state=" + url.QueryEscape(state) + "&error=access_denied"); !strings.Contains(loc, "access_denied") {
		t.Fatalf("declined: %s", loc)
	}
	if loc := get("state=" + url.QueryEscape(state) + "&code=x"); !strings.Contains(loc, "expired") {
		t.Fatalf("state reused: %s", loc)
	}
	// Google sign-in is not configured on this server; unknown providers are rejected.
	if code, body := call(t, srv, "POST", "/api/v1/connections/oauth/start", token,
		map[string]string{"name": name + "-g", "provider": "google"}); code != http.StatusServiceUnavailable {
		t.Fatalf("google start: %d %s", code, body)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/connections/oauth/start", token,
		map[string]string{"name": name + "-x", "provider": "dropbox"}); code != http.StatusBadRequest {
		t.Fatalf("unknown provider: %d", code)
	}
}
