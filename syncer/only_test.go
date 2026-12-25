package syncer_test

import (
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// Only what was chosen takes part, and leaving something out never deletes it.
func TestOnly(t *testing.T) {
	for _, mode := range []string{"mirror", "bisync"} {
		t.Run(mode, func(t *testing.T) {
			src, dst := memory.New(), memory.New()
			put(t, src, "keep/a.txt", "a", "drop/b.txt", "b", "one.txt", "1", "other.txt", "o", "keepmore/c.txt", "c")
			sync := func(only ...string) {
				t.Helper()
				opts := syncer.Options{Only: only, Delete: true, MaxDelete: -1}
				var err error
				if mode == "bisync" {
					_, err = syncer.RunBidirectional(t.Context(), src, dst, opts)
				} else {
					_, err = syncer.Run(t.Context(), src, dst, opts)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			has := func(p *memory.Store, key string) bool {
				_, err := p.Stat(t.Context(), key)
				return err == nil
			}
			sync("keep", "one.txt")
			for key, want := range map[string]bool{"keep/a.txt": true, "one.txt": true, "drop/b.txt": false, "other.txt": false, "keepmore/c.txt": false} {
				if has(dst, key) != want {
					t.Errorf("%s at the destination: %v, want %v", key, !want, want)
				}
			}
			// The folder is taken out of the choice: both copies stay.
			sync("one.txt")
			if !has(src, "keep/a.txt") || !has(dst, "keep/a.txt") || !has(src, "drop/b.txt") {
				t.Fatal("leaving a folder out deleted files")
			}
			sync("keep", "one.txt")
			if !has(src, "keep/a.txt") || !has(dst, "keep/a.txt") {
				t.Fatal("choosing it again deleted files")
			}
		})
	}
}
