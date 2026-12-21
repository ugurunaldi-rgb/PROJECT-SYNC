package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

func TestUsage(t *testing.T) {
	srv := setup(t)
	ctx := context.Background()
	name := fmt.Sprintf("usage-%d", time.Now().UnixNano())
	p, err := testDB.Pair(ctx, name, "onedrive://me/", "s3://b")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testDB.DeletePair(ctx, p.ID) })
	if err := p.Meter(ctx, nil); err != nil {
		t.Fatal(err)
	}
	type total struct {
		PairName string `json:"pair_name"`
		Runs     int64  `json:"runs"`
		Bytes    int64  `json:"bytes"`
	}
	var out struct {
		Month string  `json:"month"`
		Total total   `json:"total"`
		Pairs []total `json:"pairs"`
	}
	get := func(q string) int {
		code, body := call(t, srv, "GET", "/api/v1/usage"+q, token, nil)
		out.Pairs = nil
		if code == 200 {
			if err := json.Unmarshal(body, &out); err != nil {
				t.Fatal(err)
			}
		}
		return code
	}
	if code := get("?month=2026-13"); code != 400 {
		t.Fatalf("bad month: %d", code)
	}
	if code := get("?month=2000-01"); code != 200 || out.Month != "2000-01" || out.Total.Runs != 0 || len(out.Pairs) != 0 {
		t.Fatalf("empty month: %d %+v", code, out)
	}
	recordBytes(t, p, 4096)
	if code := get(""); code != 200 || out.Month != time.Now().UTC().Format("2006-01") || out.Total.Bytes < 4096 {
		t.Fatalf("current month: %d %+v", code, out)
	}
	for _, r := range out.Pairs {
		if r.PairName == name && r.Bytes == 4096 && r.Runs == 1 {
			return
		}
	}
	t.Fatalf("pair %s missing: %+v", name, out.Pairs)
}

func recordBytes(t *testing.T, p *pgstate.Pair, n int64) {
	t.Helper()
	if err := p.RecordUsage(context.Background(), pgstate.Usage{Bytes: n, Copied: 1, Mode: "full"}); err != nil {
		t.Fatal(err)
	}
}

// Signed-up accounts share a monthly volume; the server's own account has none.
func TestFairUse(t *testing.T) {
	srv := setup(t)
	ctx := context.Background()
	testDB.FreeBytes = 1000
	t.Cleanup(func() { testDB.FreeBytes = 0 })
	b := newBrowser(t, srv)
	email := fmt.Sprintf("fair-%d@example.com", time.Now().UnixNano())
	if code, me := b.do("POST", "/api/v1/auth/signup", map[string]any{"email": email, "password": "a long enough password"}); code != 200 {
		t.Fatalf("signup: %d %v", code, me)
	}
	var org int64
	if err := testDB.Pool().QueryRow(ctx, `SELECT org_id FROM users WHERE email = $1`, email).Scan(&org); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		if code, body := b.do("POST", "/api/v1/connections", map[string]any{"name": name, "kind": "s3_keys",
			"secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
			t.Fatalf("create: %d %v", code, body)
		}
	}
	allowance := func() map[string]any {
		_, u := b.do("GET", "/api/v1/usage", nil)
		a, _ := u["allowance"].(map[string]any)
		return a
	}
	send := func() (int, map[string]any) {
		return b.do("POST", "/api/v1/transfers", map[string]any{"source_connection": "one", "destination_connection": "two",
			"destination_path": "files/fair", "items": []map[string]any{{"path": "files/none", "dir": true}}})
	}
	if a := allowance(); a["limit_bytes"] != 1000.0 || a["used_bytes"] != 0.0 {
		t.Fatalf("fresh allowance: %v", a)
	}
	if code, body := send(); code != 202 {
		t.Fatalf("within the limit: %d %v", code, body)
	}
	if err := testDB.RecordTransfer(pgstate.WithOrg(ctx, org), 1000, 1); err != nil {
		t.Fatal(err)
	}
	if a := allowance(); a["used_bytes"] != 1000.0 {
		t.Fatalf("used allowance: %v", a)
	}
	if code, body := send(); code != 429 || !strings.Contains(fmt.Sprint(body["error"]), "monthly limit reached") {
		t.Fatalf("over the limit: %d %v", code, body)
	}
	if code, _ := b.do("PUT", "/api/v1/connections/two/upload?path=files&name=x.txt", map[string]any{}); code != 429 {
		t.Fatalf("upload over the limit: %d", code)
	}
	if code, body := call(t, srv, "GET", "/api/v1/usage", token, nil); code != 200 || !strings.Contains(string(body), `"allowance":null`) {
		t.Fatalf("own account: %d %s", code, body)
	}
}
