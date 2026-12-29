package api_test

import "testing"

func TestPhotosToGather(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	upload(t, boss, "files/a", "sea.jpg")
	upload(t, boss, "files/a", "notes.txt")
	if code, out := boss.do("POST", "/api/v1/connections", map[string]any{"name": "home", "kind": "s3_keys", "meta": map[string]string{"region": "us-east-1"},
		"secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
		t.Fatalf("connection: %d %v", code, out)
	}
	var out struct {
		Sources []struct {
			Connection string
			Paths      []string
			Items      []struct{ Name string }
		}
	}
	if code := boss.get("/api/v1/photos?to=home&folder=files/Photos", &out); code != 200 || len(out.Sources) != 1 ||
		out.Sources[0].Connection != "drive" || len(out.Sources[0].Paths) != 1 || out.Sources[0].Paths[0] != "files/a/sea.jpg" {
		t.Errorf("photos: %d %+v", code, out)
	}
	if out.Sources[0].Items[0].Name != "sea.jpg" {
		t.Errorf("items: %+v", out.Sources[0].Items)
	}
	if code := boss.get("/api/v1/photos?to=home&folder=files/Photos&from=drive", &out); code != 200 || len(out.Sources) != 1 {
		t.Errorf("one cloud: %d %+v", code, out)
	}
	mate, _ := newColleague(t, srv, boss) // may write to drive only
	if code := mate.get("/api/v1/photos?to=home&folder=files/Photos", &out); code != 403 {
		t.Errorf("into a cloud without a right: %d", code)
	}
}
