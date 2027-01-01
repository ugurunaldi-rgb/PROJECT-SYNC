package api_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

func TestInvite(t *testing.T) {
	srv := setup(t)
	testDB.FreeBytes = 50e9
	join := func(invite string) (*browser, string) {
		b := newBrowser(t, srv)
		email := fmt.Sprintf("inv-%d@example.com", time.Now().UnixNano())
		if code, body := b.do("POST", "/api/v1/auth/signup", map[string]any{"email": email,
			"password": "a long enough password", "invite": invite}); code != 200 {
			t.Fatalf("signup: %d %v", code, body)
		}
		return b, email
	}
	get := func(b *browser) map[string]any {
		code, body := b.do("GET", "/api/v1/invite", nil)
		if code != 200 {
			t.Fatalf("invite: %d %v", code, body)
		}
		return body
	}
	limit := func(b *browser) float64 {
		_, u := b.do("GET", "/api/v1/usage", nil)
		return u["allowance"].(map[string]any)["limit_bytes"].(float64)
	}
	// moved copies 100 MB in the account and confirms its mail address.
	moved := func(email string, confirm bool) {
		ctx := context.Background()
		u, err := testDB.UserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if confirm {
			if err := testDB.MarkEmailOK(ctx, u.ID); err != nil {
				t.Fatal(err)
			}
		}
		if err := testDB.RecordTransfer(pgstate.WithOrg(ctx, u.OrgID), 1e8, 1); err != nil {
			t.Fatal(err)
		}
	}

	host, _ := join("")
	code := get(host)["code"].(string)
	if len(code) < 8 || get(host)["code"] != code {
		t.Fatalf("code %q must be kept", code)
	}
	guest, guestMail := join(code)
	if v := get(host); v["joined"] != 1.0 || v["counted"] != 0.0 || v["bonus_bytes"] != 0.0 {
		t.Fatalf("nothing moved yet: %v", v)
	}
	moved(guestMail, false)
	if v := get(host); v["counted"] != 0.0 {
		t.Fatalf("an unconfirmed address counts: %v", v)
	}
	moved(guestMail, true)
	if v := get(host); v["counted"] != 1.0 || v["bonus_bytes"] != 5e9 {
		t.Fatalf("after confirm: %v", v)
	}
	if limit(host) != 55e9 || limit(guest) != 55e9 {
		t.Fatalf("limits: %v %v", limit(host), limit(guest))
	}
	// Made in the database: the sign-up page allows only a few per address.
	for i := range 11 {
		m := fmt.Sprintf("inv-%d-%d@example.com", i, time.Now().UnixNano())
		o, _, err := testDB.SignUp(context.Background(), m, pgstate.OrgPersonal, m, "x")
		if err != nil {
			t.Fatal(err)
		}
		if err := testDB.SetInviter(context.Background(), o.ID, code); err != nil {
			t.Fatal(err)
		}
		moved(m, true)
	}
	if v := get(host); v["bonus_bytes"] != 50e9 || limit(host) != 100e9 {
		t.Fatalf("cap: %v", v)
	}
	join("no-such-code") // an unknown code never stops a sign-up
}

// The code also arrives when the newcomer signs up with Google or Microsoft,
// in a browser and in the app.
func TestInviteWithProvider(t *testing.T) {
	srv := setup(t)
	idp := newOIDC(t)
	m := testConns
	m.Google = connections.GoogleApp{ClientID: "g-app", ClientSecret: "g-secret", RedirectURL: "https://panel.example/cb"}
	m.GoogleTokenURL, m.Authority = idp.srv.URL, idp.srv.URL
	stamp := time.Now().UnixNano()

	sign := func(who string, extra map[string]any) *browser {
		b := newBrowser(t, srv)
		in := map[string]any{"provider": "google"}
		for k, v := range extra {
			in[k] = v
		}
		state, nonce := startLogin(b, in)
		idp.claims = googleClaims(fmt.Sprintf("%s-%d", who, stamp), fmt.Sprintf("%s-%d@gmail.com", who, stamp), nonce)
		if to := finishLogin(b, state); to != "/app" {
			t.Fatalf("%s: %s", who, to)
		}
		return b
	}
	inviter := sign("inviter", nil)
	_, inv := inviter.do("GET", "/api/v1/invite", nil)
	sign("friend", map[string]any{"invite": inv["code"]})
	if _, got := inviter.do("GET", "/api/v1/invite", nil); got["joined"] != float64(1) {
		t.Fatalf("invite: %v", got)
	}
}
