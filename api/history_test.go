package api_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"path"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

const longPassword = "a long enough password"

func uniqueEmail(name string) string {
	return fmt.Sprintf("%s-%d@example.com", name, time.Now().UnixNano())
}

// newAccount signs up and connects a cloud named "drive".
func newAccount(t *testing.T, srv *httptest.Server, kind string) (*browser, string) {
	t.Helper()
	b, email := newBrowser(t, srv), uniqueEmail(kind)
	if code, me := b.do("POST", "/api/v1/auth/signup", map[string]any{"email": email, "password": longPassword, "account_type": kind, "company": "Acme"}); code != 200 {
		t.Fatalf("signup: %d %v", code, me)
	}
	if code, out := b.do("POST", "/api/v1/connections", map[string]any{"name": "drive", "kind": "s3_keys", "meta": map[string]string{"region": "us-east-1"},
		"secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
		t.Fatalf("connection: %d %v", code, out)
	}
	return b, email
}

// newColleague adds an operator to boss's account who may use all of "drive".
func newColleague(t *testing.T, srv *httptest.Server, boss *browser) (*browser, string) {
	t.Helper()
	email := uniqueEmail("mate")
	code, u := boss.do("POST", "/api/v1/users", map[string]any{"email": email, "password": longPassword, "role": "operator"})
	if code != 201 {
		t.Fatalf("user: %d %v", code, u)
	}
	id := strconv.Itoa(int(u["id"].(float64)))
	if code, out := boss.do("PUT", "/api/v1/users/"+id+"/access", []map[string]string{{"connection": "drive", "level": "write", "root": ""}}); code != 200 {
		t.Fatalf("access: %d %v", code, out)
	}
	b := newBrowser(t, srv)
	if code, me := b.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": longPassword}); code != 200 {
		t.Fatalf("login: %d %v", code, me)
	}
	return b, email
}

func upload(t *testing.T, b *browser, folder, name string) {
	t.Helper()
	if code, out := b.do("PUT", "/api/v1/connections/drive/upload?path="+url.QueryEscape(folder)+"&name="+url.QueryEscape(name), "content of "+name); code != 201 {
		t.Fatalf("upload %s: %d %v", name, code, out)
	}
}

// moved lists the record at p as "kind name", newest first.
func moved(t *testing.T, b *browser, p string) []string {
	t.Helper()
	code, out := b.do("GET", p, nil)
	if code != 200 {
		t.Fatalf("%s: %d %v", p, code, out)
	}
	list := []string{}
	for _, x := range out["transfers"].([]any) {
		e := x.(map[string]any)
		for _, it := range e["request"].(map[string]any)["items"].([]any) {
			list = append(list, e["kind"].(string)+" "+path.Base(it.(map[string]any)["path"].(string)))
		}
	}
	return list
}

// Everyone finds their own uploads, downloads and copies in the history, and
// nobody else's: not even an admin their colleagues'.
func TestHistoryIsPersonal(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	mate, mateEmail := newColleague(t, srv, boss)
	folder := fmt.Sprintf("files/h-%d", time.Now().UnixNano())
	upload(t, boss, folder, "bütçe.xlsx")
	upload(t, mate, folder, "tez.docx")
	mate.do("GET", "/api/v1/connections/drive/download?path="+url.QueryEscape(folder+"/bütçe.xlsx"), nil)

	const history = "/api/v1/transfers/history"
	if got := moved(t, boss, history); !slices.Equal(got, []string{"upload bütçe.xlsx"}) {
		t.Errorf("the admin's history: %v", got)
	}
	if got := moved(t, mate, history); !slices.Equal(got, []string{"download bütçe.xlsx", "upload tez.docx"}) {
		t.Errorf("the colleague's history: %v", got)
	}
	if got := moved(t, mate, history+"?q=TEZ"); !slices.Equal(got, []string{"upload tez.docx"}) {
		t.Errorf("search: %v", got)
	}
	if got := moved(t, mate, history+"?q=100%25"); len(got) != 0 { // no wildcard
		t.Errorf("search for 100%%: %v", got)
	}

	// The next page starts where the last one ended.
	ctx := pgstate.WithOrg(context.Background(), orgOf(t, mateEmail))
	rows, err := testDB.TransferLog(ctx, pgstate.LogQuery{By: mateEmail, Limit: 1})
	if err != nil || len(rows) != 1 {
		t.Fatalf("first page: %v %v", rows, err)
	}
	if got := moved(t, mate, history+"?before="+url.QueryEscape(rows[0].Started.Format(time.RFC3339Nano))); !slices.Equal(got, []string{"upload tez.docx"}) {
		t.Errorf("second page: %v", got)
	}
	if code, _ := mate.do("GET", history+"?before=yesterday", nil); code != 400 {
		t.Errorf("bad before: %d", code)
	}
}

func orgOf(t *testing.T, email string) int64 {
	t.Helper()
	u, err := testDB.UserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return u.OrgID
}

// A sync belongs to the person who made it. Colleagues neither see it nor run
// it, though they may use the same clouds; the account's admins do both.
func TestSyncsOfOthersAreHidden(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	mate, _ := newColleague(t, srv, boss)
	add := func(b *browser, name string) {
		t.Helper()
		if code, out := b.do("POST", "/api/v1/pairs", map[string]any{"name": name, "source_folder": "files/a", "source_connection": "drive",
			"destination_folder": "files/" + name, "destination_connection": "drive"}); code != 201 {
			t.Fatalf("add %s: %d %v", name, code, out)
		}
	}
	add(boss, "salaries")
	add(mate, "photos")
	for b, want := range map[*browser][]string{boss: {"photos", "salaries"}, mate: {"photos"}} {
		var list []struct{ Name string }
		if code := b.get("/api/v1/pairs", &list); code != 200 {
			t.Fatalf("pairs: %d", code)
		}
		var got []string
		for _, p := range list {
			got = append(got, p.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("pairs: %v, want %v", got, want)
		}
	}
	for _, c := range [][2]string{{"GET", ""}, {"PUT", ""}, {"POST", "/run"}, {"POST", "/preview"}, {"GET", "/runs"}, {"GET", "/history"}} {
		if code, _ := mate.do(c[0], "/api/v1/pairs/salaries"+c[1], map[string]any{}); code != 404 {
			t.Errorf("%s salaries%s by a colleague: %d", c[0], c[1], code)
		}
	}
	// Changing a colleague's sync does not take it over.
	if code, out := boss.do("PUT", "/api/v1/pairs/photos", map[string]any{"name": "photos", "source_folder": "files/b", "source_connection": "drive",
		"destination_folder": "files/photos", "destination_connection": "drive"}); code != 200 {
		t.Fatalf("change by the admin: %d %v", code, out)
	}
	if code, _ := mate.do("GET", "/api/v1/pairs/photos", nil); code != 200 {
		t.Errorf("own sync after the admin changed it: %d", code)
	}

	// The account's volume names every sync, so it is for the admins too.
	for b, want := range map[*browser]int{boss: 200, mate: 403} {
		if code, _ := b.do("GET", "/api/v1/usage", nil); code != want {
			t.Errorf("usage: %d, want %d", code, want)
		}
	}
}

// Checking a cloud shows whose account it is, so it needs a right on it.
func TestCheckNeedsAccess(t *testing.T) {
	srv := setup(t)
	boss, _ := newAccount(t, srv, "company")
	mate, _ := newColleague(t, srv, boss)
	if code, out := boss.do("POST", "/api/v1/connections", map[string]any{"name": "private", "kind": "s3_keys", "meta": map[string]string{"region": "us-east-1"},
		"secret": map[string]string{"access_key_id": "AKIAEXAMPLE0000", "secret_access_key": "x"}}); code != 201 {
		t.Fatalf("connection: %d %v", code, out)
	}
	if code, _ := mate.do("POST", "/api/v1/connections/private/check", nil); code != 403 {
		t.Errorf("check of a cloud without a right: %d", code)
	}
	if code, _ := mate.do("POST", "/api/v1/connections/drive/check", nil); code == 403 {
		t.Error("check of a cloud with a right was refused")
	}
}
