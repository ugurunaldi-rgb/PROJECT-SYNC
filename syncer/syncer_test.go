package syncer_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/s3fake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/local"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

var ctx = context.Background()

func put(t *testing.T, p provider.Provider, kv ...string) {
	t.Helper()
	for i := 0; i < len(kv); i += 2 {
		if _, err := p.Put(ctx, kv[i], strings.NewReader(kv[i+1]), provider.PutMeta{Size: int64(len(kv[i+1]))}); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, p provider.Provider, key string) string {
	t.Helper()
	rc, _, err := p.Get(ctx, key, nil)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func exists(p provider.Provider, key string) bool {
	_, err := p.Stat(ctx, key)
	return err == nil
}

func run(t *testing.T, src, dst provider.Provider, opts syncer.Options) *syncer.Result {
	t.Helper()
	if opts.MaxDelete == 0 {
		opts.MaxDelete = -1
	}
	r, err := syncer.Run(ctx, src, dst, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func reasons(r *syncer.Result) map[string]syncer.Reason {
	m := map[string]syncer.Reason{}
	for _, c := range r.Plan.Copy {
		m[c.Object.Path] = c.Reason
	}
	return m
}

func eq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// counting wraps a provider and records Put keys.
type counting struct {
	provider.Provider
	mu   sync.Mutex
	puts []string
}

func (c *counting) Put(ctx context.Context, k string, r io.Reader, m provider.PutMeta) (provider.Object, error) {
	c.mu.Lock()
	c.puts = append(c.puts, k)
	c.mu.Unlock()
	return c.Provider.Put(ctx, k, r, m)
}

type flaky struct{ provider.Provider }

func (f flaky) Put(ctx context.Context, k string, r io.Reader, m provider.PutMeta) (provider.Object, error) {
	if k == "bad" {
		return provider.Object{}, errors.New("boom")
	}
	return f.Provider.Put(ctx, k, r, m)
}

type readOnly struct{ provider.Provider }

func (readOnly) Put(context.Context, string, io.Reader, provider.PutMeta) (provider.Object, error) {
	panic("source written")
}
func (readOnly) Delete(context.Context, string, string) error { panic("source deleted") }

func TestInitialSyncCopiesEverything(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1", "dir/b", "22")
	r := run(t, src, dst, syncer.Options{})
	eq(t, r.Copied, []string{"a", "dir/b"})
	eq(t, r.BytesCopied, int64(3))
	eq(t, read(t, dst, "dir/b"), "22")
	if !exists(dst, syncer.ManifestKey) {
		t.Fatal("manifest not written")
	}
}

func TestSecondRunIsNoop(t *testing.T) {
	src, dst := memory.New(), &counting{Provider: memory.New()}
	put(t, src, "a", "1", "b", "2")
	run(t, src, dst, syncer.Options{})
	dst.puts = nil
	r := run(t, src, dst, syncer.Options{})
	eq(t, len(r.Copied), 0)
	eq(t, r.Plan.Skip, []string{"a", "b"})
	eq(t, dst.puts, []string{syncer.ManifestKey})
}

func TestOnlyChangedAndNewAreCopied(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1", "b", "2")
	run(t, src, dst, syncer.Options{})
	put(t, src, "b", "changed", "c", "new")
	r := run(t, src, dst, syncer.Options{})
	eq(t, reasons(r), map[string]syncer.Reason{"b": syncer.ReasonChanged, "c": syncer.ReasonNew})
	eq(t, read(t, dst, "b"), "changed")
}

func TestDestModifiedOutOfBandIsRestored(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1")
	run(t, src, dst, syncer.Options{})
	put(t, dst, "a", "tampered")
	r := run(t, src, dst, syncer.Options{})
	eq(t, reasons(r), map[string]syncer.Reason{"a": syncer.ReasonDestModified})
	eq(t, read(t, dst, "a"), "1")
}

func TestDestDeletedOutOfBandIsRestored(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1")
	run(t, src, dst, syncer.Options{})
	dst.Delete(ctx, "a", "")
	eq(t, run(t, src, dst, syncer.Options{}).Copied, []string{"a"})
}

func TestExtraDestKeptWithoutDelete(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1")
	put(t, dst, "extra", "x")
	r := run(t, src, dst, syncer.Options{})
	eq(t, len(r.Deleted), 0)
	if !exists(dst, "extra") {
		t.Fatal("extra removed")
	}
}

func TestDeleteRemovesExtraButNeverManifest(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1", "b", "2")
	run(t, src, dst, syncer.Options{})
	src.Delete(ctx, "b", "")
	r := run(t, src, dst, syncer.Options{Delete: true})
	eq(t, r.Deleted, []string{"b"})
	if exists(dst, "b") || !exists(dst, syncer.ManifestKey) {
		t.Fatal("wrong delete")
	}
}

func TestMaxDeleteAbortsBeforeChanges(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "new", "1")
	put(t, dst, "x", "1", "y", "2")
	_, err := syncer.Run(ctx, src, dst, syncer.Options{Delete: true, MaxDelete: 1})
	if !errors.Is(err, syncer.ErrTooManyDeletes) {
		t.Fatalf("err = %v", err)
	}
	if exists(dst, "new") || !exists(dst, "x") {
		t.Fatal("changes made despite abort")
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1")
	put(t, dst, "old", "x")
	r := run(t, src, dst, syncer.Options{Delete: true, DryRun: true})
	eq(t, reasons(r), map[string]syncer.Reason{"a": syncer.ReasonNew})
	eq(t, r.Plan.Delete, []string{"old"})
	if exists(dst, "a") || !exists(dst, "old") || exists(dst, syncer.ManifestKey) {
		t.Fatal("dry run changed destination")
	}
}

func TestExcludePatterns(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "keep", "1", "tmp/x.log", "2")
	put(t, dst, "tmp/y.log", "3")
	r := run(t, src, dst, syncer.Options{Exclude: []string{"tmp/*"}, Delete: true})
	eq(t, r.Copied, []string{"keep"})
	eq(t, len(r.Deleted), 0)
	if !exists(dst, "tmp/y.log") || exists(dst, "tmp/x.log") {
		t.Fatal("exclude not honoured")
	}
}

func TestIdenticalPreexistingObjectsAreAdopted(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "same")
	put(t, dst, "a", "same")
	r := run(t, src, dst, syncer.Options{})
	eq(t, len(r.Copied), 0)
	eq(t, r.Plan.Skip, []string{"a"})
	put(t, src, "a", "new")
	plan, _ := syncer.BuildPlan(ctx, src, dst, syncer.LoadManifest(ctx, dst), syncer.Options{})
	eq(t, plan.Copy[0].Reason, syncer.ReasonChanged)
}

func TestCorruptManifestFallsBackToComparison(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "1")
	run(t, src, dst, syncer.Options{})
	put(t, dst, syncer.ManifestKey, "{not json")
	r := run(t, src, dst, syncer.Options{})
	eq(t, len(r.Copied), 0)
}

func TestPerObjectErrorsDoNotStopSyncAndAreRetried(t *testing.T) {
	src, dst := memory.New(), flaky{memory.New()}
	put(t, src, "good", "1", "bad", "2")
	r := run(t, src, dst, syncer.Options{})
	if r.OK() || r.Errors["bad"] == nil {
		t.Fatal("expected error for bad")
	}
	eq(t, r.Copied, []string{"good"})
	r2 := run(t, src, dst, syncer.Options{})
	eq(t, reasons(r2), map[string]syncer.Reason{"bad": syncer.ReasonNew})
}

func TestSourceNeverWritten(t *testing.T) {
	m := memory.New()
	put(t, m, "a", "1")
	if r := run(t, readOnly{m}, memory.New(), syncer.Options{Delete: true}); !r.OK() {
		t.Fatal(r.Errors)
	}
}

func TestParallelCopyManyObjects(t *testing.T) {
	src, dst := memory.New(), memory.New()
	var want []string
	for i := 0; i < 50; i++ {
		k := "k" + strings.Repeat("x", i)
		put(t, src, k, k)
		want = append(want, k)
	}
	sort.Strings(want)
	r := run(t, src, dst, syncer.Options{Workers: 8})
	eq(t, r.Copied, want)
}

func TestS3BucketToBucketIncremental(t *testing.T) {
	c := s3fake.Client(t, "src-bucket", "dst-bucket")
	src, dst := s3p.New(c, "src-bucket", "data"), s3p.New(c, "dst-bucket", "backup/")
	put(t, src, "a", "1", "x/b", "2")
	put(t, s3p.New(c, "src-bucket", ""), "outside-prefix", "no")

	eq(t, run(t, src, dst, syncer.Options{}).Copied, []string{"a", "x/b"})
	eq(t, read(t, s3p.New(c, "dst-bucket", ""), "backup/x/b"), "2")
	eq(t, len(run(t, src, dst, syncer.Options{}).Copied), 0)
	put(t, src, "a", "changed")
	eq(t, run(t, src, dst, syncer.Options{}).Copied, []string{"a"})
	src.Delete(ctx, "x/b", "")
	eq(t, run(t, src, dst, syncer.Options{Delete: true}).Deleted, []string{"x/b"})
}

func TestS3ToLocalCrossProvider(t *testing.T) {
	c := s3fake.Client(t, "src-bucket")
	src := s3p.New(c, "src-bucket", "")
	dst, _ := local.New(t.TempDir())
	put(t, src, "k/v.txt", "hello")
	eq(t, run(t, src, dst, syncer.Options{}).Copied, []string{"k/v.txt"})
	eq(t, len(run(t, src, dst, syncer.Options{}).Copied), 0)
	eq(t, read(t, dst, "k/v.txt"), "hello")
}

func TestDeletePercentGuard(t *testing.T) {
	src, dst := memory.New(), memory.New()
	for i := range 40 {
		put(t, src, fmt.Sprintf("f%02d", i), "x")
	}
	run(t, src, dst, syncer.Options{})
	for i := range 6 { // 6 of 40 = 15%
		src.Delete(ctx, fmt.Sprintf("f%02d", i), "")
	}
	_, err := syncer.Run(ctx, src, dst, syncer.Options{Delete: true, MaxDelete: -1, MaxDeletePercent: 10})
	if !errors.Is(err, syncer.ErrTooManyDeletes) || !strings.Contains(err.Error(), "6 of 40") {
		t.Fatalf("err = %v", err)
	}
	if !exists(dst, "f00") {
		t.Fatal("deleted despite guard")
	}
	src.Delete(ctx, "f06", "") // a few deletes stay under MinDeleteGuard only when <= 5; approved run passes
	r := run(t, src, dst, syncer.Options{Delete: true, MaxDelete: -1})
	if len(r.Deleted) != 7 {
		t.Fatalf("deleted %v", r.Deleted)
	}
	src.Delete(ctx, "f07", "") // 1 delete: below MinDeleteGuard
	if _, err := syncer.Run(ctx, src, dst, syncer.Options{Delete: true, MaxDelete: -1, MaxDeletePercent: 10}); err != nil {
		t.Fatal(err)
	}
}

// crashState loses everything but checkpoints: as if the worker died before the final save.
type crashState struct{ recs map[string]syncer.Record }

func (c *crashState) Load(context.Context) (map[string]syncer.Record, error) {
	out := map[string]syncer.Record{}
	for k, v := range c.recs {
		out[k] = v
	}
	return out, nil
}
func (c *crashState) Save(context.Context, map[string]syncer.Record) error {
	return errors.New("killed")
}
func (c *crashState) Checkpoint(_ context.Context, r map[string]syncer.Record) error {
	for k, v := range r {
		c.recs[k] = v
	}
	return nil
}

func TestCheckpointResume(t *testing.T) {
	src, dst := memory.New(), memory.New()
	for i := range 450 {
		put(t, src, fmt.Sprintf("f%03d", i), "x")
	}
	st := &crashState{recs: map[string]syncer.Record{}}
	if _, err := syncer.Run(ctx, src, dst, syncer.Options{State: st, MaxDelete: -1, Workers: 1}); err == nil {
		t.Fatal("want save error")
	}
	if len(st.recs) < 400 || st.recs["f000"].SHA256 == "" {
		t.Fatalf("checkpointed %d records", len(st.recs))
	}
	r, err := syncer.Run(ctx, src, dst, syncer.Options{State: st, MaxDelete: -1})
	// The 400 checkpointed are known; the rest were written before the crash
	// and are adopted by digest. Nothing is copied again.
	if err == nil || len(r.Copied) != 0 || len(r.Plan.Skip) != 450 {
		t.Fatalf("resumed run copied %d (checkpointed %d), %v", len(r.Copied), len(st.recs), err)
	}
}

// lying reports a wrong MD5 for every object.
type lying struct{ provider.Provider }

func (l lying) List(ctx context.Context, p, c string) (provider.Page, error) {
	pg, err := l.Provider.List(ctx, p, c)
	for i := range pg.Objects {
		pg.Objects[i].Hashes = map[provider.HashType]string{provider.HashMD5: "00000000000000000000000000000000"}
	}
	return pg, err
}

func TestDigestVerified(t *testing.T) {
	src, dst := memory.New(), memory.New()
	put(t, src, "a", "hello")
	r, err := syncer.Run(ctx, lying{src}, dst, syncer.Options{MaxDelete: -1})
	if err != nil || !errors.Is(r.Errors["a"], syncer.ErrDigestMismatch) {
		t.Fatalf("mismatch not detected: %v %v", r.Errors, err)
	}
}

// A run that reaches MaxBytes copies what fits, deletes nothing (a renamed
// file may not have reached its new name yet) and the next run continues.
func TestMaxBytes(t *testing.T) {
	ctx := context.Background()
	// A two-way run deletes nothing anyway: the next one brings "old" back.
	for name, c := range map[string]struct {
		sync func(context.Context, provider.Provider, provider.Provider, syncer.Options) (*syncer.Result, error)
		rest int64
		old  bool // still on the destination after the last run
	}{"mirror": {syncer.Run, 4, false}, "bisync": {syncer.RunBidirectional, 8, true}} {
		t.Run(name, func(t *testing.T) {
			sync := c.sync
			src, dst := memory.New(), memory.New()
			put(t, src, "old", "1234")
			opts := syncer.Options{Delete: true, MaxDelete: -1, Workers: 2}
			if _, err := sync(ctx, src, dst, opts); err != nil {
				t.Fatal(err)
			}
			if err := src.Delete(ctx, "old", ""); err != nil {
				t.Fatal(err)
			}
			put(t, src, "a", "1234", "b", "1234", "new", "1234")
			opts.MaxBytes = 9
			res, err := sync(ctx, src, dst, opts)
			if !errors.Is(err, syncer.ErrByteLimit) || res.BytesCopied != 8 || len(res.Copied) != 2 || len(res.Deleted) != 0 || !exists(dst, "old") {
				t.Fatalf("limited run: %v %+v", err, res)
			}
			res, err = sync(ctx, src, dst, opts)
			if err != nil || res.BytesCopied != c.rest || exists(dst, "old") != c.old || exists(src, "old") != c.old || !exists(dst, "new") {
				t.Fatalf("next run: %v %+v", err, res)
			}
		})
	}
}
