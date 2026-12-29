package api_test

import (
	"testing"
)

func TestDuplicatesAreFoundAndOnlyProvenCopiesDeleted(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	mate, _ := newColleague(t, srv, boss)
	upload(t, boss, "files/a", "twin.txt")
	upload(t, boss, "files/b", "twin.txt")

	var out struct {
		Groups []struct {
			Files []struct{ Connection, Path string }
		}
	}
	if code := mate.get("/api/v1/duplicates", &out); code != 200 || len(out.Groups) != 1 || len(out.Groups[0].Files) != 2 {
		t.Fatalf("scan: %d %+v", code, out)
	}
	at := func(p string) map[string]string { return map[string]string{"connection": "drive", "path": p} }
	del := func(keep, remove string) int {
		code, _ := mate.do("POST", "/api/v1/duplicates/delete", map[string]any{"keep": at(keep), "remove": at(remove)})
		return code
	}
	if code := del("files/a/twin.txt", "files/a/twin.txt"); code != 400 {
		t.Errorf("a file as its own copy: %d", code)
	}
	if code := del("files/a/gone.txt", "files/b/twin.txt"); code != 404 {
		t.Errorf("kept file missing: %d", code)
	}
	if code := del("files/a/twin.txt", "files/b/twin.txt"); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if code := mate.get("/api/v1/duplicates", &out); code != 200 || len(out.Groups) != 0 {
		t.Errorf("after: %d %+v", code, out)
	}
}

func TestDuplicateDeleteRefusesOtherContentAndTheSameAccountTwice(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	upload(t, boss, "files/a", "one.txt") // as long as two.txt, other content
	upload(t, boss, "files/a", "two.txt")
	if code, out := boss.do("POST", "/api/v1/connections", map[string]any{"name": "again", "kind": "s3_keys", "meta": map[string]string{"region": "us-east-1"},
		"secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
		t.Fatalf("connection: %d %v", code, out)
	}
	del := func(keepConn, keep, removeConn, remove string) int {
		code, _ := boss.do("POST", "/api/v1/duplicates/delete", map[string]any{
			"keep": map[string]string{"connection": keepConn, "path": keep}, "remove": map[string]string{"connection": removeConn, "path": remove}})
		return code
	}
	if code := del("drive", "files/a/one.txt", "drive", "files/a/two.txt"); code != 409 {
		t.Errorf("other content: %d", code)
	}
	if code := del("drive", "files/a/one.txt", "again", "files/a/one.txt"); code != 409 {
		t.Errorf("one file through two connections: %d", code)
	}
}

// A two-way sync never deletes, so it does not stand in the way of deleting.
func TestDuplicateDeleteAllowedInTwoWayFolder(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	upload(t, boss, "files/a", "twin.txt")
	upload(t, boss, "files/b", "twin.txt")
	if code, out := boss.do("POST", "/api/v1/pairs", map[string]any{"name": "p", "mode": "bisync", "enabled": true, "max_delete": -1,
		"source_folder": "files/a", "source_connection": "drive", "destination_folder": "files/b", "destination_connection": "drive"}); code != 201 {
		t.Fatalf("pair: %d %v", code, out)
	}
	at := func(f string) map[string]string {
		return map[string]string{"connection": "drive", "path": "files/" + f + "/twin.txt"}
	}
	if code, out := boss.do("POST", "/api/v1/duplicates/delete", map[string]any{"keep": at("a"), "remove": at("b")}); code != 200 {
		t.Fatalf("delete: %d %v", code, out)
	}
}

// Deleting from a folder whose deletions a sync carries over could take the
// kept copy with it, so it is refused.
func TestDuplicateDeleteRefusesFoldersThatSyncDeletions(t *testing.T) {
	for name, c := range map[string]struct {
		pair    map[string]any
		refused string // the folder that must not be deleted from
	}{
		"deletions mirrored":        {map[string]any{"delete_missing": true}, "a"},
		"deletions mirrored, saved": {map[string]any{"delete_missing": true, "enabled": false}, "a"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := setup(t)
			boss, _ := newAccount(t, srv, "company")
			upload(t, boss, "files/a", "twin.txt")
			upload(t, boss, "files/b", "twin.txt")
			pair := map[string]any{"name": "p", "source_folder": "files/a", "source_connection": "drive",
				"destination_folder": "files/b", "destination_connection": "drive", "enabled": true, "max_delete": -1}
			for k, v := range c.pair {
				pair[k] = v
			}
			if code, out := boss.do("POST", "/api/v1/pairs", pair); code != 201 {
				t.Fatalf("pair: %d %v", code, out)
			}
			other := map[string]string{"a": "b", "b": "a"}[c.refused]
			at := func(f string) map[string]string {
				return map[string]string{"connection": "drive", "path": "files/" + f + "/twin.txt"}
			}
			if code, out := boss.do("POST", "/api/v1/duplicates/delete", map[string]any{"keep": at(other), "remove": at(c.refused)}); code != 409 {
				t.Errorf("delete from %s: %d %v", c.refused, code, out)
			}
		})
	}
}
