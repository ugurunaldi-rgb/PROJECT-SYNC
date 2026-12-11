package main

import (
	"bytes"
	"context"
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
	if code, _, errOut := cli("sync", "ftp://x/y", t.TempDir()); code != 2 || !strings.Contains(errOut, "unsupported") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if code, _, _ := cli("sync", "only-one"); code != 2 {
		t.Fatalf("code=%d", code)
	}
	if code, _, _ := cli(); code != 2 {
		t.Fatalf("code=%d", code)
	}
}
