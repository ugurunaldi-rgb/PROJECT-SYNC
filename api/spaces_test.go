package api_test

import (
	"fmt"
	"strings"
	"testing"
)

// The spaces joined from several clouds belong to the account, so the site and
// the phone show the same ones.
func TestJoinedSpaces(t *testing.T) {
	srv := setup(t)
	user, _ := newAccount(t, srv, "personal")
	if code, out := user.do("GET", "/api/v1/spaces", nil); code != 200 || out["spaces"] != nil {
		t.Fatalf("to begin with: %d %v", code, out)
	}
	two := [][]string{{"Drive", "Box"}, {"Dropbox", "OneDrive"}}
	if code, out := user.do("PUT", "/api/v1/spaces", map[string]any{"spaces": two}); code != 204 {
		t.Fatalf("save: %d %v", code, out)
	}
	if _, out := user.do("GET", "/api/v1/spaces", nil); fmt.Sprint(out["spaces"]) != "[[Drive Box] [Dropbox OneDrive]]" {
		t.Fatalf("after: %v", out)
	}
	other, _ := newAccount(t, srv, "personal")
	if _, out := other.do("GET", "/api/v1/spaces", nil); out["spaces"] != nil {
		t.Fatalf("another account sees them: %v", out)
	}
	if code, _ := user.do("PUT", "/api/v1/spaces", map[string]any{"spaces": [][]string{}}); code != 204 {
		t.Fatalf("none: %d", code)
	}
	if _, out := user.do("GET", "/api/v1/spaces", nil); fmt.Sprint(out["spaces"]) != "[]" {
		t.Fatalf("split apart must stay, not be forgotten: %v", out)
	}
	if code, _ := user.do("PUT", "/api/v1/spaces", map[string]any{"spaces": [][]string{{strings.Repeat("x", 200)}}}); code != 400 {
		t.Fatalf("a name too long: %d", code)
	}
}
