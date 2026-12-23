package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
)

// browser is a cookie-carrying client like the panel.
type browser struct {
	t    *testing.T
	srv  *httptest.Server
	c    *http.Client
	csrf bool
}

func newBrowser(t *testing.T, srv *httptest.Server) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, srv: srv, c: &http.Client{Jar: jar}, csrf: true}
}

func (b *browser) do(method, path string, body any) (int, map[string]any) {
	b.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, b.srv.URL+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if b.csrf {
		req.Header.Set("X-CloudSync", "1")
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// get reads an answer that is not a JSON object.
func (b *browser) get(path string, out any) int {
	b.t.Helper()
	resp, err := b.c.Get(b.srv.URL + path)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	_ = json.NewDecoder(resp.Body).Decode(out)
	return resp.StatusCode
}

func mkUser(t *testing.T, role string) (email, pw string) {
	email = fmt.Sprintf("%s-%d@example.com", role, time.Now().UnixNano())
	pw = "a long enough password"
	hash, _ := auth.HashPassword(pw)
	if _, err := testDB.CreateUser(context.Background(), email, hash, role); err != nil {
		t.Fatal(err)
	}
	return email, pw
}

// loginWithMFA enrolls TOTP on first login and returns the secret.
func loginWithMFA(t *testing.T, b *browser, email, pw string) string {
	t.Helper()
	code, me := b.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": pw})
	if code != 200 || me["mfa_enrolled"] != false {
		t.Fatalf("login: %d %v", code, me)
	}
	if code, _ := b.do("GET", "/api/v1/pairs", nil); code != 401 {
		t.Fatalf("pairs before mfa: %d", code)
	}
	code, setup := b.do("POST", "/api/v1/auth/mfa/setup", nil)
	secret, _ := setup["secret"].(string)
	if code != 200 || secret == "" || !strings.HasPrefix(setup["uri"].(string), "otpauth://") {
		t.Fatalf("setup: %d %v", code, setup)
	}
	if code, _ := b.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": "000000"}); code != 401 {
		t.Fatalf("wrong code: %d", code)
	}
	otp, _ := auth.TOTPCode(secret, time.Now())
	if code, me := b.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": otp}); code != 200 || me["mfa_ok"] != true {
		t.Fatalf("verify: %d %v", code, me)
	}
	return secret
}

// Reloading the setup page must not invalidate a QR code already scanned.
func TestMFASetupReload(t *testing.T) {
	srv := setup(t)
	email, pw := mkUser(t, "admin")
	login := map[string]string{"email": email, "password": pw}
	first, second := newBrowser(t, srv), newBrowser(t, srv)
	first.do("POST", "/api/v1/auth/login", login)
	second.do("POST", "/api/v1/auth/login", login)
	_, a := first.do("POST", "/api/v1/auth/mfa/setup", nil)
	_, b := second.do("POST", "/api/v1/auth/mfa/setup", nil)
	if a["secret"] == nil || a["secret"] != b["secret"] {
		t.Fatal("second setup call replaced the pending secret")
	}
	if uri, _ := a["uri"].(string); !strings.Contains(uri, "FlingSync%20%28127.0.0.1%29:") {
		t.Fatalf("issuer does not name the server: %s", strings.Split(uri, "?")[0])
	}
	otp, _ := auth.TOTPCode(a["secret"].(string), time.Now())
	if code, me := first.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": otp}); code != 200 || me["mfa_ok"] != true {
		t.Fatalf("verify: %d %v", code, me)
	}
	// the stored secret must also work at the next sign-in, one step later
	next, _ := auth.TOTPCode(a["secret"].(string), time.Now().Add(30*time.Second))
	if code, me := second.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": next}); code != 200 || me["mfa_ok"] != true {
		t.Fatalf("later sign-in: %d %v", code, me)
	}
}

func TestLoginMFAAndRoles(t *testing.T) {
	srv := setup(t)

	// viewer: read only
	ve, vp := mkUser(t, "viewer")
	viewer := newBrowser(t, srv)
	secret := loginWithMFA(t, viewer, ve, vp)
	if code, _ := viewer.do("GET", "/api/v1/pairs", nil); code != 200 {
		t.Fatalf("viewer read: %d", code)
	}
	if code, _ := viewer.do("POST", "/api/v1/pairs", map[string]any{"name": "x", "source": "/a", "destination": "/b"}); code != 403 {
		t.Fatalf("viewer create: %d", code)
	}
	if code, _ := viewer.do("GET", "/api/v1/users", nil); code != 403 {
		t.Fatalf("viewer users: %d", code)
	}
	if code, _ := viewer.do("GET", "/api/v1/connections", nil); code != 200 {
		t.Fatalf("viewer list connections: %d", code)
	}
	if code, _ := viewer.do("POST", "/api/v1/connections", map[string]any{"name": "x", "kind": "s3_keys"}); code != 403 {
		t.Fatalf("viewer create connection: %d", code)
	}

	// second login of an enrolled user: replaying the same code fails
	again := newBrowser(t, srv)
	if code, me := again.do("POST", "/api/v1/auth/login", map[string]string{"email": ve, "password": vp}); code != 200 || me["mfa_enrolled"] != true {
		t.Fatalf("relogin: %d %v", code, me)
	}
	otp, _ := auth.TOTPCode(secret, time.Now())
	if code, _ := again.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": otp}); code != 401 {
		t.Fatalf("replayed code accepted: %d", code)
	}
	if code, _ := again.do("POST", "/api/v1/auth/mfa/setup", nil); code != 409 {
		t.Fatalf("re-setup allowed: %d", code)
	}

	// operator: can create and run, cannot delete
	oe, op := mkUser(t, "operator")
	oper := newBrowser(t, srv)
	loginWithMFA(t, oper, oe, op)
	name := fmt.Sprintf("op-%d", time.Now().UnixNano())
	if code, body := oper.do("POST", "/api/v1/pairs", map[string]any{"name": name, "source": "/tmp/a", "destination": "/tmp/b"}); code != 201 {
		t.Fatalf("operator create: %d %v", code, body)
	}
	oper.csrf = false
	if code, _ := oper.do("POST", "/api/v1/pairs/"+name+"/run", nil); code != 403 {
		t.Fatalf("write without CSRF header: %d", code)
	}
	oper.csrf = true
	if code, _ := oper.do("POST", "/api/v1/pairs/"+name+"/run", nil); code != 202 {
		t.Fatalf("operator run: %d", code)
	}
	if code, _ := oper.do("DELETE", "/api/v1/pairs/"+name, nil); code != 403 {
		t.Fatalf("operator delete: %d", code)
	}

	// admin: users and audit
	ae, ap := mkUser(t, "admin")
	admin := newBrowser(t, srv)
	loginWithMFA(t, admin, ae, ap)
	if code, _ := admin.do("DELETE", "/api/v1/pairs/"+name, nil); code != 204 {
		t.Fatalf("admin delete: %d", code)
	}
	code, created := admin.do("POST", "/api/v1/users", map[string]string{"email": "New-" + ve, "password": "another long password", "role": "viewer"})
	if code != 201 || created["email"] != strings.ToLower("new-"+ve) {
		t.Fatalf("create user: %d %v", code, created)
	}
	if code, _ := admin.do("POST", "/api/v1/users", map[string]string{"email": "z@x.y", "password": "short", "role": "viewer"}); code != 400 {
		t.Fatalf("short password: %d", code)
	}
	id := int(created["id"].(float64))
	if code, _ := admin.do("PUT", fmt.Sprintf("/api/v1/users/%d", id), map[string]any{"role": "operator", "disabled": true}); code != 200 {
		t.Fatalf("update user: %d", code)
	}
	meCode, me := admin.do("GET", "/api/v1/auth/me", nil)
	if meCode != 200 || me["role"] != "admin" {
		t.Fatalf("me: %v", me)
	}
	if code, _ := admin.do("PUT", "/api/v1/users/0", map[string]any{"role": "viewer"}); code != 404 {
		t.Fatalf("missing user: %d", code)
	}
	// disabling a user ends their sessions
	if code, _ := admin.do("GET", "/api/v1/users", nil); code != 200 {
		t.Fatalf("list users: %d", code)
	}
	u, _ := testDB.UserByEmail(context.Background(), ve)
	viewerID := int(u.ID)
	if code, _ := admin.do("PUT", fmt.Sprintf("/api/v1/users/%d", viewerID), map[string]any{"role": "viewer", "disabled": true}); code != 200 {
		t.Fatalf("disable viewer: %d", code)
	}
	if code, _ := viewer.do("GET", "/api/v1/pairs", nil); code != 401 {
		t.Fatalf("disabled user still in: %d", code)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/audit", nil)
	for _, c := range admin.c.Jar.Cookies(req.URL) {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var entries []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&entries)
	resp.Body.Close()
	actions := map[string]bool{}
	for _, e := range entries {
		actions[e["action"].(string)] = true
	}
	for _, a := range []string{"mfa.enroll", "login.mfa_fail", "pair.create", "pair.run", "pair.delete", "user.create", "user.update"} {
		if !actions[a] {
			t.Fatalf("audit missing %s (have %v)", a, actions)
		}
	}
	if code, _ := admin.do("POST", "/api/v1/auth/logout", nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := admin.do("GET", "/api/v1/auth/me", nil); code != 401 {
		t.Fatalf("after logout: %d", code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	srv := setup(t)
	e, _ := mkUser(t, "viewer")
	b := newBrowser(t, srv)
	for i := 0; i < 5; i++ {
		if code, _ := b.do("POST", "/api/v1/auth/login", map[string]string{"email": e, "password": "wrong password!"}); code != 401 {
			t.Fatalf("attempt %d: %d", i, code)
		}
	}
	if code, _ := b.do("POST", "/api/v1/auth/login", map[string]string{"email": e, "password": "a long enough password"}); code != 429 {
		t.Fatalf("not rate limited: %d", code)
	}
}

// The mobile apps get a session token instead of a cookie and send it as a
// bearer token; logging out ends it.
func TestAppSessionToken(t *testing.T) {
	srv := setup(t)
	email, pw := mkUser(t, "viewer")
	appCall := func(method, path, tok string, body any) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &buf)
		req.Header.Set("X-CloudSync-Client", "app")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if len(resp.Cookies()) > 0 {
			t.Fatalf("%s %s set a cookie for the app", method, path)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	code, me := appCall("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": pw})
	tok, _ := me["session_token"].(string)
	if code != 200 || tok == "" {
		t.Fatalf("login: %d %v", code, me)
	}
	if code, _ := appCall("GET", "/api/v1/pairs", tok, nil); code != 401 { // MFA still pending
		t.Fatalf("pairs before mfa: %d", code)
	}
	_, setup := appCall("POST", "/api/v1/auth/mfa/setup", tok, nil) // no CSRF header needed
	otp, _ := auth.TOTPCode(setup["secret"].(string), time.Now())
	if code, me := appCall("POST", "/api/v1/auth/mfa/verify", tok, map[string]string{"code": otp}); code != 200 || me["mfa_ok"] != true {
		t.Fatalf("verify: %d %v", code, me)
	}
	if code, _ := appCall("GET", "/api/v1/pairs", tok, nil); code != 200 {
		t.Fatalf("pairs: %d", code)
	}
	if code, _ := appCall("POST", "/api/v1/auth/logout", tok, nil); code >= 300 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := appCall("GET", "/api/v1/auth/me", tok, nil); code != 401 {
		t.Fatalf("me after logout: %d", code)
	}
	if code, _ := appCall("GET", "/api/v1/auth/me", "wrong-token", nil); code != 401 {
		t.Fatalf("bad token: %d", code)
	}
}
