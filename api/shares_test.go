package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/api"
	"github.com/ugurunaldi-rgb/project-sync/internal/graphfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

func TestSearchAndShare(t *testing.T) {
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
	word := "fatura" + stamp
	for conn, p := range map[string]string{drive: "Belgeler/" + word + ".pdf", bucket: "files/arsiv " + word + "/a.txt"} {
		pr, rel, err := testConns.OpenAt(ctx, conn, p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pr.Put(ctx, rel, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
			t.Fatal(err)
		}
	}

	// Search: one answer from the drive's own search, one folder from listing the bucket.
	code, body := call(t, srv, "GET", "/api/v1/search?q="+url.QueryEscape(strings.ToUpper(word)), token, nil)
	var res struct {
		Results []struct {
			Connection, Path string
			Dir              bool
		}
	}
	_ = json.Unmarshal(body, &res)
	if code != 200 || len(res.Results) != 2 || res.Results[0].Path != "Belgeler/"+word+".pdf" || res.Results[1].Path != "files/arsiv "+word || !res.Results[1].Dir {
		t.Fatalf("search: %d %s", code, body)
	}
	// One cloud chosen: only it is searched.
	_, body = call(t, srv, "GET", "/api/v1/search?q="+word+"&c="+url.QueryEscape(bucket), token, nil)
	res.Results = nil
	_ = json.Unmarshal(body, &res)
	if len(res.Results) != 1 || res.Results[0].Connection != bucket {
		t.Fatalf("one cloud: %s", body)
	}
	// Time runs out: the answer still comes, naming the clouds not finished.
	old := *api.SearchTotal
	*api.SearchTotal = time.Nanosecond
	code, body = call(t, srv, "GET", "/api/v1/search?q="+word+"&c="+url.QueryEscape(drive), token, nil)
	*api.SearchTotal = old
	var late struct{ Slow []string }
	_ = json.Unmarshal(body, &late)
	if code != 200 || len(late.Slow) != 1 || late.Slow[0] != drive {
		t.Fatalf("slow: %d %s", code, body)
	}

	// A mistyped name: nothing is named so, the similar ones are offered.
	code, body = call(t, srv, "GET", "/api/v1/search?q="+url.QueryEscape("fatrua"+stamp), token, nil)
	var near struct {
		Results []struct{ Path string }
		Similar bool
	}
	_ = json.Unmarshal(body, &near)
	if code != 200 || !near.Similar || len(near.Results) != 2 {
		t.Fatalf("similar search: %d %s", code, body)
	}
	if code, _ := call(t, srv, "GET", "/api/v1/search?q=a", token, nil); code != 400 {
		t.Fatalf("one letter: %d", code)
	}

	share := func(conn, p string, dir bool, days int) (int, map[string]any) {
		code, body := call(t, srv, "POST", "/api/v1/shares", token, map[string]any{"connection": conn, "path": p, "dir": dir, "days": days})
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		return code, m
	}
	file := "Belgeler/" + word + ".pdf"
	if code, _ := share(drive, file, false, 31); code != 400 {
		t.Fatalf("31 days: %d", code)
	}
	if code, _ := share(drive, "yok.pdf", false, 1); code != 404 {
		t.Fatalf("missing file: %d", code)
	}
	// What the cloud cannot link (here a folder) gets our own link: open to
	// anyone, until it is closed or its time is over.
	fetch := func(u any) (int, string) {
		res, err := http.Get(u.(string))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, _ := share(bucket, "files/yok", true, 1); code != 404 {
		t.Fatalf("missing folder: %d", code)
	}
	code, own := share(bucket, "files/arsiv "+word, true, 1)
	if code != 201 || own["closable"] != true {
		t.Fatalf("S3 folder: %d %v", code, own)
	}
	if code, body := fetch(own["url"]); code != 200 || !strings.HasPrefix(body, "PK") || !strings.Contains(body, "a.txt") {
		t.Fatalf("open the link: %d %q", code, body)
	}
	if code, _ := fetch(own["url"].(string) + "x"); code != 404 {
		t.Fatalf("a guessed link: %d", code)
	}
	if code, _ := call(t, srv, "DELETE", fmt.Sprintf("/api/v1/shares/%v", int64(own["id"].(float64))), token, nil); code != 204 {
		t.Fatalf("close our link: %d", code)
	}
	if code, _ := fetch(own["url"]); code != 404 {
		t.Fatalf("closed link: %d", code)
	}
	_, own = share(bucket, "files/arsiv "+word, true, 1)
	if _, err := testDB.Pool().Exec(ctx, "UPDATE share_links SET expires_at = now() - interval '1 second' WHERE id = $1", int64(own["id"].(float64))); err != nil {
		t.Fatal(err)
	}
	if code, _ := fetch(own["url"]); code != 404 {
		t.Fatalf("ended link: %d", code)
	}
	testAPI.CloseEnded(ctx)
	if code, m := share(bucket, "files/arsiv "+word+"/a.txt", false, 30); code != 201 || m["closable"] != false || !strings.Contains(m["url"].(string), "X-Amz-Expires=6") {
		t.Fatalf("S3 file (at most 7 days): %d %v", code, m)
	}

	// The drive's link: closed when its time is over, by hand, and with the connection.
	open := func() int { return len(graph.Links) }
	if code, m := share(drive, file, false, 1); code != 201 || m["url"] == "" || open() != 1 {
		t.Fatalf("share: %d %v", code, m)
	}
	code, m := share(drive, file, false, 7) // again: same file, new end
	_, body = call(t, srv, "GET", "/api/v1/shares", token, nil)
	if code != 201 || strings.Count(string(body), drive) != 1 || open() != 1 {
		t.Fatalf("share again: %d %v %s", code, m, body)
	}
	testAPI.CloseEnded(ctx)
	if open() != 1 {
		t.Fatal("closed too early")
	}
	if _, err := testDB.Pool().Exec(ctx, "UPDATE share_links SET expires_at = now() - interval '1 second' WHERE id = $1", int64(m["id"].(float64))); err != nil {
		t.Fatal(err)
	}
	testAPI.CloseEnded(ctx)
	if _, body = call(t, srv, "GET", "/api/v1/shares", token, nil); open() != 0 || strings.Contains(string(body), drive) {
		t.Fatalf("still open: %d %s", open(), body)
	}
	_, m = share(drive, file, false, 1)
	if code, _ := call(t, srv, "DELETE", fmt.Sprintf("/api/v1/shares/%v", int64(m["id"].(float64))), token, nil); code != 204 || open() != 0 {
		t.Fatalf("close by hand: %d, open %d", code, open())
	}
	share(drive, file, false, 1)
	if code, body := call(t, srv, "DELETE", "/api/v1/connections/"+drive, token, nil); code != 204 || open() != 0 {
		t.Fatalf("delete connection: %d %s, open %d", code, body, open())
	}
}
