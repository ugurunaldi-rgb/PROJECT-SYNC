package api_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/flingsend"
)

// The desktop app against the real server: sign in, send a folder, take it back.
func TestDesktopAppSendsAFolderAndTakesItBack(t *testing.T) {
	srv := setup(t)
	boss, email := newAccount(t, srv, "company")
	dir := filepath.Join(t.TempDir(), "Trip")
	for name, text := range map[string]string{"a.txt": "hello", "deep/b.txt": "there", "empty.txt": ""} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	c := &flingsend.Client{Base: srv.URL}
	if me, err := c.SignIn(ctx, email, longPassword, ""); err != nil || !me.MFAOK || c.Token == "" {
		t.Fatalf("sign in: %+v %v", me, err)
	}
	targets, err := c.Targets(ctx)
	if err != nil || len(targets) != 1 || targets[0].Name != "drive" {
		t.Fatalf("targets: %v %v", targets, err)
	}
	plan, err := flingsend.PlanSend(dir)
	if err != nil || len(plan.Files) != 3 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	var sent []flingsend.Item
	c.Send(ctx, "drive", "files/in", plan, func(i flingsend.Item) { sent = append(sent, i) })
	for _, i := range sent {
		if i.Error != "" || i.Receipt == "" {
			t.Fatalf("sent: %+v", i)
		}
	}
	if got := listed(t, boss, "files/in/Trip"); len(got) != 3 {
		t.Fatalf("there: %v", got)
	}
	for _, i := range sent {
		if err := c.Recall(ctx, i.Receipt); err != nil {
			t.Fatalf("recall %s: %v", i.Remote, err)
		}
	}
	var out struct{ Entries []struct{ Name string } }
	boss.get("/api/v1/connections/drive/browse?path=files%2Fin%2FTrip", &out)
	if len(out.Entries) != 0 {
		t.Errorf("left: %v", out.Entries)
	}
}
