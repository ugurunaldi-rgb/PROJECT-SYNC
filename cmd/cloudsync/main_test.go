package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, root, rel, data string) string {
	p := filepath.Join(root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func cli(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb, open)
	return code, out.String(), errb.String()
}

func TestEndToEnd(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	write(t, src, "a.txt", "1")
	f := write(t, src, "d/b.txt", "2")

	if code, out, _ := cli("sync", src, dst); code != 0 || !strings.Contains(out, "2 copied") {
		t.Fatalf("first: %d %q", code, out)
	}
	if code, out, _ := cli("sync", src, dst); code != 0 || !strings.Contains(out, "0 copied") {
		t.Fatalf("second: %d %q", code, out)
	}

	os.WriteFile(f, []byte("22"), 0o644)
	os.Chtimes(f, time.Unix(1, 0), time.Unix(1, 0)) // force a different mtime token
	os.Remove(filepath.Join(src, "a.txt"))

	code, out, _ := cli("sync", src, dst, "--delete", "--dry-run")
	if code != 0 || !strings.Contains(out, "1 to copy, 1 to delete") {
		t.Fatalf("dry run: %d %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(dst, "a.txt")); err != nil {
		t.Fatal("dry run deleted a file")
	}

	if code, _, _ := cli("sync", "-q", "--delete", src, dst); code != 0 {
		t.Fatalf("final: %d", code)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "d/b.txt")); string(b) != "22" {
		t.Fatalf("content = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dst, "a.txt")); !os.IsNotExist(err) {
		t.Fatal("a.txt not deleted")
	}
}

func TestMaxDeleteExitCode(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	os.MkdirAll(src, 0o755)
	write(t, dst, "x", "1")
	write(t, dst, "y", "1")
	if code, _, errOut := cli("sync", src, dst, "--delete", "--max-delete", "1"); code != 3 || !strings.Contains(errOut, "too many deletes") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestBadArgs(t *testing.T) {
	if code, _, errOut := cli("sync", "gopher://x/y", t.TempDir()); code != 2 || !strings.Contains(errOut, "unsupported") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if code, _, _ := cli("sync", "only-one"); code != 2 {
		t.Fatalf("code=%d", code)
	}
	if code, _, _ := cli(); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestUsageMetering(t *testing.T) {
	dsn := os.Getenv("PGSTATE_TEST_URL")
	if dsn == "" {
		t.Skip("PGSTATE_TEST_URL not set")
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	write(t, src, "a.txt", "12345")
	name := fmt.Sprintf("cli-usage-%d", time.Now().UnixNano())
	if code, out, errOut := cli("sync", "--state", dsn, "--pair", name, src, dst); code != 0 {
		t.Fatalf("sync: %d %q %q", code, out, errOut)
	}
	if code, _, _ := cli("sync", "--state", dsn, "--pair", name, src, dst); code != 0 { // nothing moved: not metered
		t.Fatal("second sync failed")
	}
	code, out, errOut := cli("usage", "--state", dsn)
	if code != 0 {
		t.Fatalf("usage: %d %q", code, errOut)
	}
	var line string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, name) {
			line = l
		}
	}
	if f := strings.Fields(line); len(f) != 6 || f[1] != "1" || f[2] != "5" || f[4] != "1" {
		t.Fatalf("usage row %q in\n%s", line, out)
	}
	if !strings.Contains(out, "TOTAL") {
		t.Fatalf("no total:\n%s", out)
	}
	if code, _, _ := cli("usage", "--state", dsn, "--month", "12-2026"); code != 2 {
		t.Fatalf("bad month accepted: %d", code)
	}
}

func TestHelpHidesStateURL(t *testing.T) {
	t.Setenv("CLOUDSYNC_STATE_URL", "postgres://u:s3cret-pw@db/x")
	for _, args := range [][]string{{"sync", "-h"}, {"pair", "list", "-h"}, {"worker", "-h"}} {
		_, out, errOut := cli(args...)
		if strings.Contains(out+errOut, "s3cret-pw") {
			t.Fatalf("%v help leaks the DB password: %s", args, errOut)
		}
	}
}

func TestMaxFiles(t *testing.T) {
	for v, want := range map[string]int{"": 5, "12": 12, "0": 0} {
		t.Setenv("CLOUDSYNC_MAX_FILES", v)
		if s, err := maxFiles(); err != nil || s.Big() != want {
			t.Errorf("%q: %d slots, err %v; want %d", v, s.Big(), err, want)
		}
	}
	for _, v := range []string{"-1", "x"} {
		t.Setenv("CLOUDSYNC_MAX_FILES", v)
		if _, err := maxFiles(); err == nil {
			t.Errorf("%q was accepted", v)
		}
	}
}

func TestBufferBudget(t *testing.T) {
	const mb = 1 << 20
	for v, want := range map[string]int64{"": 48 * mb, "200": 200 * mb, "0": 0} {
		t.Setenv("CLOUDSYNC_BUFFER_MB", v)
		b, err := bufferBudget()
		if err != nil || !b.Reserve(want) || b.Reserve(1) {
			t.Errorf("%q: not a budget of %d bytes (err %v)", v, want, err)
		}
	}
	for _, v := range []string{"-1", "x"} {
		t.Setenv("CLOUDSYNC_BUFFER_MB", v)
		if _, err := bufferBudget(); err == nil {
			t.Errorf("%q was accepted", v)
		}
	}
}
