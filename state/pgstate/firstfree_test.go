package pgstate

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// New accounts get 10 GB a month; those there before the change keep their 50.
func TestFirstMembersKeepFiftyGB(t *testing.T) {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	ctx := context.Background()
	open := func() *DB {
		db, err := Open(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		db.FreeBytes = DefaultFreeGB * 1e9
		t.Cleanup(db.Close)
		return db
	}
	db := open()
	join := func() int64 {
		m := fmt.Sprintf("first-%d@example.com", time.Now().UnixNano())
		o, _, err := db.SignUp(ctx, m, OrgPersonal, m, "x")
		if err != nil {
			t.Fatal(err)
		}
		return o.ID
	}
	limit := func(org int64) int64 {
		a, err := db.Allowance(WithOrg(ctx, org))
		if err != nil {
			t.Fatal(err)
		}
		return a.Limit
	}
	old := join()
	// as the database was before the change
	if _, err := db.pool.Exec(ctx, `ALTER TABLE orgs DROP COLUMN IF EXISTS first_free_bytes`); err != nil {
		t.Fatal(err)
	}
	db = open()
	if got := limit(old); got != 50e9 {
		t.Fatalf("an account from before: %d", got)
	}
	db = open() // a second start must not raise the newcomers
	newcomer := join()
	db = open()
	if got := limit(newcomer); got != 10e9 {
		t.Fatalf("a new account: %d", got)
	}
}
