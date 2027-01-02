package api_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A finished transfer comes as a PDF, to the person who made it and to nobody else.
func TestTransferReport(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	mate, _ := newColleague(t, srv, boss)
	upload(t, boss, fmt.Sprintf("files/r-%d", time.Now().UnixNano()), "bütçe.xlsx")
	_, out := boss.do("GET", "/api/v1/transfers/history", nil)
	id := out["transfers"].([]any)[0].(map[string]any)["id"].(string)

	get := func(b *browser, id string) (*http.Response, string) {
		t.Helper()
		res, err := b.c.Get(srv.URL + "/api/v1/transfers/" + id + "/report?lang=tr&offset=180")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res, string(body)
	}
	res, body := get(boss, id)
	if res.StatusCode != 200 || !strings.HasPrefix(body, "%PDF") || res.Header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("own report: %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if d := res.Header.Get("Content-Disposition"); !strings.Contains(d, "flingsync-"+id[:8]+".pdf") {
		t.Errorf("file name: %q", d)
	}
	for _, c := range []struct {
		who *browser
		id  string
	}{{mate, id}, {boss, "no-such-transfer"}, {boss, id[:8]}} {
		if res, _ := get(c.who, c.id); res.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", c.id, res.StatusCode)
		}
	}
}
