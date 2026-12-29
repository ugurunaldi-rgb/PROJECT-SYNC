package syncer_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

func bi(t *testing.T, a, b provider.Provider, opts syncer.Options) *syncer.Result {
	t.Helper()
	r, err := syncer.RunBidirectional(ctx, a, b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK() {
		t.Fatalf("errors: %v", r.Errors)
	}
	return r
}

func conflictCopies(t *testing.T, p provider.Provider) map[string]string {
	t.Helper()
	objs, err := provider.ListAll(ctx, p, syncer.ConflictDir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, o := range objs {
		out[o.Path[strings.LastIndex(o.Path, "/")+1:]] = read(t, p, o.Path)
	}
	return out
}

func TestBidirectionalChangesFlowBothWays(t *testing.T) {
	a, b := memory.New(), memory.New()
	put(t, a, "a.txt", "A", "both", "same")
	put(t, b, "b.txt", "B", "both", "same")
	r := bi(t, a, b, syncer.Options{MaxDelete: -1})
	eq(t, r.Copied, []string{"a.txt", "b.txt"})
	if read(t, b, "a.txt") != "A" || read(t, a, "b.txt") != "B" {
		t.Fatal("not copied both ways")
	}
	if r := bi(t, a, b, syncer.Options{MaxDelete: -1}); len(r.Copied)+len(r.Deleted) != 0 {
		t.Fatalf("second run did %v %v", r.Copied, r.Deleted)
	}

	put(t, b, "a.txt", "A2")   // edited on the destination
	a.Delete(ctx, "b.txt", "") // missing on the source: it comes back
	r = bi(t, a, b, syncer.Options{MaxDelete: -1})
	if read(t, a, "a.txt") != "A2" || read(t, a, "b.txt") != "B" || !exists(b, "b.txt") || len(r.Deleted) != 0 || len(r.Plan.Conflicts) != 0 {
		t.Fatalf("copied %v deleted %v", r.Copied, r.Deleted)
	}

	// Missing on one side, edited on the other: the edit is copied over.
	put(t, a, "both", "edited")
	b.Delete(ctx, "both", "")
	bi(t, a, b, syncer.Options{MaxDelete: -1})
	if read(t, b, "both") != "edited" {
		t.Fatal("edit not copied")
	}
	if r := bi(t, a, b, syncer.Options{MaxDelete: -1}); len(r.Copied)+len(r.Deleted) != 0 {
		t.Fatalf("not settled: %v %v", r.Copied, r.Deleted)
	}
}

func TestBidirectionalConflictLWW(t *testing.T) {
	a, b := memory.New(), memory.New()
	put(t, a, "doc", "v1")
	bi(t, a, b, syncer.Options{MaxDelete: -1})
	put(t, a, "doc", "from-a")
	time.Sleep(20 * time.Millisecond)
	put(t, b, "doc", "from-b") // newer
	r := bi(t, a, b, syncer.Options{MaxDelete: -1})
	if len(r.Plan.Conflicts) != 1 || r.Plan.Conflicts[0].Winner != "destination" {
		t.Fatalf("conflicts %+v", r.Plan.Conflicts)
	}
	if read(t, a, "doc") != "from-b" || read(t, b, "doc") != "from-b" {
		t.Fatal("winner not on both sides")
	}
	if got := conflictCopies(t, a); got["doc"] != "from-a" {
		t.Fatalf("losing version not kept: %v", got)
	}
	if got := conflictCopies(t, b); len(got) != 0 {
		t.Fatalf("conflict copies synced: %v", got)
	}
	if r := bi(t, a, b, syncer.Options{MaxDelete: -1}); len(r.Copied) != 0 {
		t.Fatalf("conflict dir synced: %v", r.Copied)
	}
}

func TestBidirectionalPolicies(t *testing.T) {
	for _, tc := range []struct{ policy, want string }{
		{syncer.SourceWins, "from-a"}, {syncer.TargetWins, "from-b"}, {syncer.KeepBoth, "from-b"},
	} {
		a, b := memory.New(), memory.New()
		put(t, a, "doc", "v1")
		bi(t, a, b, syncer.Options{MaxDelete: -1})
		put(t, a, "doc", "from-a")
		time.Sleep(20 * time.Millisecond)
		put(t, b, "doc", "from-b")
		bi(t, a, b, syncer.Options{MaxDelete: -1, ConflictPolicy: tc.policy})
		if read(t, a, "doc") != tc.want || read(t, b, "doc") != tc.want {
			t.Fatalf("%s: got %q / %q", tc.policy, read(t, a, "doc"), read(t, b, "doc"))
		}
		if tc.policy == syncer.KeepBoth && (conflictCopies(t, a)["doc"] != "from-a" || conflictCopies(t, b)["doc"] != "from-a") {
			t.Fatal("keep_both: loser not on both sides")
		}
	}
	if _, err := syncer.RunBidirectional(ctx, memory.New(), memory.New(), syncer.Options{ConflictPolicy: "nope"}); err == nil {
		t.Fatal("bad policy accepted")
	}
}

func TestBidirectionalNeverDeletes(t *testing.T) {
	a, b := memory.New(), memory.New()
	for i := range 20 {
		put(t, a, string(rune('a'+i)), "x")
	}
	bi(t, a, b, syncer.Options{MaxDelete: -1})
	for i := range 8 {
		b.Delete(ctx, string(rune('a'+i)), "")
	}
	// A delete limit does not matter: nothing is deleted, the files come back.
	opts := syncer.Options{MaxDelete: 0, MaxDeletePercent: 10}
	opts.DryRun = true
	r, err := syncer.RunBidirectional(ctx, a, b, opts)
	if err != nil || len(r.Plan.Copy) != 8 || len(r.Plan.Delete) != 0 || exists(b, "a") {
		t.Fatalf("dry run %v %+v", err, r.Plan)
	}
	opts.DryRun = false
	bi(t, a, b, opts)
	for i := range 8 {
		if k := string(rune('a' + i)); !exists(a, k) || !exists(b, k) {
			t.Fatalf("%s not on both sides", k)
		}
	}
}
