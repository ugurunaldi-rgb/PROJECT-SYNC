package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestConnectionAccess(t *testing.T) {
	srv := setup(t)
	conn := func(prefix string) string {
		name := fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
		if code, body := call(t, srv, "POST", "/api/v1/connections", token, map[string]any{"name": name, "kind": "s3_keys",
			"meta": map[string]string{"region": "us-east-1"}, "secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
			t.Fatalf("create connection: %d %s", code, body)
		}
		t.Cleanup(func() { call(t, srv, "DELETE", "/api/v1/connections/"+name, token, nil) })
		return name
	}
	src, dst, hidden := conn("acc-src"), conn("acc-dst"), conn("acc-hidden")

	email, pw := mkUser(t, "operator")
	op := newBrowser(t, srv)
	loginWithMFA(t, op, email, pw)
	var id int64
	_, raw := call(t, srv, "GET", "/api/v1/users", token, nil)
	var users []struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
	}
	_ = json.Unmarshal(raw, &users)
	for _, u := range users {
		if u.Email == email {
			id = u.ID
		}
	}
	path := fmt.Sprintf("/api/v1/users/%v/access", id)

	// No rights yet: no connections, no browsing.
	if code, body := op.do("GET", "/api/v1/connections", nil); code != 200 || len(body["connections"].([]any)) != 0 {
		t.Fatalf("connections without rights: %d %v", code, body)
	}
	if code, _ := op.do("GET", "/api/v1/connections/"+src+"/browse?path=files", nil); code != 403 {
		t.Fatalf("browse without right: %d", code)
	}
	if code, _ := call(t, srv, "PUT", path, token, []map[string]string{{"connection": src, "level": "admin"}}); code != 400 {
		t.Fatalf("bad level: %d", code)
	}
	if code, _ := call(t, srv, "PUT", path, token, []map[string]string{{"connection": src, "level": "read", "root": "files/../x"}}); code != 400 {
		t.Fatalf("dot-dot root: %d", code)
	}
	code, body := call(t, srv, "PUT", path, token, []map[string]string{
		{"connection": src, "level": "read", "root": "/files/team/"}, {"connection": dst, "level": "write", "root": "files/in"}})
	if code != 200 || !strings.Contains(string(body), `"root":"files/team"`) {
		t.Fatalf("set access: %d %s", code, body)
	}
	if code, _ := op.do("GET", "/api/v1/users/1/access", nil); code != 403 {
		t.Fatalf("operator reads rights: %d", code)
	}

	_, list := op.do("GET", "/api/v1/connections", nil)
	got := fmt.Sprint(list["connections"])
	if strings.Contains(got, hidden) || !strings.Contains(got, "root:files/team") || !strings.Contains(got, "access:write") {
		t.Fatalf("visible connections: %s", got)
	}
	if code, body := op.do("GET", "/api/v1/connections/"+src+"/browse", nil); code != 200 || body["path"] != "files/team" {
		t.Fatalf("browse starts at root: %d %v", code, body)
	}
	for _, p := range []string{"files", "files/teamx", "other"} {
		if code, _ := op.do("GET", "/api/v1/connections/"+src+"/browse?path="+p, nil); code != 403 {
			t.Fatalf("browse outside root %q: %d", p, code)
		}
	}
	if code, _ := op.do("GET", "/api/v1/connections/"+hidden+"/browse?path=files", nil); code != 403 {
		t.Fatalf("browse hidden: %d", code)
	}
	start := func(srcConn, item, dstConn, dstPath string) int {
		code, _ := op.do("POST", "/api/v1/transfers", map[string]any{"source_connection": srcConn, "destination_connection": dstConn,
			"destination_path": dstPath, "items": []map[string]any{{"path": item, "dir": true}}})
		return code
	}
	if c := start(dst, "files/in/a", src, "files/team"); c != 403 {
		t.Fatalf("write into read-only connection: %d", c)
	}
	if c := start(src, "files/other", dst, "files/in"); c != 403 {
		t.Fatalf("copy from outside root: %d", c)
	}
	if c := start(src, "files/team/x", dst, "files/in/sub"); c != 202 {
		t.Fatalf("allowed transfer: %d", c)
	}
	if code, body := op.do("GET", "/api/v1/transfers", nil); code != 200 || len(body["transfers"].([]any)) != 1 {
		t.Fatalf("own transfers: %d %v", code, body)
	}
}
