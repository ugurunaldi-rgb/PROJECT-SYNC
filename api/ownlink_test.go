package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/davfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// A cloud with no links of its own (WebDAV, as Yandex): our link serves the
// file and the folder, and tells a stranger nothing when the cloud fails.
func TestOwnLink(t *testing.T) {
	srv := setup(t)
	ctx := context.Background()
	testConns.AllowPrivateHosts = true
	dav := davfake.Start(t)
	name := "dav-" + strings.ToLower(t.Name())
	if code, body := call(t, srv, "POST", "/api/v1/connections", token, map[string]any{"name": name, "kind": "webdav_login",
		"meta": map[string]string{"service": "nextcloud", "endpoint": dav.URL, "username": dav.User}, "secret": map[string]string{"password": dav.Password}}); code != 201 {
		t.Fatalf("create connection: %d %s", code, body)
	}
	t.Cleanup(func() { call(t, srv, "DELETE", "/api/v1/connections/"+name, token, nil) })
	pr, rel, err := testConns.OpenAt(ctx, name, "gizli/rapor.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pr.Put(ctx, rel, strings.NewReader("merhaba"), provider.PutMeta{Size: 7}); err != nil {
		t.Fatal(err)
	}
	link := func(p string, dir bool) string {
		code, body := call(t, srv, "POST", "/api/v1/shares", token, map[string]any{"connection": name, "path": p, "dir": dir, "days": 1})
		var m struct{ URL string }
		_ = json.Unmarshal(body, &m)
		if code != 201 {
			t.Fatalf("share %s: %d %s", p, code, body)
		}
		return m.URL
	}
	fetch := func(u string) (int, string) {
		res, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	file, folder := link("gizli/rapor.txt", false), link("gizli", true)
	if code, body := fetch(file); code != 200 || body != "merhaba" {
		t.Fatalf("file: %d %q", code, body)
	}
	if code, body := fetch(folder); code != 200 || !strings.HasPrefix(body, "PK") {
		t.Fatalf("folder: %d %q", code, body)
	}
	dav.Status.Store(500)
	for _, u := range []string{file, folder} {
		code, body := fetch(u)
		if code < 400 || strings.Contains(body, "127.0.0.1") || strings.Contains(body, "gizli") || strings.Contains(body, "webdav") || !strings.Contains(body, "can't be opened") {
			t.Fatalf("a failing cloud told: %d %q", code, body)
		}
	}
}
