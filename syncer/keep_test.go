package syncer_test

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// keep_both one way: only what the sync copied is deleted, and a file changed
// on both sides keeps the newer one under its name and the older one beside it.
func TestOneWayKeepBoth(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "gone.txt", "g", "both.txt", "v1", "dstonly.txt", "d1", "late.txt", "l1")
	put(t, dst, "mine.txt", "never synced")
	run := func() *syncer.Result {
		t.Helper()
		res, err := syncer.Run(t.Context(), src, dst, syncer.Options{Delete: true, MaxDelete: -1, ConflictPolicy: syncer.KeepBoth})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	read := func(key string) string {
		rc, _, err := dst.Get(t.Context(), key, nil)
		if err != nil {
			return "-"
		}
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		return string(b)
	}
	beside := func(stem string) string {
		all, err := provider.ListAll(t.Context(), dst, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range all {
			if strings.HasPrefix(o.Path, stem+" (çakışma ") && strings.HasSuffix(o.Path, ".txt") {
				return read(o.Path)
			}
		}
		return "-"
	}
	run()
	if err := src.Delete(t.Context(), "gone.txt", ""); err != nil {
		t.Fatal(err)
	}
	put(t, dst, "both.txt", "dst-old") // changed here first
	put(t, src, "both.txt", "src-new")
	put(t, src, "late.txt", "src-old") // changed there first
	put(t, dst, "late.txt", "dst-new!")
	put(t, dst, "dstonly.txt", "edited at dst")
	run()
	for key, want := range map[string]string{"gone.txt": "-", "mine.txt": "never synced", "both.txt": "src-new", "late.txt": "dst-new!", "dstonly.txt": "edited at dst"} {
		if got := read(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if beside("both") != "dst-old" || beside("late") != "src-old" {
		t.Errorf("older versions beside: %q %q", beside("both"), beside("late"))
	}
	if res := run(); len(res.Copied) != 0 || len(res.Deleted) != 0 {
		t.Errorf("a third run changed %v %v", res.Copied, res.Deleted)
	}
}

// A version edited only at the destination is never overwritten later, and two
// identical files without a shared hash type are not doubled.
func TestOneWayKeepLaterSourceChange(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a.txt", "v1", "c.txt", "v1")
	run := func() {
		t.Helper()
		if _, err := syncer.Run(t.Context(), src, dst, syncer.Options{MaxDelete: -1, ConflictPolicy: syncer.KeepBoth}); err != nil {
			t.Fatal(err)
		}
	}
	has := func(content string) bool {
		all, err := provider.ListAll(t.Context(), dst, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range all {
			rc, _, err := dst.Get(t.Context(), o.Path, nil)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			if string(b) == content {
				return true
			}
		}
		return false
	}
	run()
	put(t, dst, "a.txt", "edited at dst") // only B changed
	put(t, src, "c.txt", "src-old")       // both, B newer
	put(t, dst, "c.txt", "dst-newer!")
	run()
	time.Sleep(1100 * time.Millisecond) // the mark on a kept version is to the second
	put(t, src, "a.txt", "v2 from src")
	put(t, src, "c.txt", "src-newest!!")
	run()
	for _, want := range []string{"edited at dst", "v2 from src", "dst-newer!", "src-newest!!", "src-old"} {
		if !has(want) {
			t.Errorf("lost %q", want)
		}
	}
}

// noHash hides content hashes, as between two clouds with no common hash type.
type noHash struct{ provider.Provider }

func (n noHash) List(ctx context.Context, path, cursor string) (provider.Page, error) {
	p, err := n.Provider.List(ctx, path, cursor)
	for i := range p.Objects {
		p.Objects[i].Hashes = nil
	}
	return p, err
}

// Identical files that cannot be compared by hash are read and compared, so a
// first sync into a folder that already has them does not double them.
func TestOneWayKeepSameWithoutHash(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "same.txt", "abc", "diff.txt", "aaa")
	put(t, dst, "same.txt", "abc", "diff.txt", "bbb")
	for range 2 {
		if _, err := syncer.Run(t.Context(), src, noHash{dst}, syncer.Options{MaxDelete: -1, ConflictPolicy: syncer.KeepBoth}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := provider.ListAll(t.Context(), dst, "")
	if err != nil {
		t.Fatal(err)
	}
	all = slices.DeleteFunc(all, func(o provider.Object) bool { return strings.HasPrefix(o.Path, ".cloudsync/") })
	if len(all) != 3 { // same.txt, diff.txt, and diff.txt's older version
		t.Errorf("%d files, want 3: %v", len(all), all)
	}
}
