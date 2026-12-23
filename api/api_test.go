package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/ugurunaldi-rgb/project-sync/internal/s3fake"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/api"
	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/jobs"
	"github.com/ugurunaldi-rgb/project-sync/provider/registry"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

const token = "s3cret"

var (
	testDB  *pgstate.DB
	testAPI *api.Server
)

func setup(t *testing.T) *httptest.Server {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	ctx := context.Background()
	db, err := pgstate.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := jobs.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	box, _ := auth.NewBox(strings.Repeat("k", 32))
	testDB = db
	cbox, _ := auth.NewBoxFor(strings.Repeat("k", 32), "connections")
	conns := &connections.Manager{DB: db, Box: cbox, Authority: "http://127.0.0.1:1",
		MS: connections.MicrosoftApp{ClientID: "ms-app", ClientSecret: "ms-secret", RedirectURL: "https://panel.example/api/v1/connections/oauth/callback"}}
	testConns = conns
	conns.S3Endpoint = aws.ToString(s3fake.Client(t, "files").Options().BaseEndpoint)
	s := &api.Server{DB: db, Token: token, Box: box, InsecureCookies: true, Conns: conns, Open: registry.Open,
		Transfers: &transfer.Manager{Open: conns.OpenAt, Meter: db.RecordTransfer},
		Validate: func(u string) error {
			if strings.HasPrefix(u, "bad://") {
				return errors.New("unsupported scheme")
			}
			return nil
		},
		Panel: fstest.MapFS{"index.html": {Data: []byte("<html>panel</html>")}, "assets/app.js": {Data: []byte("js")},
			"home.html": {Data: []byte("<html>panel home</html>")}, "tr.html": {Data: []byte("<html>panel tr</html>")},
			"tr/move/a-to-b.html": {Data: []byte("<html>panel route</html>")}}}
	testAPI = s
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, tok string, body any) (int, []byte) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes()
}

func TestPairsLifecycle(t *testing.T) {
	srv := setup(t)
	name := fmt.Sprintf("api-%d", time.Now().UnixNano())
	path := "/api/v1/pairs/" + name

	if code, _ := call(t, srv, "GET", "/api/v1/pairs", "", nil); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := call(t, srv, "GET", "/api/v1/pairs", "wrong", nil); code != 401 {
		t.Fatalf("bad token: %d", code)
	}
	for _, bad := range []map[string]any{
		{"name": name, "source": "bad://x", "destination": "/tmp/d"},
		{"name": name, "source": "/tmp/s", "destination": "/tmp/s"},
		{"name": name, "source": "/tmp/s", "destination": "/tmp/d", "every_seconds": 5},
		{"name": name, "source": "/tmp/s", "destination": "/tmp/d", "every_seconds": 120},
		{"name": name, "source": "/tmp/s", "destination": "/tmp/d", "cron": "* * * * *"},
		{"name": name, "source": "/tmp/s", "destination": "/tmp/d", "cron": "0 2 * * *", "every_seconds": 3600},
		{"name": "../x", "source": "/tmp/s", "destination": "/tmp/d"},
		{"name": name, "source": "/tmp/s", "destination": "/tmp/d", "password": "x"},
	} {
		if code, body := call(t, srv, "POST", "/api/v1/pairs", token, bad); code != 400 {
			t.Fatalf("invalid %v accepted: %d %s", bad, code, body)
		}
	}
	code, body := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{
		"name": name, "source": "/tmp/s", "destination": "/tmp/d", "every_seconds": 900})
	var p api.Pair
	_ = json.Unmarshal(body, &p)
	if code != 201 || p.EverySeconds != 900 || !p.Enabled || p.MaxDelete != -1 {
		t.Fatalf("create: %d %s", code, body)
	}
	code, body = call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{
		"name": name + "-cron", "source": "/tmp/s", "destination": "/tmp/d", "cron": "CRON_TZ=Europe/Istanbul 0 2 * * *"})
	var pc api.Pair
	_ = json.Unmarshal(body, &pc)
	if code != 201 || pc.Cron == "" || pc.NextRunAt == nil || pc.EverySeconds != 0 {
		t.Fatalf("cron create: %d %s", code, body)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": name, "source": "/a", "destination": "/b"}); code != 409 {
		t.Fatalf("duplicate create: %d", code)
	}
	code, body = call(t, srv, "PUT", path, token, map[string]any{"source": "/tmp/s", "destination": "/tmp/d2", "enabled": false})
	_ = json.Unmarshal(body, &p)
	if code != 200 || p.Destination != "/tmp/d2" || p.Enabled {
		t.Fatalf("update: %d %s", code, body)
	}
	code, body = call(t, srv, "POST", path+"/run", token, nil)
	if code != 202 || !strings.Contains(string(body), `"queued":true`) {
		t.Fatalf("run: %d %s", code, body)
	}
	if _, body = call(t, srv, "POST", path+"/run", token, nil); !strings.Contains(string(body), `"already_queued":true`) {
		t.Fatalf("second run not deduplicated: %s", body)
	}
	var runs []jobs.Run
	code, body = call(t, srv, "GET", path+"/runs", token, nil)
	if err := json.Unmarshal(body, &runs); code != 200 || err != nil || len(runs) != 1 || runs[0].State != "available" {
		t.Fatalf("runs: %d %s", code, body)
	}
	code, body = call(t, srv, "GET", "/api/v1/pairs", token, nil)
	if code != 200 || !strings.Contains(string(body), name) || !strings.Contains(string(body), `"active":"`) {
		t.Fatalf("list: %d %s", code, body)
	}
	if code, _ := call(t, srv, "DELETE", path, token, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := call(t, srv, "GET", path, token, nil); code != 404 {
		t.Fatalf("get after delete: %d", code)
	}
}

func TestPanelAndHealth(t *testing.T) {
	srv := setup(t)
	if code, body := call(t, srv, "GET", "/healthz", "", nil); code != 200 {
		t.Fatalf("healthz: %d %s", code, body)
	}
	for _, p := range []string{"/", "/pairs/some-client-route"} {
		if code, body := call(t, srv, "GET", p, "", nil); code != 200 || !strings.Contains(string(body), "panel") {
			t.Fatalf("%s: %d %s", p, code, body)
		}
	}
	// Public pages are served as built; other addresses get the app's shell.
	for p, want := range map[string]string{"/": "panel home", "/tr": "panel tr", "/tr/": "panel tr",
		"/tr/move/a-to-b": "panel route", "/tr/move/unknown": ">panel<", "/app": ">panel<"} {
		if code, body := call(t, srv, "GET", p, "", nil); code != 200 || !strings.Contains(string(body), want) {
			t.Fatalf("%s: %d %s, want %q", p, code, body, want)
		}
	}
	if _, body := call(t, srv, "GET", "/assets/app.js", "", nil); string(body) != "js" {
		t.Fatalf("asset: %s", body)
	}
}

// Preview lists what the next run would copy, without copying; approving
// deletes needs an admin.
func TestPreviewAndApproval(t *testing.T) {
	srv := setup(t)
	src, dst := t.TempDir(), t.TempDir()
	for _, f := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(src, f), []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	name := fmt.Sprintf("prev-%d", time.Now().UnixNano())
	if code, body := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": name, "source": src, "destination": dst}); code != 201 {
		t.Fatalf("create: %d %s", code, body)
	}
	code, body := call(t, srv, "POST", "/api/v1/pairs/"+name+"/preview", token, nil)
	var p jobs.Preview
	if err := json.Unmarshal(body, &p); code != 200 || err != nil || p.CopyCount != 2 || p.CopyBytes != 10 || p.DeleteBlocked ||
		len(p.Copy) != 2 || p.EstimatedCostUSD != 0 {
		t.Fatalf("preview: %d %s", code, body)
	}
	if ents, _ := os.ReadDir(dst); len(ents) != 0 {
		t.Fatalf("preview wrote to destination: %v", ents)
	}

	oe, op := mkUser(t, "operator")
	b := newBrowser(t, srv)
	loginWithMFA(t, b, oe, op)
	if code, body := b.do("POST", "/api/v1/pairs", map[string]any{"name": name + "-own", "source": src, "destination": dst}); code != 201 {
		t.Fatalf("operator creates a pair: %d %v", code, body)
	}
	for pair, want := range map[string]int{name + "-own": 403, name: 404} { // their own, and somebody else's
		if code, _ := b.do("POST", "/api/v1/pairs/"+pair+"/run?allow_deletes=true", nil); code != want {
			t.Fatalf("operator approved deletes of %s: %d", pair, code)
		}
	}
	if code, _ := call(t, srv, "POST", "/api/v1/pairs/"+name+"/run?allow_deletes=true", token, nil); code != 202 {
		t.Fatalf("admin approval: %d", code)
	}
	if code, body := call(t, srv, "GET", "/api/v1/pairs/"+name+"/history", token, nil); code != 200 || string(bytes.TrimSpace(body)) != "[]" {
		t.Fatalf("history: %d %s", code, body)
	}
	if jobs.EgressPerGB("s3://b/x") != 0.09 || jobs.EgressPerGB("onedrive://me/") != 0 {
		t.Fatal("egress table")
	}
}
