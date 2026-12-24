package flingsend

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPlanNamesWhatItCannotSendAndNeverFollowsLinks(t *testing.T) {
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "secret.txt"), []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "d")
	_ = os.MkdirAll(filepath.Join(dir, "nothing"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "ok.txt"), []byte("abc"), 0o644)
	if err := os.Symlink(out, filepath.Join(dir, "link")); err != nil {
		t.Skip("cannot make links here")
	}
	p, err := PlanSend(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Files) != 1 || p.Files[0].Rel != "d/ok.txt" || p.Bytes != 3 {
		t.Errorf("files: %+v", p)
	}
	if len(p.Skipped) != 2 {
		t.Errorf("skipped: %v", p.Skipped)
	}
}

func TestWindowAnswersOnlyItsOwnPage(t *testing.T) {
	a := &App{Dir: t.TempDir(), key: "k3y"}
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	get := func(key, host string) int {
		req, _ := http.NewRequest("GET", srv.URL+"/x/state", nil)
		req.Header.Set("X-FS", key)
		if host != "" {
			req.Host = host
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := get("", ""); c != 403 {
		t.Errorf("no key: %d", c)
	}
	if c := get("k3y", "evil.example"); c != 403 {
		t.Errorf("other host: %d", c)
	}
	if c := get("k3y", ""); c != 200 {
		t.Errorf("own page: %d", c)
	}
}
