package api_test

import (
	"fmt"
	"testing"
	"time"
)

// A new account is asked to accept the terms once; a cloud is accepted each
// time one is connected. Both are kept on record.
func TestTerms(t *testing.T) {
	srv := setup(t)
	email := fmt.Sprintf("terms-%d@example.com", time.Now().UnixNano())
	b := newBrowser(t, srv)
	code, me := b.do("POST", "/api/v1/auth/signup", map[string]string{"email": email, "password": "a long enough password", "account_type": "personal"})
	if code >= 300 || me["terms_due"] != true {
		t.Fatalf("signup: %d %v", code, me)
	}
	if code, _ := b.do("POST", "/api/v1/auth/terms", map[string]string{"version": ""}); code != 400 {
		t.Fatalf("accept without a version: %d", code)
	}
	if code, me := b.do("POST", "/api/v1/auth/terms", map[string]string{"version": "2026-12"}); code != 200 || me["terms_due"] != nil {
		t.Fatalf("accept: %d %v", code, me)
	}
	if _, me := b.do("GET", "/api/v1/auth/me", nil); me["terms_due"] != nil {
		t.Fatalf("still asked: %v", me)
	}
	if code, _ := b.do("POST", "/api/v1/auth/terms", map[string]string{"version": "2026-12", "cloud": "Dropbox"}); code != 200 {
		t.Fatalf("cloud: %d", code)
	}
	list, err := testDB.Consents(t.Context(), email)
	if err != nil || len(list) != 2 || list[0].Cloud != "" || list[1].Cloud != "Dropbox" || list[1].Version != "2026-12" {
		t.Fatalf("records: %+v %v", list, err)
	}
}
