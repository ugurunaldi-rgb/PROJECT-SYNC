package api

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
)

func TestSyncKey(t *testing.T) {
	ctx := context.Background()
	m := memory.New()
	put := func(k, v string) {
		if _, err := m.Put(ctx, k, strings.NewReader(v), provider.PutMeta{Size: int64(len(v))}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(k string, size, was int64, changed time.Time, want string, wantSame bool) string {
		got, same, err := syncKey(ctx, m, k, size, was, changed)
		if err != nil || same != wantSame || (want != "" && got != want) {
			t.Fatalf("%s size=%d was=%d: got %q %v %v", k, size, was, got, same, err)
		}
		return got
	}
	old, later := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	check("a.txt", 3, -1, old, "a.txt", false) // new
	put("a.txt", "one")
	check("a.txt", 3, -1, old, "a.txt", true)  // already there
	check("a.txt", 5, 3, old, "a.txt", false)  // still what was sent: written over
	put("a.txt", "changed there")
	beside := check("a.txt", 5, 3, old, "", false) // theirs is newer: ours goes beside
	if !strings.HasPrefix(beside, "a (çakışma ") || !strings.HasSuffix(beside, ").txt") {
		t.Fatal(beside)
	}
	check("a.txt", 5, 3, later, "a.txt", false) // ours is newer: theirs is saved first
	page, err := m.List(ctx, "", "")
	if err != nil || len(page.Objects) != 2 {
		t.Fatalf("%v %v", page.Objects, err)
	}
	for _, o := range page.Objects {
		rc, _, err := m.Get(ctx, o.Path, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		if string(b) != "changed there" {
			t.Fatalf("%s = %q", o.Path, b)
		}
	}
}
