package api_test

import (
	"context"
	"net/url"
	"path"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// send uploads a file and returns where it landed and its receipt.
func send(t *testing.T, b *browser, folder, name string) (landed, receipt string) {
	t.Helper()
	code, out := b.do("PUT", "/api/v1/connections/drive/upload?path="+url.QueryEscape(folder)+"&name="+url.QueryEscape(name), "content of "+name)
	if code != 201 {
		t.Fatalf("upload: %d %v", code, out)
	}
	landed, _ = out["path"].(string)
	receipt, _ = out["receipt"].(string)
	if receipt == "" {
		t.Fatalf("no receipt: %v", out)
	}
	return landed, receipt
}

func recall(b *browser, receipt string) int {
	code, _ := b.do("POST", "/api/v1/uploads/recall", map[string]any{"receipt": receipt})
	return code
}

func listed(t *testing.T, b *browser, folder string) []string {
	t.Helper()
	var out struct{ Entries []struct{ Name string } }
	if code := b.get("/api/v1/connections/drive/browse?path="+url.QueryEscape(folder), &out); code != 200 {
		t.Fatalf("browse: %d", code)
	}
	var names []string
	for _, e := range out.Entries {
		names = append(names, e.Name)
	}
	return names
}

func TestRecallDeletesOnlyWhatThatSendCreated(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	mate, _ := newColleague(t, srv, boss)
	_, first := send(t, boss, "files/a", "note.txt")
	second, receipt := send(t, boss, "files/a", "note.txt") // renamed, the first stays
	if path.Base(second) == "note.txt" {
		t.Fatalf("not renamed: %s", second)
	}
	if code := recall(mate, receipt); code != 403 {
		t.Errorf("another user's send: %d", code)
	}
	if code := recall(boss, receipt[:len(receipt)-4]+"AAAA"); code != 400 {
		t.Errorf("tampered receipt: %d", code)
	}
	if code := recall(boss, receipt); code != 200 {
		t.Fatalf("recall: %d", code)
	}
	if got := strings.Join(listed(t, boss, "files/a"), ","); got != "note.txt" {
		t.Errorf("left: %s", got)
	}
	if code := recall(boss, receipt); code != 404 {
		t.Errorf("second recall: %d", code)
	}
	_ = first
}

func TestRecallLeavesAFileThatChangedSince(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	_, receipt := send(t, boss, "files/a", "plan.txt")
	_, me := boss.do("GET", "/api/v1/auth/me", nil)
	org := int64(me["org"].(map[string]any)["id"].(float64))
	ctx := pgstate.WithOrg(context.Background(), org)
	pr, rel, err := testConns.OpenAt(ctx, "drive", "files/a/plan.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pr.Put(ctx, rel, strings.NewReader("edited by someone else"), provider.PutMeta{Size: 22}); err != nil {
		t.Fatal(err)
	}
	if code := recall(boss, receipt); code != 409 {
		t.Errorf("changed file: %d", code)
	}
	if got := listed(t, boss, "files/a"); len(got) != 1 {
		t.Errorf("left: %v", got)
	}
}

func TestRecallRefusesFoldersThatSyncDeletions(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	_, receipt := send(t, boss, "files/a", "x.txt")
	if code, out := boss.do("POST", "/api/v1/pairs", map[string]any{"name": "p", "source_folder": "files/a", "source_connection": "drive",
		"destination_folder": "files/b", "destination_connection": "drive", "enabled": true, "max_delete": -1, "mode": "bisync"}); code != 201 {
		t.Fatalf("pair: %d %v", code, out)
	}
	if code := recall(boss, receipt); code != 409 {
		t.Errorf("synced folder: %d", code)
	}
}
