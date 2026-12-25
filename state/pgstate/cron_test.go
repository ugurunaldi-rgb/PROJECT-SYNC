package pgstate_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// The syncs of an account stop while the site's team keeps its users out.
func TestBlockedAccountsDoNotSync(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	name := pairName(t)
	org, u, err := db.SignUp(ctx, name, pgstate.OrgPersonal, name+"@example.com", "x")
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.SavePair(pgstate.WithOrg(ctx, org.ID), pgstate.PairConfig{Name: name, Src: "file:///a", Dst: "file:///b", MaxDelete: -1,
		Enabled: true, Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.DeleteAccount(ctx, u.ID) })
	for _, blocked := range []bool{true, false} {
		if err := db.SetBlocked(ctx, u.ID, blocked); err != nil {
			t.Fatal(err)
		}
		ids, err := db.ClaimDue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if due := slices.Contains(ids, id); due == blocked {
			t.Errorf("blocked %v: due %v", blocked, due)
		}
	}
}

func TestCronClaim(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	id, err := db.SavePair(ctx, pgstate.PairConfig{Name: pairName(t), Src: "file:///a", Dst: "file:///b", MaxDelete: -1,
		Enabled: true, Cron: "CRON_TZ=Europe/Istanbul 0 2 * * *"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.DeletePair(ctx, id) })
	c, _ := db.PairConfig(ctx, id)
	if c.NextRun == nil || !c.NextRun.After(time.Now()) || c.NextRun.Sub(time.Now()) > 24*time.Hour {
		t.Fatalf("next run = %v", c.NextRun)
	}
	claim := func() bool {
		ids, err := db.ClaimDue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(ids, id)
	}
	if claim() {
		t.Fatal("claimed before its time")
	}
	if _, err := db.Pool().Exec(ctx, "UPDATE sync_pairs SET next_run_at = now() - interval '1 minute' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if !claim() {
		t.Fatal("due cron pair not claimed")
	}
	if claim() {
		t.Fatal("claimed twice")
	}
	c, _ = db.PairConfig(ctx, id)
	if c.NextRun == nil || !c.NextRun.After(time.Now()) {
		t.Fatalf("next run not advanced: %v", c.NextRun)
	}
	// Saving with the same cron keeps the schedule; clearing it removes it.
	before := *c.NextRun
	c.Cron = "CRON_TZ=Europe/Istanbul 0 2 * * *"
	if _, err := db.SavePair(ctx, c); err != nil {
		t.Fatal(err)
	}
	if c2, _ := db.PairConfig(ctx, id); c2.NextRun == nil || !c2.NextRun.Equal(before) {
		t.Fatalf("next run changed on re-save: %v vs %v", c2.NextRun, before)
	}
	c.Cron = ""
	if _, err := db.SavePair(ctx, c); err != nil {
		t.Fatal(err)
	}
	if c2, _ := db.PairConfig(ctx, id); c2.NextRun != nil || c2.Cron != "" {
		t.Fatalf("cron not cleared: %q %v", c2.Cron, c2.NextRun)
	}
}
