package onedrive

import "testing"

func TestTarget(t *testing.T) {
	for _, c := range []struct{ host, path, drive, prefix string }{
		{"me", "/Backup/x", "/me/drive", "Backup/x"},
		{"me", "", "/me/drive", ""},
		{"users", "/ali@corp.example/Documents", "/users/ali@corp.example/drive", "Documents"},
		{"users", "/ali@corp.example", "/users/ali@corp.example/drive", ""},
		{"sites", "/corp.sharepoint.com,1a,2b/Shared", "/sites/corp.sharepoint.com%2C1a%2C2b/drive", "Shared"},
		{"b!abc", "/f", "/drives/b%21abc", "f"},
	} {
		d, p, err := Target(c.host, c.path)
		if err != nil || d != c.drive || p != c.prefix {
			t.Errorf("Target(%q, %q) = %q, %q, %v; want %q, %q", c.host, c.path, d, p, err, c.drive, c.prefix)
		}
	}
	for _, c := range [][2]string{{"", "/x"}, {"users", ""}, {"users", "/"}, {"sites", "//x"}} {
		if _, _, err := Target(c[0], c[1]); err == nil {
			t.Errorf("Target(%q, %q) accepted", c[0], c[1])
		}
	}
}

func TestOpenDriveURL(t *testing.T) {
	t.Setenv("MS_GRAPH_TOKEN", "t")
	s, err := Open("users", "/ali@corp.example/Docs", "https://graph.example/v1.0/")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.DriveURL(); got != "https://graph.example/v1.0/users/ali@corp.example/drive" || s.prefix != "Docs" {
		t.Fatalf("drive %q prefix %q", got, s.prefix)
	}
}
