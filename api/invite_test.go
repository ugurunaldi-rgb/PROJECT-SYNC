package api_test

import (
	"context"
	"fmt"
	"testing"
	"time"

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
