package api_test

import (
	"strings"
	"testing"
	"time"
)

func TestForgotPassword(t *testing.T) {
	srv := setup(t)
	mails := make(chan [2]string, 8)
	testAPI.PublicURL = "https://example.test"
	testAPI.SendReset = func(to, link, lang string) error { mails <- [2]string{to, link}; return nil }
	boss, email := newAccount(t, srv, "company")

	ask := func(addr string) int {
		code, _ := call(t, srv, "POST", "/api/v1/auth/forgot", "", map[string]any{"email": addr, "lang": "tr"})
		return code
	}
	if code := ask("nobody@example.test"); code != 202 {
		t.Fatalf("unknown address: %d", code)
	}
	if code := ask(email); code != 202 {
		t.Fatalf("known address: %d", code)
	}
	var mail [2]string
	select {
	case mail = <-mails:
	case <-time.After(5 * time.Second):
		t.Fatal("no mail")
	}
	if mail[0] != email || !strings.HasPrefix(mail[1], "https://example.test/login#reset=") {
		t.Fatalf("mail: %v", mail)
	}
	ask(email) // a second one right away is not sent
	select {
	case m := <-mails:
		t.Fatalf("second mail: %v", m)
	case <-time.After(300 * time.Millisecond):
	}
	token := mail[1][strings.Index(mail[1], "=")+1:]
	for range 30 { // guessing until locked out
		call(t, srv, "POST", "/api/v1/auth/login", "", map[string]any{"email": email, "password": "a wrong guess"})
	}
	reset := func(tok, pw string) int {
		code, _ := call(t, srv, "POST", "/api/v1/auth/reset", "", map[string]any{"token": tok, "password": pw})
		return code
	}
	if code := reset(token, "short"); code != 400 {
		t.Fatalf("short password: %d", code)
	}
	if code := reset("nonsense", "a new long password"); code != 400 {
		t.Fatalf("wrong token: %d", code)
	}
	if code := reset(token, "a new long password"); code != 204 {
		t.Fatalf("reset: %d", code)
	}
	if code := reset(token, "another long password"); code != 400 {
		t.Fatalf("token used twice: %d", code)
	}
	if code, _ := boss.do("GET", "/api/v1/pairs", nil); code != 401 {
		t.Fatalf("the old sign-in still works: %d", code)
	}
	if code, out := call(t, srv, "POST", "/api/v1/auth/login", "", map[string]any{"email": email, "password": "a new long password"}); code != 200 {
		t.Fatalf("sign in with the new password: %d %s", code, out)
	}
}

// Which endings of a transfer are mailed is the user's own choice.
func TestMailChoice(t *testing.T) {
	srv := setup(t)
	user, _ := newAccount(t, srv, "personal")
	if _, me := user.do("GET", "/api/v1/auth/me", nil); me["mail_tell"] != nil {
		t.Fatalf("to begin with: %v", me)
	}
	if code, out := user.do("PUT", "/api/v1/auth/mail", map[string]any{"tell": "stopped"}); code != 204 {
		t.Fatalf("choose: %d %v", code, out)
	}
	if _, me := user.do("GET", "/api/v1/auth/me", nil); me["mail_tell"] != "stopped" {
		t.Fatalf("after: %v", me)
	}
	if code, _ := user.do("PUT", "/api/v1/auth/mail", map[string]any{"tell": "sometimes"}); code != 400 {
		t.Fatalf("nonsense: %d", code)
	}
}

// The daily mail is given out once a day, with what that user moved.
func TestDailySummary(t *testing.T) {
	srv := setup(t)
	user, email := newAccount(t, srv, "personal")
	if code, out := user.do("PUT", "/api/v1/auth/mail", map[string]any{"tell": "daily"}); code != 204 {
		t.Fatalf("choose: %d %v", code, out)
	}
	upload(t, user, "files/s", "a.txt")
	due := func() int {
		list, err := testDB.DueSummaries(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if s.Email == email {
				return len(s.Transfers)
			}
		}
		return 0
	}
	if n := due(); n != 1 {
		t.Fatalf("first: %d", n)
	}
	if n := due(); n != 0 {
		t.Fatalf("again the same day: %d", n)
	}
}
