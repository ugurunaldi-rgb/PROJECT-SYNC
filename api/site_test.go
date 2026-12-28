package api_test

import (
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// enroll turns on two-step verification in an open session and returns who
// the server says it is.
func enroll(t *testing.T, b *browser) map[string]any {
	t.Helper()
	_, setup := b.do("POST", "/api/v1/auth/mfa/setup", nil)
	secret, _ := setup["secret"].(string)
	otp, _ := auth.TOTPCode(secret, time.Now())
	code, me := b.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": otp})
	if code != 200 {
		t.Fatalf("two-step verification: %d %v", code, me)
	}
	return me
}

// newStaff signs up a member of the site's own team.
func newStaff(t *testing.T, srv *httptest.Server, rank string) (*browser, string) {
	t.Helper()
	b, email := newAccount(t, srv, "personal")
	if err := testDB.SetStaff(context.Background(), idOf(t, email), rank); err != nil {
		t.Fatal(err)
	}
	enroll(t, b)
	return b, email
}

func idOf(t *testing.T, email string) int64 {
	t.Helper()
	u, err := testDB.UserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func siteUser(t *testing.T, email string) string {
	return "/api/v1/site/users/" + strconv.FormatInt(idOf(t, email), 10)
}

// find returns the panel's line for email.
func find(t *testing.T, b *browser, email string) map[string]any {
	t.Helper()
	code, out := b.do("GET", "/api/v1/site/users?q="+url.QueryEscape(email), nil)
	if code != 200 {
		t.Fatalf("users: %d %v", code, out)
	}
	list := out["users"].([]any)
	if len(list) != 1 {
		t.Fatalf("users for %s: %v", email, list)
	}
	return list[0].(map[string]any)
}

// The site panel is for the site's own team only, and only with two-step
// verification. Being the admin of an account does not count.
func TestSitePanelIsForTheTeam(t *testing.T) {
	srv := setup(t)
	boss, email := newAccount(t, srv, "company")
	enroll(t, boss)
	paths := [][2]string{{"GET", "/api/v1/site/users"}, {"GET", "/api/v1/site/transfers"}, {"GET", "/api/v1/site/log"},
		{"PUT", siteUser(t, email) + "/blocked"}, {"PUT", siteUser(t, email) + "/team"}, {"POST", siteUser(t, email) + "/reset-mfa"},
		{"DELETE", siteUser(t, email)}, {"POST", "/api/v1/site/team"}}
	for _, p := range paths {
		if code, _ := boss.do(p[0], p[1], map[string]any{}); code != 403 {
			t.Errorf("%s %s by the admin of an account: %d", p[0], p[1], code)
		}
		if code, _ := newBrowser(t, srv).do(p[0], p[1], map[string]any{}); code != 401 {
			t.Errorf("%s %s without signing in: %d", p[0], p[1], code)
		}
		if code, _ := call(t, srv, p[0], p[1], token, map[string]any{}); code != 403 {
			t.Errorf("%s %s with the API token: %d", p[0], p[1], code)
		}
	}
	if _, me := boss.do("GET", "/api/v1/auth/me", nil); me["staff"] != nil {
		t.Errorf("me: %v", me)
	}

	owner, ownerEmail := newAccount(t, srv, "personal")
	if err := testDB.SetStaff(context.Background(), idOf(t, ownerEmail), "owner"); err != nil {
		t.Fatal(err)
	}
	if code, out := owner.do("GET", "/api/v1/site/users", nil); code != 403 || !strings.Contains(fmt.Sprint(out["error"]), "two-step verification") {
		t.Errorf("without two-step verification: %d %v", code, out)
	}
	if _, me := owner.do("GET", "/api/v1/auth/me", nil); me["staff"] != "owner" {
		t.Errorf("me: %v", me)
	}
	if me := enroll(t, owner); me["staff"] != "owner" || me["org"] == nil {
		t.Errorf("after the code: %v", me)
	}
	if code, _ := owner.do("GET", "/api/v1/site/users", nil); code != 200 {
		t.Errorf("with two-step verification: %d", code)
	}
}

// The team sees every account and how much each moved, but no file names.
func TestSiteUsersAndRecords(t *testing.T) {
	srv := setup(t)
	op, _ := newStaff(t, srv, "operator")
	boss, bossEmail := newAccount(t, srv, "company")
	_, mateEmail := newColleague(t, srv, boss)
	solo, soloEmail := newAccount(t, srv, "personal")
	folder := fmt.Sprintf("files/s-%d", time.Now().UnixNano())
	word := fmt.Sprintf("rapor%d", time.Now().UnixNano())
	upload(t, boss, folder, word+" Acme.pdf")
	upload(t, solo, folder, word+" Tatil.jpg")

	u := find(t, op, bossEmail)
	if u["account"] != "Acme" || u["kind"] != "company" || u["role"] != "admin" || u["blocked"] != false || u["transfers"] != 1.0 || u["bytes"] == 0.0 || u["last_seen"] == nil {
		t.Errorf("the company's admin: %v", u)
	}
	if u := find(t, op, mateEmail); u["account"] != "Acme" || u["role"] != "operator" || u["transfers"] != 0.0 {
		t.Errorf("the colleague: %v", u)
	}
	if u := find(t, op, soloEmail); u["kind"] != "personal" {
		t.Errorf("the personal account: %v", u)
	}
	for k := range u {
		if strings.Contains(k, "password") || strings.Contains(k, "totp") {
			t.Errorf("the panel shows %s", k)
		}
	}

	// The team sees that something moved, never what: no name in any answer.
	const records = "/api/v1/site/transfers"
	bossRecords := records + "?user=" + url.QueryEscape(bossEmail)
	card := siteUser(t, bossEmail)
	hidden := func(when string) {
		t.Helper()
		for _, p := range []string{records, bossRecords, card} {
			code, out := op.do("GET", p, nil)
			if code != 200 || strings.Contains(fmt.Sprint(out), word) {
				t.Errorf("%s, %s: %d %v", when, p, code, out)
			}
		}
	}
	hidden("at first")
	_, out := op.do("GET", bossRecords, nil)
	list := out["transfers"].([]any)
	if len(list) != 1 {
		t.Fatalf("one person's records: %v", list)
	}
	entry := list[0].(map[string]any)
	id := entry["id"].(string)
	if entry["by"] != bossEmail || entry["bytes_done"] == 0.0 || entry["files_done"] != 1.0 {
		t.Errorf("the entry: %v", entry)
	}
	// by number, not by name
	if _, out := op.do("GET", records+"?q="+id[:8], nil); len(out["transfers"].([]any)) != 1 {
		t.Errorf("by number: %v", out)
	}
	if _, out := op.do("GET", records+"?q="+word, nil); len(out["transfers"].([]any)) != 0 {
		t.Errorf("by name: %v", out)
	}
	if _, out := op.do("GET", card, nil); len(out["transfers"].([]any)) != 1 || out["total_bytes"] == nil || out["clouds"] == nil {
		t.Errorf("the card: %v", out)
	}
	// Only its owner may share a transfer, and take it back.
	support := "/api/v1/transfers/" + id + "/support"
	if code, _ := solo.do("PUT", support, map[string]any{"share": true}); code != 404 {
		t.Errorf("another user shares it: %d", code)
	}
	if code, out := boss.do("PUT", support, map[string]any{"share": true}); code != 200 || out["shared_until"] == nil {
		t.Fatalf("share: %d %v", code, out)
	}
	if _, out := op.do("GET", bossRecords, nil); !strings.Contains(fmt.Sprint(out), word) {
		t.Errorf("shared, but hidden: %v", out)
	}
	if code, _ := boss.do("PUT", support, map[string]any{"share": false}); code != 200 {
		t.Errorf("take back: %d", code)
	}
	hidden("taken back")
	// The team does not look into the clouds either.
	if code, _ := op.do("GET", "/api/v1/connections/drive/download?path="+url.QueryEscape(folder+"/"+word+" Acme.pdf"), nil); code == 200 {
		if got := moved(t, op, "/api/v1/transfers/history?q="+word); len(got) != 1 {
			t.Errorf("download from the operator's own cloud: %v", got)
		}
	}
}

// Everyone on the team may block, admins may delete and reset, and only the
// owner decides who is on the team.
func TestSiteTeamRights(t *testing.T) {
	srv := setup(t)
	owner, ownerEmail := newStaff(t, srv, "owner")
	admin, adminEmail := newStaff(t, srv, "admin")
	op, opEmail := newStaff(t, srv, "operator")
	_, email := newAccount(t, srv, "personal")
	user := siteUser(t, email)

	for name, c := range map[string]struct {
		b            *browser
		method, path string
		body         any
		want         int
	}{
		"operator deletes":                 {op, "DELETE", user, nil, 403},
		"operator resets":                  {op, "POST", user + "/reset-mfa", nil, 403},
		"operator appoints":                {op, "PUT", user + "/team", map[string]any{"role": "operator"}, 403},
		"operator reads the log":           {op, "GET", "/api/v1/site/log", nil, 403},
		"admin appoints":                   {admin, "PUT", user + "/team", map[string]any{"role": "operator"}, 403},
		"admin adds to the team":           {admin, "POST", "/api/v1/site/team", map[string]any{"email": uniqueEmail("x"), "password": longPassword, "role": "operator"}, 403},
		"admin blocks the operator":        {admin, "PUT", siteUser(t, opEmail) + "/blocked", map[string]any{"blocked": true}, 403},
		"admin deletes the owner":          {admin, "DELETE", siteUser(t, ownerEmail), nil, 403},
		"operator resets the admin":        {op, "POST", siteUser(t, adminEmail) + "/reset-mfa", nil, 403},
		"owner blocks themself":            {owner, "PUT", siteUser(t, ownerEmail) + "/blocked", map[string]any{"blocked": true}, 409},
		"owner leaves the team":            {owner, "PUT", siteUser(t, ownerEmail) + "/team", map[string]any{"role": ""}, 409},
		"owner appoints a second owner":    {owner, "PUT", user + "/team", map[string]any{"role": "owner"}, 400},
		"owner appoints with a wrong rank": {owner, "PUT", user + "/team", map[string]any{"role": "king"}, 400},
		"unknown user":                     {owner, "DELETE", "/api/v1/site/users/999999999", nil, 404},
	} {
		if code, out := c.b.do(c.method, c.path, c.body); code != c.want {
			t.Errorf("%s: %d %v, want %d", name, code, out, c.want)
		}
	}
	if code, out := owner.do("PUT", user+"/team", map[string]any{"role": "admin"}); code != 200 || out["staff"] != "admin" {
		t.Errorf("the owner appoints: %d %v", code, out)
	}
	if code, _ := owner.do("PUT", user+"/team", map[string]any{"role": ""}); code != 200 || find(t, owner, email)["staff"] != "" {
		t.Errorf("the owner takes the rank back: %d", code)
	}
	if code, _ := admin.do("POST", user+"/reset-mfa", nil); code != 204 {
		t.Errorf("the admin resets: %d", code)
	}

	// A new member gets an account of their own, with a password to change.
	fresh := uniqueEmail("team")
	if code, out := owner.do("POST", "/api/v1/site/team", map[string]any{"email": fresh, "password": longPassword, "role": "operator"}); code != 201 || out["staff"] != "operator" {
		t.Fatalf("new member: %d %v", code, out)
	}
	if code, _ := owner.do("POST", "/api/v1/site/team", map[string]any{"email": fresh, "password": longPassword, "role": "admin"}); code != 409 {
		t.Errorf("new member with a taken address: %d", code)
	}
	member := newBrowser(t, srv)
	if code, me := member.do("POST", "/api/v1/auth/login", map[string]any{"email": fresh, "password": longPassword}); code != 200 || me["staff"] != "operator" {
		t.Fatalf("the new member signs in: %d %v", code, me)
	}
	enroll(t, member)
	if code, _ := member.do("GET", "/api/v1/site/users", nil); code != 200 {
		t.Errorf("the new member opens the panel: %d", code)
	}

	// The team can be listed on its own.
	_, listed := owner.do("GET", "/api/v1/site/users?team=1", nil)
	var names []string
	for _, x := range listed["users"].([]any) {
		u := x.(map[string]any)
		if u["staff"] == "" {
			t.Errorf("not on the team: %v", u["email"])
		}
		names = append(names, u["email"].(string))
	}
	if !slices.Contains(names, fresh) || slices.Contains(names, email) {
		t.Errorf("the team: %v", names)
	}

	// What the team did is on its log, with who did it.
	_, out := owner.do("GET", "/api/v1/site/log", nil)
	var did []string
	for _, x := range out["entries"].([]any) {
		e := x.(map[string]any)
		if target := e["target"].(string); strings.HasPrefix(target, email) || strings.HasPrefix(target, fresh) {
			did = append(did, e["actor"].(string)+" "+e["action"].(string))
		}
	}
	if want := []string{ownerEmail + " site.team", adminEmail + " site.reset_mfa", ownerEmail + " site.team", ownerEmail + " site.team"}; !slices.Equal(did, want) {
		t.Errorf("log: %v, want %v", did, want)
	}
}

// A blocked user is out at once and stays out until the team lifts it: the
// admin of their own account cannot.
func TestSiteBlock(t *testing.T) {
	srv := setup(t)
	op, _ := newStaff(t, srv, "operator")
	boss, _ := newAccount(t, srv, "company")
	mate, email := newColleague(t, srv, boss)
	block := func(on bool) {
		t.Helper()
		if code, out := op.do("PUT", siteUser(t, email)+"/blocked", map[string]any{"blocked": on}); code != 200 || out["blocked"] != on {
			t.Fatalf("block %v: %d %v", on, code, out)
		}
	}
	login := func() (int, string) {
		code, out := newBrowser(t, srv).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": longPassword})
		return code, fmt.Sprint(out["error"])
	}
	block(true)
	if code, _ := mate.do("GET", "/api/v1/auth/me", nil); code != 401 {
		t.Errorf("the open session goes on: %d", code)
	}
	if code, why := login(); code != 403 || !strings.Contains(why, "blocked") {
		t.Errorf("a blocked user signs in: %d %s", code, why)
	}
	if code, _ := boss.do("PUT", fmt.Sprintf("/api/v1/users/%d", idOf(t, email)), map[string]any{"role": "operator", "disabled": false}); code != 200 {
		t.Fatalf("the admin's change: %d", code)
	}
	if code, _ := login(); code != 403 {
		t.Errorf("the account's admin lifted the block: %d", code)
	}
	block(false)
	if code, why := login(); code != 200 {
		t.Errorf("after the block: %d %s", code, why)
	}
}

// stuck is a cloud that never takes a file.
type stuck struct{ provider.Provider }

func (stuck) Put(ctx context.Context, _ string, _ io.Reader, _ provider.PutMeta) (provider.Object, error) {
	<-ctx.Done()
	return provider.Object{}, ctx.Err()
}

func TestSiteBlockStopsTransfers(t *testing.T) {
	srv := setup(t)
	op, _ := newStaff(t, srv, "operator")
	open := testAPI.Transfers.Open
	testAPI.Transfers.Open = func(ctx context.Context, conn, p string) (provider.Provider, string, error) {
		pr, key, err := open(ctx, conn, p)
		return stuck{pr}, key, err
	}
	start := func() (string, string) {
		b, email := newAccount(t, srv, "personal")
		folder := fmt.Sprintf("files/b-%d", time.Now().UnixNano())
		upload(t, b, folder, "a.txt")
		code, st := b.do("POST", "/api/v1/transfers", map[string]any{"source_connection": "drive", "items": []map[string]any{{"path": folder + "/a.txt"}},
			"destination_connection": "drive", "destination_path": folder + "-copy"})
		if code != 202 {
			t.Fatalf("start: %d %v", code, st)
		}
		return st["id"].(string), email
	}
	theirs, email := start()
	others, _ := start()
	if code, _ := op.do("PUT", siteUser(t, email)+"/blocked", map[string]any{"blocked": true}); code != 200 {
		t.Fatalf("block: %d", code)
	}
	ended := func(id string) bool {
		st, _ := testAPI.Transfers.Get(id)
		return st.State == transfer.Canceled
	}
	for range 200 {
		if ended(theirs) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !ended(theirs) || ended(others) {
		t.Errorf("stopped: theirs %v, others' %v", ended(theirs), ended(others))
	}
	testAPI.Transfers.Cancel(others)
}

// Deleting the only user of an account takes the account along; the last
// admin of a company that has other users stays.
func TestSiteDelete(t *testing.T) {
	srv := setup(t)
	admin, _ := newStaff(t, srv, "admin")
	_, soloEmail := newAccount(t, srv, "personal")
	org := orgOf(t, soloEmail)
	if code, out := admin.do("DELETE", siteUser(t, soloEmail), nil); code != 200 || out["account_deleted"] != true {
		t.Fatalf("delete: %d %v", code, out)
	}
	if _, err := testDB.Org(context.Background(), org); err == nil {
		t.Error("the account is still there")
	}
	boss, bossEmail := newAccount(t, srv, "company")
	_, mateEmail := newColleague(t, srv, boss)
	if code, _ := admin.do("DELETE", siteUser(t, bossEmail), nil); code != 409 {
		t.Errorf("delete the last admin: %d", code)
	}
	if code, out := admin.do("DELETE", siteUser(t, mateEmail), nil); code != 200 || out["account_deleted"] != false {
		t.Errorf("delete a colleague: %d %v", code, out)
	}
}

// The team sees when a user signed in or failed to, from where, and no more.
func TestSiteSignIns(t *testing.T) {
	srv := setup(t)
	op, _ := newStaff(t, srv, "operator")
	user, email := newAccount(t, srv, "personal")
	call(t, srv, "POST", "/api/v1/auth/login", "", map[string]any{"email": email, "password": "not the password"})
	path := fmt.Sprintf("/api/v1/site/users/%d/sign-ins", idOf(t, email))
	if code, _ := user.do("GET", path, nil); code != 403 {
		t.Fatalf("a user: %d", code)
	}
	code, out := op.do("GET", path, nil)
	list := fmt.Sprint(out["entries"])
	if code != 200 || !strings.Contains(list, "login.fail") || strings.Contains(list, "connection.create") {
		t.Fatalf("sign-ins: %d %v", code, out)
	}
}

// An admin of the site moves a user to a new address: their record goes along.
func TestSiteChangeEmail(t *testing.T) {
	srv := setup(t)
	admin, _ := newStaff(t, srv, "admin")
	op, _ := newStaff(t, srv, "operator")
	b, email := newAccount(t, srv, "personal")
	word := fmt.Sprintf("taşı%d", time.Now().UnixNano())
	upload(t, b, "files/m", word+".txt")
	path, to := siteUser(t, email), uniqueEmail("new")
	if code, _ := op.do("PUT", path+"/email", map[string]any{"email": to}); code != 403 {
		t.Errorf("by an operator: %d", code)
	}
	_, other := newAccount(t, srv, "personal")
	if code, _ := admin.do("PUT", path+"/email", map[string]any{"email": other}); code != 409 {
		t.Errorf("to a taken address: %d", code)
	}
	var told []string
	testAPI.SendMoved = func(old, new string) error { told = append(told, old, new); return nil }
	if code, out := admin.do("PUT", path+"/email", map[string]any{"email": to}); code != 204 {
		t.Fatalf("change: %d %v", code, out)
	}
	if code, _ := b.do("GET", "/api/v1/auth/me", nil); code != 401 {
		t.Errorf("still signed in: %d", code)
	}
	again := newBrowser(t, srv)
	if code, out := again.do("POST", "/api/v1/auth/login", map[string]any{"email": to, "password": longPassword}); code != 200 {
		t.Fatalf("sign in with the new address: %d %v", code, out)
	}
	if got := moved(t, again, "/api/v1/transfers/history?q="+word); len(got) != 1 {
		t.Errorf("the record went along: %v", got)
	}
	_, out := admin.do("GET", "/api/v1/site/transfers?user="+url.QueryEscape(to), nil)
	if list := out["transfers"].([]any); len(list) != 1 || list[0].(map[string]any)["by"] != to {
		t.Errorf("the team's list: %v", list)
	}
	if !slices.Equal(told, []string{email, to}) {
		t.Errorf("the old address was told: %v", told)
	}
}
