package api_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestSignupAndTenantIsolation(t *testing.T) {
	srv := setup(t)
	stamp := time.Now().UnixNano()
	newAccount := func(kind, company string) (*browser, string) {
		b := newBrowser(t, srv)
		email := fmt.Sprintf("%s-%d@example.com", kind, time.Now().UnixNano())
		code, me := b.do("POST", "/api/v1/auth/signup", map[string]any{"email": email, "password": "a long enough password",
			"account_type": kind, "company": company})
		if code != 200 || me["mfa_ok"] != true || me["role"] != "admin" {
			t.Fatalf("signup %s: %d %v", kind, code, me)
		}
		return b, email
	}
	acme, acmeEmail := newAccount("company", fmt.Sprintf("Acme %d", stamp))
	solo, _ := newAccount("personal", "")

	// Bad input and a taken email.
	b := newBrowser(t, srv)
	for _, in := range []map[string]any{
		{"email": "no-at", "password": "a long enough password"},
		{"email": "x@example.com", "password": "short"},
		{"email": "y@example.com", "password": "a long enough password", "account_type": "company"},
	} {
		if code, _ := b.do("POST", "/api/v1/auth/signup", in); code != 400 {
			t.Fatalf("signup %v: %d", in, code)
		}
	}
	if code, _ := b.do("POST", "/api/v1/auth/signup", map[string]any{"email": acmeEmail, "password": "a long enough password"}); code != 409 {
		t.Fatalf("taken email: %d", code)
	}

	// Same connection name in two accounts; each sees only its own.
	for _, c := range []*browser{acme, solo} {
		if code, body := c.do("POST", "/api/v1/connections", map[string]any{"name": "drive", "kind": "s3_keys",
			"secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
			t.Fatalf("create: %d %v", code, body)
		}
		// Customers cannot reach the server's disk or its own credentials.
		if code, _ := c.do("POST", "/api/v1/pairs", map[string]any{"name": "backup", "source": "s3://a/x", "source_connection": "drive",
			"destination": "/tmp/backup"}); code != 403 {
			t.Fatalf("pair to a server path: %d", code)
		}
		if code, body := c.do("POST", "/api/v1/pairs", map[string]any{"name": "backup", "source_folder": "a/x", "source_connection": "drive",
			"destination_folder": "b/y", "destination_connection": "drive", "every_seconds": 3600}); code != 201 || body["source"] != "s3://a/x" {
			t.Fatalf("pair from folders: %d %v", code, body)
		}
	}
	_, list := solo.do("GET", "/api/v1/connections", nil)
	if n := len(list["connections"].([]any)); n != 1 {
		t.Fatalf("solo sees %d connections", n)
	}
	code, org := acme.do("GET", "/api/v1/org", nil)
	if code != 200 || org["kind"] != "company" || !strings.HasPrefix(org["name"].(string), "Acme") {
		t.Fatalf("org: %d %v", code, org)
	}
	if code, _ := solo.do("PUT", "/api/v1/org", map[string]any{"name": "Benim hesabım", "require_mfa": false}); code != 200 {
		t.Fatalf("rename org: %d", code)
	}
	// Another account's user ids are not reachable.
	if code, _ := solo.do("PUT", "/api/v1/users/1", map[string]any{"role": "viewer", "disabled": true}); code != 404 {
		t.Fatalf("cross-tenant user update: %d", code)
	}
	// Audit logs are per account.
	resp, err := solo.c.Get(srv.URL + "/api/v1/audit")
	if err != nil {
		t.Fatal(err)
	}
	audit, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(audit), "signup") || strings.Contains(string(audit), acmeEmail) {
		t.Fatal("audit leaked another account's events")
	}
	// Cleanup through each account.
	for _, c := range []*browser{acme, solo} {
		c.do("DELETE", "/api/v1/pairs/backup", nil)
		c.do("DELETE", "/api/v1/connections/drive", nil)
	}
}

// Users can delete their own account; the last user takes the account along,
// and the only admin of a company with other users cannot leave it orphaned.
func TestDeleteOwnAccount(t *testing.T) {
	srv := setup(t)
	pw := "a long enough password"
	signup := func(kind, company string) *browser {
		b := newBrowser(t, srv)
		email := fmt.Sprintf("del-%s-%d@example.com", kind, time.Now().UnixNano())
		if code, me := b.do("POST", "/api/v1/auth/signup", map[string]any{"email": email, "password": pw, "account_type": kind, "company": company}); code != 200 {
			t.Fatalf("signup: %d %v", code, me)
		}
		return b
	}
	solo := signup("personal", "")
	if code, _ := solo.do("DELETE", "/api/v1/auth/account", map[string]string{"password": "wrong password!!"}); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if code, out := solo.do("DELETE", "/api/v1/auth/account", map[string]string{"password": pw}); code != 200 || out["account_deleted"] != true {
		t.Fatalf("delete: %d %v", code, out)
	}
	if code, _ := solo.do("GET", "/api/v1/auth/me", nil); code != 401 {
		t.Fatalf("me after delete: %d", code)
	}

	co := signup("company", fmt.Sprintf("Del Co %d", time.Now().UnixNano()))
	if code, out := co.do("POST", "/api/v1/users", map[string]any{"email": fmt.Sprintf("member-%d@example.com", time.Now().UnixNano()), "password": pw, "role": "viewer"}); code != 201 {
		t.Fatalf("add user: %d %v", code, out)
	}
	if code, _ := co.do("DELETE", "/api/v1/auth/account", map[string]string{"password": pw}); code != 409 {
		t.Fatalf("last admin: %d", code)
	}
}
