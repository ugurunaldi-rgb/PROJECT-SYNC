package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/graphfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Files are removed only where they can be got back; folders are made there too.
func TestDeleteAndNewFolder(t *testing.T) {
	srv := setup(t)
	ctx := context.Background()
	graph := graphfake.New(t)
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":3600}`, graphfake.Token)
	}))
	t.Cleanup(idp.Close)
	testConns.Authority, testConns.GraphURL = idp.URL, strings.TrimSuffix(graph.URL, "/me/drive")

	stamp := fmt.Sprint(time.Now().UnixNano())
	drive, bucket := "od-"+stamp, "s3-"+stamp
	if _, err := testDB.CreateConnection(ctx, pgstate.Connection{Name: drive, Kind: "onedrive_oauth", Meta: map[string]string{"tenant_id": "common"},
		Sealed: testConns.Box.SealAD(`{"refresh_token":"r"}`, "connection:"+drive), CreatedBy: "test"}); err != nil {
		t.Fatal(err)
	}
	if code, body := call(t, srv, "POST", "/api/v1/connections", token, map[string]any{"name": bucket, "kind": "s3_keys",
		"meta": map[string]string{"region": "us-east-1", "bucket": "files"}, "secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
		t.Fatalf("create connection: %d %s", code, body)
	}
	t.Cleanup(func() {
		for _, n := range []string{drive, bucket} {
			call(t, srv, "DELETE", "/api/v1/connections/"+n, token, nil)
		}
	})
	pr, rel, err := testConns.OpenAt(ctx, drive, "Belgeler/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pr.Put(ctx, rel, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
		t.Fatal(err)
	}
	del := func(conn string, paths ...string) int {
		code, _ := call(t, srv, "POST", "/api/v1/files/delete", token, map[string]any{"connection": conn, "paths": paths})
		return code
	}
	if code := del(bucket, "files/a.txt"); code != 400 {
		t.Fatalf("delete without a recycle bin: %d", code)
	}
	if code := del(drive, "Belgeler"); code != 404 {
		t.Fatalf("a folder: %d", code)
	}
	if code := del(drive, "Belgeler/a.txt"); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if _, err := pr.Stat(ctx, rel); err == nil {
		t.Fatal("still there")
	}
	// what is already gone counts as deleted, and does not keep the rest
	if code := del(drive, "Belgeler/a.txt", "Belgeler/missing.txt"); code != 200 {
		t.Fatalf("already gone: %d", code)
	}
	if code, _ := call(t, srv, "POST", "/api/v1/files/delete", token, map[string]any{"connection": drive, "folders": []string{"Belgeler/no-such-folder"}}); code != 200 {
		t.Fatalf("folder already gone: %d", code)
	}
	// folders go to the recycle bin with what is in them
	in, inRel, err := testConns.OpenAt(ctx, drive, "Belgeler/Eski/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := in.Put(ctx, inRel, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
		t.Fatal(err)
	}
	folders := func(conn string, list ...string) int {
		code, _ := call(t, srv, "POST", "/api/v1/files/delete", token, map[string]any{"connection": conn, "folders": list})
		return code
	}
	for _, top := range []string{"", "/", "."} { // never the whole cloud
		if code := folders(drive, top); code != 400 {
			t.Fatalf("delete the whole cloud as %q: %d", top, code)
		}
	}
	if code := folders(bucket, "files/dir"); code != 400 {
		t.Fatalf("folder without a recycle bin: %d", code)
	}
	// without a recycle bin it is removed only when the person said for good
	for _, key := range []string{"files/one.txt", "files/dir/two.txt"} {
		f, r, err := testConns.OpenAt(ctx, bucket, key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Put(ctx, r, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
			t.Fatal(err)
		}
	}
	forever := map[string]any{"connection": bucket, "paths": []string{"files/one.txt"}, "folders": []string{"files/dir"}}
	if code, _ := call(t, srv, "POST", "/api/v1/files/delete", token, forever); code != 400 {
		t.Fatalf("delete for good without saying so: %d", code)
	}
	forever["forever"] = true
	if code, body := call(t, srv, "POST", "/api/v1/files/delete", token, forever); code != 200 {
		t.Fatalf("delete for good: %d %s", code, body)
	}
	for _, key := range []string{"files/one.txt", "files/dir/two.txt"} {
		f, r, _ := testConns.OpenAt(ctx, bucket, key)
		if _, err := f.Stat(ctx, r); err == nil {
			t.Fatal(key, "is still there")
		}
	}
	sync := "s3p-" + stamp
	t.Cleanup(func() { call(t, srv, "DELETE", "/api/v1/pairs/"+sync, token, nil) })
	if code, body := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": sync, "delete_missing": true, "enabled": true, "max_delete": -1,
		"source_connection": bucket, "source_folder": "files/kept", "destination_connection": drive, "destination_folder": "B"}); code != 201 {
		t.Fatalf("pair: %d %s", code, body)
	}
	if code, body := call(t, srv, "POST", "/api/v1/files/delete", token, map[string]any{"connection": bucket, "folders": []string{"files/kept"}, "forever": true}); code != 409 {
		t.Fatalf("delete for good inside a sync: %d %s", code, body)
	}
	call(t, srv, "DELETE", "/api/v1/pairs/"+sync, token, nil) // else the bucket around it answers 409
	if code, _ := call(t, srv, "POST", "/api/v1/files/delete", token, map[string]any{"connection": bucket, "folders": []string{"files"}, "forever": true}); code != 400 {
		t.Fatalf("a whole bucket: %d", code)
	}
	if code := folders(drive, "Belgeler/Eski"); code != 200 {
		t.Fatalf("delete folder: %d", code)
	}
	if _, err := in.Stat(ctx, inRel); err == nil {
		t.Fatal("the folder's file is still there")
	}

	code, body := call(t, srv, "POST", "/api/v1/files/folder", token, map[string]any{"connection": drive, "path": "Belgeler", "name": "Yeni"})
	if code != 201 {
		t.Fatalf("folder: %d %s", code, body)
	}
	code, body = call(t, srv, "GET", "/api/v1/connections/"+drive+"/browse?path=Belgeler", token, nil)
	if code != 200 || !strings.Contains(string(body), `"Yeni"`) {
		t.Fatalf("browse: %d %s", code, body)
	}
	for _, bad := range []string{"", "a/b", ".."} {
		if code, _ := call(t, srv, "POST", "/api/v1/files/folder", token, map[string]any{"connection": drive, "path": "Belgeler", "name": bad}); code != 400 {
			t.Errorf("folder name %q: %d", bad, code)
		}
	}
}

// Moving a folder that holds a two-way synced folder would delete on the other
// side too.
func TestMoveRefusesAFolderAroundASync(t *testing.T) {
	srv := setup(t)
	ctx := context.Background()
	stamp := fmt.Sprint(time.Now().UnixNano())
	drive := "odm-" + stamp
	if _, err := testDB.CreateConnection(ctx, pgstate.Connection{Name: drive, Kind: "onedrive_oauth", Meta: map[string]string{"tenant_id": "common"},
		Sealed: testConns.Box.SealAD(`{"refresh_token":"r"}`, "connection:"+drive), CreatedBy: "test"}); err != nil {
		t.Fatal(err)
	}
	pair := "p" + stamp
	t.Cleanup(func() {
		call(t, srv, "DELETE", "/api/v1/pairs/"+pair, token, nil)
		call(t, srv, "DELETE", "/api/v1/connections/"+drive, token, nil)
	})
	if code, body := call(t, srv, "POST", "/api/v1/pairs", token, map[string]any{"name": pair, "delete_missing": true, "enabled": true, "max_delete": -1,
		"source_connection": drive, "source_folder": "A/Photos", "destination_connection": drive, "destination_folder": "B"}); code != 201 {
		t.Fatalf("pair: %d %s", code, body)
	}
	code, body := call(t, srv, "POST", "/api/v1/transfers", token, map[string]any{"source_connection": drive, "destination_connection": drive,
		"destination_path": "C", "move": true, "items": []map[string]any{{"path": "A", "dir": true}}})
	if code != 409 {
		t.Fatalf("move of the folder around the sync: %d %s", code, body)
	}
}

// The chosen files and folders are stored with the sync; a path leading out of
// the folder is refused.
func TestPairOnly(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	upload(t, boss, "files/a", "x.txt")
	pair := map[string]any{"name": "p", "source_folder": "files/a", "source_connection": "drive",
		"destination_folder": "files/b", "destination_connection": "drive", "enabled": true, "only": []string{"x.txt", "sub/"}}
	if code, out := boss.do("POST", "/api/v1/pairs", pair); code != 201 || fmt.Sprint(out["only"]) != "[x.txt sub]" {
		t.Fatalf("pair: %d %v", code, out)
	}
	pair["name"], pair["only"] = "q", []string{"../other"}
	if code, out := boss.do("POST", "/api/v1/pairs", pair); code != 400 {
		t.Fatalf("outside the folder: %d %v", code, out)
	}
}

// A form that does not know the choice (the website's) keeps it on saving, and
// changing it makes the next run look at everything again.
func TestPairOnlyKeptAndCursorDropped(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	upload(t, boss, "files/a", "x.txt")
	pair := map[string]any{"name": "p", "source_folder": "files/a", "source_connection": "drive",
		"destination_folder": "files/b", "destination_connection": "drive", "enabled": true, "only": []string{"x.txt"}}
	_, made := boss.do("POST", "/api/v1/pairs", pair)
	delete(pair, "only")
	if code, out := boss.do("PUT", "/api/v1/pairs/p", pair); code != 200 || fmt.Sprint(out["only"]) != "[x.txt]" {
		t.Fatalf("saved without the choice: %d %v (made %v)", code, out, made)
	}
	pair["only"] = []string{}
	if code, out := boss.do("PUT", "/api/v1/pairs/p", pair); code != 200 || out["only"] != nil {
		t.Fatalf("everything chosen: %d %v", code, out)
	}
}
