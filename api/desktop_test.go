package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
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

// Through the window itself: sign in with two-step, send, close, open again
// and take it back.
func TestDesktopWindowRemembersAndTakesBack(t *testing.T) {
	srv := setup(t)
	boss, email := newAccount(t, srv, "company")
	code, set := boss.do("POST", "/api/v1/auth/mfa/setup", nil)
	secret, _ := set["secret"].(string)
	if code != 200 || secret == "" {
		t.Fatalf("setup: %d %v", code, set)
	}
	otp, _ := auth.TOTPCode(secret, time.Now().Add(-30*time.Second)) // each code works once
	if code, out := boss.do("POST", "/api/v1/auth/mfa/verify", map[string]any{"code": otp}); code != 200 {
		t.Fatalf("enrol: %d %v", code, out)
	}
	file := filepath.Join(t.TempDir(), "letter.txt")
	if err := os.WriteFile(file, []byte("dear"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := flingsend.PlanSend(file)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	window := func(source *flingsend.Plan) func(method, path string, in map[string]string) map[string]any {
		a := &flingsend.App{Base: srv.URL, Dir: dir, Source: source}
		a.SetKey("k")
		ui := httptest.NewServer(a.Handler())
		t.Cleanup(ui.Close)
		return func(method, path string, in map[string]string) map[string]any {
			b, _ := json.Marshal(in)
			req, _ := http.NewRequest(method, ui.URL+path, bytes.NewReader(b))
			req.Header.Set("X-FS", "k")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var out map[string]any
			_ = json.NewDecoder(res.Body).Decode(&out)
			if res.StatusCode != 200 {
				t.Fatalf("%s: %d %v", path, res.StatusCode, out)
			}
			return out
		}
	}
	idle := func(call func(string, string, map[string]string) map[string]any) map[string]any {
		for i := 0; i < 200; i++ {
			if s := call("GET", "/x/state", nil); s["busy"] == false {
				return s
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still busy")
		return nil
	}
	first := window(&plan)
	if out := first("POST", "/x/signin", map[string]string{"email": email, "password": longPassword}); out["mfa"] != true {
		t.Fatalf("no second step: %v", out)
	}
	next, _ := auth.TOTPCode(secret, time.Now())
	first("POST", "/x/mfa", map[string]string{"code": next})
	first("POST", "/x/send", map[string]string{"conn": "drive", "folder": "files/in"})
	job, _ := idle(first)["job"].(map[string]any)
	if job["sent"] != 1.0 || job["left"] != 1.0 {
		t.Fatalf("job: %v", job)
	}
	again := window(nil)
	history, _ := again("GET", "/x/state", nil)["history"].([]any)
	if len(history) != 1 {
		t.Fatalf("history: %v", history)
	}
	again("POST", "/x/recall", map[string]string{"id": history[0].(map[string]any)["id"].(string)})
	after := idle(again)
	one := after["history"].([]any)[0].(map[string]any)
	if one["left"] != 0.0 || one["sent"] != 1.0 {
		t.Errorf("after: %v %v", one, after["failed"])
	}
}
