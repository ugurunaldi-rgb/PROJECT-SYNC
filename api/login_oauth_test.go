package api_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/connections"
)

var testConns *connections.Manager

// oidc is a token endpoint that answers every code with the given claims.
type oidc struct {
	srv    *httptest.Server
	claims map[string]any
}

func newOIDC(t *testing.T) *oidc {
	o := &oidc{}
	o.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("code") != "good" || r.PostForm.Get("code_verifier") == "" {
			w.WriteHeader(400)
			return
		}
		body, _ := json.Marshal(o.claims)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":"a","token_type":"Bearer","expires_in":3600,"id_token":"e30.%s.sig"}`, base64.RawURLEncoding.EncodeToString(body))
	}))
	t.Cleanup(o.srv.Close)
	return o
}

func TestLoginWithProvider(t *testing.T) {
	srv := setup(t)
	idp := newOIDC(t)
	m := testConns
	m.Google = connections.GoogleApp{ClientID: "g-app", ClientSecret: "g-secret", RedirectURL: "https://panel.example/cb"}
	m.GoogleTokenURL, m.Authority = idp.srv.URL, idp.srv.URL
	stamp := time.Now().UnixNano()

	// start begins a sign-in and returns its state and nonce.
	start := func(b *browser, in map[string]any) (state, nonce string) {
		t.Helper()
		code, out := b.do("POST", "/api/v1/auth/oauth/start", in)
		if code != 200 {
			t.Fatalf("start: %d %v", code, out)
		}
		u, _ := url.Parse(out["url"].(string))
		if s := u.Query().Get("scope"); strings.Contains(s, "drive") || strings.Contains(s, "Files") {
			t.Fatalf("sign-in asks for files: %s", s)
		}
		return u.Query().Get("state"), u.Query().Get("nonce")
	}
	// finish returns where the callback sends the browser.
	finish := func(b *browser, state string) string {
		t.Helper()
		c := *b.c
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		resp, err := c.Get(b.srv.URL + "/api/v1/connections/oauth/callback?code=good&state=" + url.QueryEscape(state))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.Header.Get("Location")
	}
	google := func(sub, email, nonce string) map[string]any {
		return map[string]any{"iss": "https://accounts.google.com", "aud": "g-app", "sub": sub, "email": email,
			"email_verified": true, "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix()}
	}
	sub, email := fmt.Sprintf("sub-%d", stamp), fmt.Sprintf("g-%d@example.com", stamp)

	// First sign-in creates a company account; a second browser reaches the same one.
	b := newBrowser(t, srv)
	state, nonce := start(b, map[string]any{"provider": "google", "account_type": "company", "company": "Acme"})
	idp.claims = google(sub, email, nonce)
	if to := finish(b, state); to != "/app" {
		t.Fatalf("first sign-in: %s", to)
	}
	_, me := b.do("GET", "/api/v1/auth/me", nil)
	if me["email"] != email || me["role"] != "admin" || me["no_password"] != true || me["org"].(map[string]any)["name"] != "Acme" {
		t.Fatalf("me: %v", me)
	}
	if to := finish(b, state); to == "/app" {
		t.Fatal("state worked twice")
	}
	b2 := newBrowser(t, srv)
	state, nonce = start(b2, map[string]any{"provider": "google"})
	idp.claims = google(sub, "renamed@example.com", nonce)
	if to := finish(b2, state); to != "/app" {
		t.Fatalf("second sign-in: %s", to)
	}
	if _, me := b2.do("GET", "/api/v1/auth/me", nil); me["email"] != email {
		t.Fatalf("second sign-in reached %v", me)
	}

	// A password sign-in stays impossible until one is set.
	if code, _ := newBrowser(t, srv).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": ""}); code != 401 {
		t.Fatalf("empty password: %d", code)
	}
	if code, _ := b.do("POST", "/api/v1/auth/password", map[string]any{"current": "", "new": "a long enough password"}); code != 204 {
		t.Fatalf("set first password: %d", code)
	}
	if code, _ := b.do("POST", "/api/v1/auth/password", map[string]any{"current": "", "new": "another long password"}); code != 401 {
		t.Fatalf("change without the current password: %d", code)
	}

	// Refused sign-ins.
	taken, _ := mkUser(t, "viewer")
	personal := "9188040d-6c67-4c5b-b112-36a304b66dad"
	ms := func(tid, nonce string) map[string]any {
		return map[string]any{"iss": idp.srv.URL + "/" + tid + "/v2.0", "aud": "ms-app", "sub": "s", "oid": sub, "tid": tid,
			"email": fmt.Sprintf("m-%d@example.com", stamp), "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix()}
	}
	with := func(c map[string]any, k string, v any) map[string]any { c[k] = v; return c }
	for _, tc := range []struct {
		name, provider, want string
		claims               func(nonce string) map[string]any
	}{
		{"existing password account", "google", "exists", func(n string) map[string]any { return google("other-"+sub, taken, n) }},
		{"unverified email", "google", "failed", func(n string) map[string]any {
			return with(google("x-"+sub, "u@example.com", n), "email_verified", false)
		}},
		{"wrong nonce", "google", "failed", func(string) map[string]any { return google(sub, email, "stale") }},
		{"wrong audience", "google", "failed", func(n string) map[string]any { return with(google(sub, email, n), "aud", "another-app") }},
		{"wrong issuer", "google", "failed", func(n string) map[string]any { return with(google(sub, email, n), "iss", "https://evil.example") }},
		{"expired", "google", "failed", func(n string) map[string]any {
			return with(google(sub, email, n), "exp", time.Now().Add(-time.Hour).Unix())
		}},
		{"work account", "microsoft", "work", func(n string) map[string]any { return ms("11111111-1111-1111-1111-111111111111", n) }},
	} {
		b := newBrowser(t, srv)
		state, nonce := start(b, map[string]any{"provider": tc.provider})
		idp.claims = tc.claims(nonce)
		if to := finish(b, state); to != "/login?error="+tc.want {
			t.Errorf("%s: %s", tc.name, to)
		}
		if code, _ := b.do("GET", "/api/v1/auth/me", nil); code != 401 {
			t.Errorf("%s: signed in (%d)", tc.name, code)
		}
	}
	b3 := newBrowser(t, srv)
	state, nonce = start(b3, map[string]any{"provider": "microsoft"})
	idp.claims = ms(personal, nonce)
	if to := finish(b3, state); to != "/app" {
		t.Fatalf("personal Microsoft account: %s", to)
	}

	// Another browser cannot finish a sign-in it did not start.
	state, nonce = start(newBrowser(t, srv), map[string]any{"provider": "google"})
	idp.claims = google(sub, email, nonce)
	victim := newBrowser(t, srv)
	start(victim, map[string]any{"provider": "google"}) // has a cookie, of its own sign-in
	if to := finish(victim, state); to != "/login?error=failed" {
		t.Fatalf("other browser: %s", to)
	}

	// Without a password, the email address confirms deleting the account.
	if code, _ := b3.do("DELETE", "/api/v1/auth/account", map[string]any{"password": ""}); code != 401 {
		t.Fatalf("delete unconfirmed: %d", code)
	}
	if code, _ := b3.do("DELETE", "/api/v1/auth/account", map[string]any{"password": fmt.Sprintf("m-%d@example.com", stamp)}); code != 200 {
		t.Fatalf("delete: %d", code)
	}
}
