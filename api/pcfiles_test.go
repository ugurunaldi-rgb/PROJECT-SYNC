package api_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

func raw(t *testing.T, method, u string, body []byte) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, u, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func TestUploadAndDownload(t *testing.T) {
	srv := setup(t)
	name := fmt.Sprintf("pc-%d", time.Now().UnixNano())
	if code, body := call(t, srv, "POST", "/api/v1/connections", token, map[string]any{"name": name, "kind": "s3_keys",
		"meta": map[string]string{"region": "us-east-1"}, "secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
		t.Fatalf("create connection: %d %s", code, body)
	}
	t.Cleanup(func() { call(t, srv, "DELETE", "/api/v1/connections/"+name, token, nil) })
	base := srv.URL + "/api/v1/connections/" + name
	folder := fmt.Sprintf("files/pc-%d", time.Now().UnixNano())
	big := bytes.Repeat([]byte("x"), 300<<10) // above the 64 KiB JSON body limit
	up := func(rel string, body []byte) string {
		resp, b := raw(t, "PUT", base+"/upload?path="+url.QueryEscape(folder)+"&name="+url.QueryEscape(rel), body)
		if resp.StatusCode != 201 {
			t.Fatalf("upload %s: %d %s", rel, resp.StatusCode, b)
		}
		return string(b)
	}
	up("Fotoğraflar/a.txt", big)
	if r := up("Fotoğraflar/a.txt", []byte("second")); !strings.Contains(r, `a (2).txt`) || !strings.Contains(r, `"renamed":true`) {
		t.Fatalf("clash not renamed: %s", r)
	}
	up("b.txt", []byte("bee"))
	for _, bad := range []string{"../x", "a/../../x", ""} {
		if resp, _ := raw(t, "PUT", base+"/upload?path="+folder+"&name="+url.QueryEscape(bad), []byte("x")); resp.StatusCode != 400 {
			t.Fatalf("bad name %q: %d", bad, resp.StatusCode)
		}
	}
	if resp, _ := raw(t, "PUT", base+"/upload?path=&name=x", []byte("x")); resp.StatusCode != 400 {
		t.Fatalf("upload to bucket list: %d", resp.StatusCode)
	}

	resp, b := raw(t, "GET", base+"/download?path="+url.QueryEscape(folder+"/Fotoğraflar/a.txt"), nil)
	if resp.StatusCode != 200 || !bytes.Equal(b, big) || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download file: %d %d bytes %v", resp.StatusCode, len(b), resp.Header)
	}
	resp, b = raw(t, "GET", base+"/download?path="+url.QueryEscape(folder), nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("download folder: %d %s", resp.StatusCode, b)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	if got := strings.Join(names, ","); got != "Fotoğraflar/a (2).txt,Fotoğraflar/a.txt,b.txt" {
		t.Fatalf("zip = %s", got)
	}
	if resp, _ := raw(t, "GET", base+"/download?path="+folder+"/missing", nil); resp.StatusCode != 404 {
		t.Fatalf("missing: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("PUT", base+"/upload?path="+folder+"&name=y", strings.NewReader("x"))
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 401 {
		t.Fatalf("anonymous upload: %v %v", resp, err)
	}
}
