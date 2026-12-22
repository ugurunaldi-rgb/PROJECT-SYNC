package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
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

// startLogin begins a sign-in and returns its state and nonce.
func startLogin(b *browser, in map[string]any) (state, nonce string) {
	b.t.Helper()
	code, out := b.do("POST", "/api/v1/auth/oauth/start", in)
	if code != 200 {
		b.t.Fatalf("start: %d %v", code, out)
	}
	u, _ := url.Parse(out["url"].(string))
	if s := u.Query().Get("scope"); strings.Contains(s, "drive") || strings.Contains(s, "Files") {
		b.t.Fatalf("sign-in asks for files: %s", s)
	}
	return u.Query().Get("state"), u.Query().Get("nonce")
}

// finishLogin returns where the callback sends the browser.
func finishLogin(b *browser, state string) string {
	b.t.Helper()
	c := *b.c
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Get(b.srv.URL + "/api/v1/connections/oauth/callback?code=good&state=" + url.QueryEscape(state))
	if err != nil {
		b.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.Header.Get("Location")
}

func googleClaims(sub, email, nonce string) map[string]any {
	return map[string]any{"iss": "https://accounts.google.com", "aud": "g-app", "sub": sub, "email": email,
		"email_verified": true, "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix()}
}

func microsoftClaims(issuer, tid, oid, email, nonce string) map[string]any {
	return map[string]any{"iss": issuer + "/" + tid + "/v2.0", "aud": "ms-app", "sub": "s", "oid": oid, "tid": tid,
		"email": email, "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix()}
}

const personalTenant = "9188040d-6c67-4c5b-b112-36a304b66dad"

func TestLoginWithProvider(t *testing.T) {
	srv := setup(t)
	idp := newOIDC(t)
	m := testConns
	m.Google = connections.GoogleApp{ClientID: "g-app", ClientSecret: "g-secret", RedirectURL: "https://panel.example/cb"}
	m.GoogleTokenURL, m.Authority = idp.srv.URL, idp.srv.URL
	stamp := time.Now().UnixNano()

	sub, email := fmt.Sprintf("sub-%d", stamp), fmt.Sprintf("g-%d@example.com", stamp)

	// First sign-in creates a company account; a second browser reaches the same one.
	b := newBrowser(t, srv)
	state, nonce := startLogin(b, map[string]any{"provider": "google", "account_type": "company", "company": "Acme"})
	idp.claims = googleClaims(sub, email, nonce)
	if to := finishLogin(b, state); to != "/app" {
		t.Fatalf("first sign-in: %s", to)
	}
	_, me := b.do("GET", "/api/v1/auth/me", nil)
	if me["email"] != email || me["role"] != "admin" || me["no_password"] != true || me["org"].(map[string]any)["name"] != "Acme" {
		t.Fatalf("me: %v", me)
	}
	if to := finishLogin(b, state); to == "/app" {
		t.Fatal("state worked twice")
	}
	b2 := newBrowser(t, srv)
	state, nonce = startLogin(b2, map[string]any{"provider": "google"})
	idp.claims = googleClaims(sub, "renamed@example.com", nonce)
	if to := finishLogin(b2, state); to != "/app" {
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
	ms := func(tid, nonce string) map[string]any {
		return microsoftClaims(idp.srv.URL, tid, sub, fmt.Sprintf("m-%d@example.com", stamp), nonce)
	}
	with := func(c map[string]any, k string, v any) map[string]any { c[k] = v; return c }
	for _, tc := range []struct {
		name, provider, want string
		claims               func(nonce string) map[string]any
	}{
		{"existing password account", "google", "exists", func(n string) map[string]any { return googleClaims("other-"+sub, taken, n) }},
		{"unverified email", "google", "failed", func(n string) map[string]any {
			return with(googleClaims("x-"+sub, "u@example.com", n), "email_verified", false)
		}},
		{"wrong nonce", "google", "failed", func(string) map[string]any { return googleClaims(sub, email, "stale") }},
		{"wrong audience", "google", "failed", func(n string) map[string]any { return with(googleClaims(sub, email, n), "aud", "another-app") }},
		{"wrong issuer", "google", "failed", func(n string) map[string]any { return with(googleClaims(sub, email, n), "iss", "https://evil.example") }},
		{"expired", "google", "failed", func(n string) map[string]any {
			return with(googleClaims(sub, email, n), "exp", time.Now().Add(-time.Hour).Unix())
		}},
		{"work account", "microsoft", "work", func(n string) map[string]any { return ms("11111111-1111-1111-1111-111111111111", n) }},
	} {
		b := newBrowser(t, srv)
		state, nonce := startLogin(b, map[string]any{"provider": tc.provider})
		idp.claims = tc.claims(nonce)
		if to := finishLogin(b, state); to != "/login?error="+tc.want {
			t.Errorf("%s: %s", tc.name, to)
		}
		if code, _ := b.do("GET", "/api/v1/auth/me", nil); code != 401 {
			t.Errorf("%s: signed in (%d)", tc.name, code)
		}
	}
	b3 := newBrowser(t, srv)
	state, nonce = startLogin(b3, map[string]any{"provider": "microsoft"})
	idp.claims = ms(personalTenant, nonce)
	if to := finishLogin(b3, state); to != "/app" {
		t.Fatalf("personal Microsoft account: %s", to)
	}

	// Another browser cannot finish a sign-in it did not start.
	state, nonce = startLogin(newBrowser(t, srv), map[string]any{"provider": "google"})
	idp.claims = googleClaims(sub, email, nonce)
	victim := newBrowser(t, srv)
	startLogin(victim, map[string]any{"provider": "google"}) // has a cookie, of its own sign-in
	if to := finishLogin(victim, state); to != "/login?error=failed" {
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

// An existing account opens with Google or Microsoft: at once when both the
// provider and we know whose address it is, otherwise after its password was
// entered one time.
func TestLoginLinksExistingAccount(t *testing.T) {
	srv := setup(t)
	idp := newOIDC(t)
	m := testConns
	m.Google = connections.GoogleApp{ClientID: "g-app", ClientSecret: "g-secret", RedirectURL: "https://panel.example/cb"}
	m.GoogleTokenURL, m.Authority = idp.srv.URL, idp.srv.URL
	ctx := context.Background()
	const pw = "a long enough password"
	hash, _ := auth.HashPassword(pw)
	n := 0
	unique := func(domain string) string { n++; return fmt.Sprintf("l%d-%d@%s", n, time.Now().UnixNano(), domain) }

	google := func(b *browser, sub, email, hd string) string {
		t.Helper()
		state, nonce := startLogin(b, map[string]any{"provider": "google"})
		idp.claims = googleClaims(sub, email, nonce)
		if hd != "" {
			idp.claims["hd"] = hd
		}
		return finishLogin(b, state)
	}
	microsoft := func(b *browser, oid, email string) string {
		t.Helper()
		state, nonce := startLogin(b, map[string]any{"provider": "microsoft"})
		idp.claims = microsoftClaims(idp.srv.URL, personalTenant, oid, email, nonce)
		return finishLogin(b, state)
	}
	operatorUser := func(domain string) string { // made by the operator, in the default org
		t.Helper()
		email := unique(domain)
		if _, err := testDB.CreateUser(ctx, email, hash, "viewer"); err != nil {
			t.Fatal(err)
		}
		return email
	}
	signUp := func(domain string) string { // anyone could have typed this address
		t.Helper()
		email := unique(domain)
		if _, _, err := testDB.SignUp(ctx, email, pgstate.OrgPersonal, email, hash); err != nil {
			t.Fatal(err)
		}
		return email
	}
	signedInAs := func(b *browser, email string) {
		t.Helper()
		if _, me := b.do("GET", "/api/v1/auth/me", nil); me["email"] != email {
			t.Fatalf("signed in as %v, want %s", me, email)
		}
	}
	login := func(b *browser, email, password string) int {
		t.Helper()
		code, _ := b.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
		return code
	}
	const app, exists = "/app", "/login?error=exists"

	t.Run("at once", func(t *testing.T) {
		gmail, workspace, hotmail := operatorUser("gmail.com"), operatorUser("firm.example"), operatorUser("hotmail.com")
		b := newBrowser(t, srv)
		if to := google(b, "g:"+gmail, gmail, ""); to != app {
			t.Fatalf("gmail: %s", to)
		}
		signedInAs(b, gmail)
		if code := login(newBrowser(t, srv), gmail, pw); code != 200 {
			t.Errorf("the password stopped working: %d", code)
		}
		if to := google(newBrowser(t, srv), "g:"+workspace, workspace, "firm.example"); to != app {
			t.Errorf("Google Workspace: %s", to)
		}
		if to := microsoft(newBrowser(t, srv), "m:"+hotmail, hotmail); to != app {
			t.Errorf("hotmail: %s", to)
		}
		// Another Google account now holding the address is someone else.
		if to := google(newBrowser(t, srv), "g2:"+gmail, gmail, ""); to != exists {
			t.Errorf("second Google account: %s", to)
		}
	})

	t.Run("account that already signs in with a provider", func(t *testing.T) {
		email := unique("outlook.com")
		if to := google(newBrowser(t, srv), "g:"+email, email, ""); to != app {
			t.Fatalf("sign-up: %s", to)
		}
		b := newBrowser(t, srv)
		if to := microsoft(b, "m:"+email, email); to != app {
			t.Fatalf("Microsoft: %s", to)
		}
		signedInAs(b, email)
	})

	t.Run("two-factor authentication is still asked", func(t *testing.T) {
		email := operatorUser("gmail.com")
		loginWithMFA(t, newBrowser(t, srv), email, pw)
		b := newBrowser(t, srv)
		if to := google(b, "g:"+email, email, ""); to != app {
			t.Fatalf("sign-in: %s", to)
		}
		if _, me := b.do("GET", "/api/v1/auth/me", nil); me["mfa_ok"] != false {
			t.Fatalf("me: %v", me)
		}
		if code, _ := b.do("GET", "/api/v1/pairs", nil); code != 401 {
			t.Fatalf("pairs before the code: %d", code)
		}
	})

	t.Run("disabled user", func(t *testing.T) {
		email := operatorUser("gmail.com")
		u, _ := testDB.UserByEmail(ctx, email)
		if err := testDB.UpdateUser(ctx, u.ID, "viewer", true); err != nil {
			t.Fatal(err)
		}
		if to := google(newBrowser(t, srv), "g:"+email, email, ""); to != "/login?error=disabled" {
			t.Fatalf("sign-in: %s", to)
		}
	})

	t.Run("after the password", func(t *testing.T) {
		for name, tc := range map[string]struct {
			email string
			start func(b *browser, email string) string
		}{
			"signed up with a password":             {signUp("gmail.com"), func(b *browser, e string) string { return google(b, "g:"+e, e, "") }},
			"Google with another company's address": {operatorUser("firm.example"), func(b *browser, e string) string { return google(b, "g:"+e, e, "") }},
			"Microsoft with a Gmail address":        {operatorUser("gmail.com"), func(b *browser, e string) string { return microsoft(b, "m:"+e, e) }},
		} {
			b := newBrowser(t, srv)
			if to := tc.start(b, tc.email); to != exists {
				t.Errorf("%s: first time: %s", name, to)
			}
			if code, _ := b.do("GET", "/api/v1/auth/me", nil); code != 401 {
				t.Errorf("%s: signed in without the password", name)
			}
			if code := login(b, tc.email, "not the password"); code != 401 {
				t.Errorf("%s: wrong password: %d", name, code)
			}
			if to := tc.start(newBrowser(t, srv), tc.email); to != exists {
				t.Errorf("%s: linked by a wrong password: %s", name, to)
			}
			if code := login(b, tc.email, pw); code != 200 {
				t.Errorf("%s: password: %d", name, code)
			}
			b = newBrowser(t, srv)
			if to := tc.start(b, tc.email); to != app {
				t.Errorf("%s: next time: %s", name, to)
				continue
			}
			signedInAs(b, tc.email)
		}
	})

	t.Run("password of another account links nothing", func(t *testing.T) {
		mine, other := signUp("gmail.com"), signUp("gmail.com")
		b := newBrowser(t, srv)
		google(b, "g:"+mine, mine, "")
		if code := login(b, other, pw); code != 200 {
			t.Fatalf("password: %d", code)
		}
		if to := google(newBrowser(t, srv), "g:"+mine, mine, ""); to != exists {
			t.Fatalf("next sign-in: %s", to)
		}
	})
}
