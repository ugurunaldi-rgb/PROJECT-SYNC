package syncer_test

import (
	"io"
	"strings"
	"testing"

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
