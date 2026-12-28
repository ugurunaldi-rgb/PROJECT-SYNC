package api_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
)

// Who chose two-step verification can turn it off again with a current code.
func TestMFADisable(t *testing.T) {
	srv := setup(t)
	login := map[string]string{"email": fmt.Sprintf("off-%d@example.com", time.Now().UnixNano()), "password": "a long enough password"}
	b := newBrowser(t, srv)
	if code, me := b.do("POST", "/api/v1/auth/signup", map[string]string{"email": login["email"], "password": login["password"], "account_type": "personal"}); code >= 300 || me["mfa_ok"] != true {
		t.Fatalf("signup: %d %v", code, me)
	}
	_, made := b.do("POST", "/api/v1/auth/mfa/setup", nil)
	secret, _ := made["secret"].(string)
	now, _ := auth.TOTPCode(secret, time.Now())
	if code, _ := b.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": now}); code != 200 {
		t.Fatalf("enroll: %d", code)
	}
	// a password alone must not be enough to turn it off
	half := newBrowser(t, srv)
	half.do("POST", "/api/v1/auth/login", login)
	next, _ := auth.TOTPCode(secret, time.Now().Add(30*time.Second))
	if code, _ := half.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"code": next}); code != 401 {
		t.Fatalf("disable before the second step: %d", code)
	}
	for _, bad := range []string{"000000", now} { // wrong, and already used
		if code, _ := b.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"code": bad}); code != 400 {
			t.Fatalf("disable with %s: %d", bad, code)
		}
	}
	code, me := b.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"code": next})
	if code != 200 || me["mfa_enrolled"] != false || me["mfa_ok"] != true {
		t.Fatalf("disable: %d %v", code, me)
	}
	if code, me := newBrowser(t, srv).do("POST", "/api/v1/auth/login", login); code != 200 || me["mfa_ok"] != true {
		t.Fatalf("sign-in after turning it off: %d %v", code, me)
	}

	// an account that requires it (the default one does) keeps it
	email, pw := mkUser(t, "viewer")
	held := newBrowser(t, srv)
	s := loginWithMFA(t, held, email, pw)
	again, _ := auth.TOTPCode(s, time.Now().Add(30*time.Second))
	if code, _ := held.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"code": again}); code != 409 {
		t.Fatalf("disable where required: %d", code)
	}
}
