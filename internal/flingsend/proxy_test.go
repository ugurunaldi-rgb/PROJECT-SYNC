package flingsend

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The window reaches the whole server API through the app, which adds the
// session; the page never sees the token and no other page gets through.
func TestTheWindowReachesTheServerThroughTheApp(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization")+" key="+r.Header.Get("X-FS")+" "+string(body))
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, "answer")
	}))
	defer server.Close()
	a := &App{Base: server.URL, Dir: t.TempDir()}
	if err := a.keepSession(Me{Email: "a@b.c", Token: "s3cret", MFAOK: true}); err != nil {
		t.Fatal(err)
	}
	a.SetKey("k")
	window := httptest.NewServer(a.Handler())
	defer window.Close()

	ask := func(key string) (int, string) {
		req, _ := http.NewRequest("POST", window.URL+"/x/api/transfers?x=1", strings.NewReader(`{"a":1}`))
		req.Header.Set("X-FS", key)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, _ := ask("wrong"); code != http.StatusForbidden || len(got) != 0 {
		t.Fatalf("a stranger got %d, server saw %v", code, got)
	}
	code, body := ask("k")
	want := `POST /api/v1/transfers?x=1 Bearer s3cret key= {"a":1}`
	if code != http.StatusTeapot || body != "answer" || len(got) != 1 || got[0] != want {
		t.Errorf("got %d %q, server saw %v", code, body, got)
	}
}

func TestOnlyWebAddressesAreOpened(t *testing.T) {
	var opened []string
	a := &App{Dir: t.TempDir(), Open: func(s string) { opened = append(opened, s) }}
	a.SetKey("k")
	window := httptest.NewServer(a.Handler())
	defer window.Close()
	for _, u := range []string{`C:\\Windows\\notepad.exe`, "file:///c:/x", "http://example.com", "https://example.com/a"} {
		req, _ := http.NewRequest("POST", window.URL+"/x/open", strings.NewReader(`{"url":"`+u+`"}`))
		req.Header.Set("X-FS", "k")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	if len(opened) != 1 || opened[0] != "https://example.com/a" {
		t.Errorf("opened %v", opened)
	}
}

func TestThePageCarriesTheScreens(t *testing.T) {
	a := &App{Dir: t.TempDir()}
	window := httptest.NewServer(a.Handler())
	defer window.Close()
	res, err := http.Get(window.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(b), "function drawScreen") || strings.Contains(string(b), "/*screens*/") {
		t.Error("the screens are not in the page")
	}
}
