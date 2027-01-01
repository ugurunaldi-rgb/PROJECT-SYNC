// Package syncer implements one-way incremental sync between two Providers.
//
// Incremental state comes from Options.State: by default a manifest in the
// destination at ManifestKey, or the Postgres store (state/pgstate). Either way
// it is metadata only (ADR-0002). For each synced key it records the source ETag and the
// destination ETag after the copy. A key is copied again only when it is
// missing in the destination, its source ETag changed, or the destination copy
// was modified out of band. ETags are never compared across providers.
package syncer

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	ManifestKey     = ".cloudsync/manifest.json"
	manifestVersion = 1
)

type Reason string

const (
	ReasonNew          Reason = "new"
	ReasonUnknown      Reason = "unknown"
	ReasonChanged      Reason = "changed"
	ReasonDestModified Reason = "dest-modified"
)

type Copy struct {
	Object  provider.Object
	Reason  Reason
	Reverse bool // bidirectional runs: destination -> source
}

type Plan struct {
	Copy   []Copy
	Delete []string
	Skip   []string
	// Bidirectional runs only.
	Conflicts []Conflict
	// tokens of skipped keys, adopted into the manifest after the run
	adopt map[string]Record
	// one-way KeepBoth runs: keys both sides changed
	keep    bool
	clashes []clash
}

type Record struct {
	Src    string `json:"src"`
	Dst    string `json:"dst"`
	SrcID  string `json:"id,omitempty"`     // source object id, to map ID-only delete events
	SHA256 string `json:"sha256,omitempty"` // content digest computed by us during the transfer
}

type Options struct {
	Delete    bool
	DryRun    bool
	Exclude   []string // path.Match globs on keys
	Only      []string // files and folders that take part; empty = all
	MaxDelete int      // abort before changing anything if more deletes are planned; <0 = no limit
	// MaxDeletePercent aborts before changing anything when the planned deletes
	// exceed this share of the synced objects (and more than MinDeleteGuard
	// objects); 0 = off. The worker uses 10 unless a person approved the run.
	MaxDeletePercent float64
	Workers          int          // parallel transfers, at most 4 of big files; <=0 means 4
	Slots            *slots.Slots // shared with other runs: files copied at one time; nil = no limit
	// Progress is told how many bytes of what is to be copied are done; it
	// may be called from several copies at once.
	Progress func(done, total int)
	OnEvent  func(action, key string)
	State    State // nil = ManifestState in the destination
	// Cursors enables delta mode: when the source supports Changes, only the
	// changes since the stored token are planned instead of listing everything.
	Cursors Cursors
	Full    bool // force a full listing (reconcile) even if a delta token exists
	// MaxBytes stops starting copies once they would move more than this in
	// one run; 0 = no limit. The run then deletes nothing and returns
	// ErrByteLimit; the next run continues with what is left.
	MaxBytes int64
	// ConflictPolicy resolves keys changed on both sides. One-way runs know
	// only KeepBoth, see oneWayKeep.
	ConflictPolicy string
}

// Cursors stores delta tokens per side ("src"/"dst"); state/pgstate implements it.
type Cursors interface {
	Cursor(ctx context.Context, side string) (string, error)
	SetCursor(ctx context.Context, side, token string) error
}

// LatestCursor is optionally implemented by adapters that can hand out a
// "now" delta token without enumerating every item.
type LatestCursor interface {
	LatestCursor(ctx context.Context) (string, error)
}

const (
	ModeFull  = "full"
	ModeDelta = "delta"
)

// State persists per-key sync records between runs (metadata only).
type State interface {
	Load(ctx context.Context) (map[string]Record, error)
	Save(ctx context.Context, records map[string]Record) error
}

// Checkpointer is a State that can also add records during a run, so a run
// that is killed resumes where it stopped instead of copying everything again.
type Checkpointer interface {
	Checkpoint(ctx context.Context, records map[string]Record) error
}

// Checkpoint cadence: after this many copies or this much time.
const (
	checkpointEvery = 200
	checkpointAfter = 30 * time.Second
)

// ManifestState keeps records in the destination at ManifestKey.
type ManifestState struct{ Dst provider.Provider }

func (m ManifestState) Load(ctx context.Context) (map[string]Record, error) {
	return LoadManifest(ctx, m.Dst), nil
}

func (m ManifestState) Save(ctx context.Context, records map[string]Record) error {
	return SaveManifest(ctx, m.Dst, records)
}

type Result struct {
	Plan        Plan
	Copied      []string
	Deleted     []string
	Errors      map[string]error
	BytesCopied int64
	DryRun      bool
	Mode        string // ModeFull or ModeDelta
}

func (r *Result) OK() bool { return len(r.Errors) == 0 }

var ErrTooManyDeletes = errors.New("too many deletes planned")

// MinDeleteGuard: the percentage guard ignores runs deleting this many objects or fewer.
const MinDeleteGuard = 5

// hidden reports whether a key takes no part in the run: excluded, or outside
// what was chosen. A hidden file is as if it were not there, on both sides, so
// leaving something out never deletes it.
func (o Options) hidden(key string) bool {
	if excluded(key, o.Exclude) {
		return true
	}
	for _, c := range o.Only {
		if key == c || strings.HasPrefix(key, c+"/") {
			return false
		}
	}
	return len(o.Only) > 0
}

func excluded(key string, patterns []string) bool {
	if strings.HasPrefix(key, ".cloudsync/") || strings.HasPrefix(key, ConflictDir) {
		return true
	}
	for _, p := range patterns {
		if ok, _ := path.Match(p, key); ok {
			return true
		}
	}
	return false
}

func LoadManifest(ctx context.Context, dst provider.Provider) map[string]Record {
	rc, _, err := dst.Get(ctx, ManifestKey, nil)
	if err != nil {
		return map[string]Record{}
	}
	defer rc.Close()
	var m struct {
		Version int               `json:"version"`
		Objects map[string]Record `json:"objects"`
	}
	if json.NewDecoder(rc).Decode(&m) != nil || m.Version != manifestVersion || m.Objects == nil {
		return map[string]Record{} // corrupt/unknown -> fall back to comparison
	}
	return m.Objects
}

func SaveManifest(ctx context.Context, dst provider.Provider, objs map[string]Record) error {
	body, err := json.MarshalIndent(map[string]any{"version": manifestVersion, "objects": objs}, "", " ")
	if err != nil {
		return err
	}
	_, err = dst.Put(ctx, ManifestKey, bytes.NewReader(body), provider.PutMeta{Size: int64(len(body)), ContentType: "application/json"})
	return err
}

func index(ctx context.Context, p provider.Provider, opts Options) (map[string]provider.Object, error) {
	objs, err := provider.ListAll(ctx, p, "")
	if err != nil {
		return nil, err
	}
	m := make(map[string]provider.Object, len(objs))
	for _, o := range objs {
		if !o.IsDir && !opts.hidden(o.Path) {
			m[o.Path] = o
		}
	}
	return m, nil
}

func BuildPlan(ctx context.Context, src, dst provider.Provider, manifest map[string]Record, opts Options) (Plan, error) {
	srcObjs, err := index(ctx, src, opts)
	if err != nil {
		return Plan{}, fmt.Errorf("list source: %w", err)
	}
	dstObjs, err := index(ctx, dst, opts)
	if err != nil {
		return Plan{}, fmt.Errorf("list destination: %w", err)
	}
	keys := make([]string, 0, len(srcObjs))
	for k := range srcObjs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	plan := Plan{adopt: map[string]Record{}, keep: opts.ConflictPolicy == KeepBoth}
	for _, k := range keys {
		d, inDst := dstObjs[k]
		plan.decide(srcObjs[k], d, inDst, manifest)
	}
	if opts.Delete {
		for k := range dstObjs {
			_, synced := manifest[k]
			if _, ok := srcObjs[k]; !ok && (synced || !plan.keep) {
				plan.Delete = append(plan.Delete, k)
			}
		}
		sort.Strings(plan.Delete)
	}
	return plan, nil
}

// decide adds the action for one source object to the plan.
func (plan *Plan) decide(s, d provider.Object, inDst bool, manifest map[string]Record) {
	k := s.Path
	rec, known := manifest[k]
	switch {
	case !inDst:
		plan.Copy = append(plan.Copy, Copy{Object: s, Reason: ReasonNew})
	case plan.keep && known:
		switch {
		case rec.Src == s.ETag && rec.Dst == d.ETag:
			plan.Skip = append(plan.Skip, k)
		case rec.Dst == d.ETag:
			plan.Copy = append(plan.Copy, Copy{Object: s, Reason: ReasonChanged})
		case provider.SameContent(s, d):
			plan.Skip = append(plan.Skip, k)
			plan.adopt[k] = Record{Src: s.ETag, Dst: d.ETag, SrcID: s.ID}
		case rec.Src == s.ETag:
			// Only the destination's was edited. The record keeps saying what we
			// wrote there, so a later source change keeps both.
			plan.Skip = append(plan.Skip, k)
		default:
			plan.clashes = append(plan.clashes, clash{s, d})
		}
	case plan.keep && !provider.SameContent(s, d):
		plan.clashes = append(plan.clashes, clash{s, d})
	case !known:
		if provider.SameContent(s, d) { // never synced by us, but provably identical
			plan.Skip = append(plan.Skip, k)
			plan.adopt[k] = Record{Src: s.ETag, Dst: d.ETag, SrcID: s.ID}
		} else {
			plan.Copy = append(plan.Copy, Copy{Object: s, Reason: ReasonUnknown})
		}
	case rec.Src != s.ETag:
		plan.Copy = append(plan.Copy, Copy{Object: s, Reason: ReasonChanged})
	case rec.Dst != d.ETag || s.Size >= 0 && d.Size != s.Size: // -1: size known only after export
		plan.Copy = append(plan.Copy, Copy{Object: s, Reason: ReasonDestModified})
	default:
		plan.Skip = append(plan.Skip, k)
	}
}

// BuildDeltaPlan plans only the source changes in cs. Upserts are checked
// against the destination with Stat; deletes reported by ID only are mapped
// to paths through the records' source ids.
func BuildDeltaPlan(ctx context.Context, dst provider.Provider, manifest map[string]Record, cs provider.ChangeSet, opts Options) (Plan, error) {
	plan := Plan{adopt: map[string]Record{}, keep: opts.ConflictPolicy == KeepBoth}
	byID := map[string]string{}
	for k, r := range manifest {
		if r.SrcID != "" {
			byID[r.SrcID] = k
		}
	}
	latest := map[string]provider.Object{} // last upsert per path wins
	deleted := map[string]bool{}
	gone := func(o provider.Object) {
		k := o.Path
		if k == "" {
			k = byID[o.ID]
		}
		if k == "" {
			return // never synced by us
		}
		if o.IsDir {
			// Adapters that cannot tell a deleted file from a folder
			// (Dropbox) report IsDir: drop the key itself too.
			if _, ok := manifest[k]; ok {
				deleted[k] = true
				delete(latest, k)
			}
			for mk := range manifest {
				if strings.HasPrefix(mk, k+"/") {
					deleted[mk] = true
					delete(latest, mk)
				}
			}
			return
		}
		deleted[k] = true
		delete(latest, k)
	}
	for _, c := range cs.Changes {
		switch c.Kind {
		case provider.Deleted:
			gone(c.Object)
		case provider.Moved:
			gone(provider.Object{Path: c.OldPath})
			fallthrough
		case provider.Upsert:
			if c.Object.IsDir || c.Object.Path == "" || opts.hidden(c.Object.Path) {
				continue
			}
			latest[c.Object.Path] = c.Object
			delete(deleted, c.Object.Path)
		}
	}
	keys := make([]string, 0, len(latest))
	for k := range latest {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		d, err := dst.Stat(ctx, k)
		if err != nil && !errors.Is(err, provider.ErrNotFound) {
			return Plan{}, fmt.Errorf("stat destination %s: %w", k, err)
		}
		plan.decide(latest[k], d, err == nil, manifest)
	}
	if opts.Delete {
		for k := range deleted {
			_, synced := manifest[k]
			if !opts.hidden(k) && (synced || !plan.keep) {
				plan.Delete = append(plan.Delete, k)
			}
		}
		sort.Strings(plan.Delete)
	}
	return plan, nil
}

// planRun picks delta or full mode. next is the source token to store after
// a clean run ("" = none).
func planRun(ctx context.Context, src, dst provider.Provider, manifest map[string]Record, opts Options) (plan Plan, mode, next string, err error) {
	useDelta := opts.Cursors != nil && src.Capabilities().Delta
	if useDelta && !opts.Full {
		tok, err := opts.Cursors.Cursor(ctx, "src")
		if err != nil {
			return Plan{}, "", "", fmt.Errorf("load cursor: %w", err)
		}
		if tok != "" {
			cs, next, err := src.Changes(ctx, tok)
			if err != nil {
				return Plan{}, "", "", fmt.Errorf("source changes: %w", err)
			}
			if !cs.Reset {
				plan, err := BuildDeltaPlan(ctx, dst, manifest, cs, opts)
				return plan, ModeDelta, next, err
			}
		}
	}
	if useDelta { // take the token before listing so nothing changed during the scan is lost
		if lc, ok := src.(LatestCursor); ok {
			next, err = lc.LatestCursor(ctx)
		} else {
			_, next, err = src.Changes(ctx, "")
		}
		if err != nil {
			return Plan{}, "", "", fmt.Errorf("source delta token: %w", err)
		}
	}
	plan, err = BuildPlan(ctx, src, dst, manifest, opts)
	return plan, ModeFull, next, err
}

func copyOne(ctx context.Context, s *slots.Slots, src, dst provider.Provider, o provider.Object) (provider.Object, string, error) {
	return transfer(ctx, s, src, dst, o, o.Path)
}

// ErrDigestMismatch: the bytes moved do not match a digest the source or
// destination reported (changed while read, or corrupted). Retrying is safe.
var ErrDigestMismatch = fmt.Errorf("%w: content digest mismatch", provider.ErrRetryable)

// bigFiles is how many big files one run copies at one time.
const bigFiles = 4

// slowStep is how much longer each wait for a throttling cloud is.
var slowStep = time.Second

// transfer copies o like transferOnce. When a cloud asks to slow down it waits
// (without a slot) and tries again.
func transfer(ctx context.Context, s *slots.Slots, from, to provider.Provider, o provider.Object, key string) (provider.Object, string, error) {
	const attempts = 30 // waits grow by a second: about seven minutes in all
	for a := 1; ; a++ {
		out, sum, err := transferOnce(ctx, s, from, to, o, key)
		var rl *provider.RateLimitedError
		if a == attempts || !errors.As(err, &rl) {
			return out, sum, err
		}
		select {
		case <-time.After(max(rl.RetryAfter, time.Duration(min(a, 60))*slowStep)):
		case <-ctx.Done():
			return out, sum, ctx.Err()
		}
	}
}

// transferOnce streams o to key on dst, computing SHA-256 (and the digests the
// two sides report) on the way, and verifies them: the source's digest of
// what was read and the destination's digest of what was stored.
func transferOnce(ctx context.Context, s *slots.Slots, from, to provider.Provider, o provider.Object, key string) (provider.Object, string, error) {
	release, err := s.Acquire(ctx, o.Size)
	if err != nil {
		return provider.Object{}, "", err
	}
	defer release()
	rc, _, err := readahead.Open(ctx, from, o.Path)
	if err != nil {
		return provider.Object{}, "", err
	}
	defer rc.Close()
	hs := map[provider.HashType]hash.Hash{provider.HashSHA256: sha256.New(), provider.HashMD5: md5.New()}
	if o.Hashes[provider.HashSHA1] != "" {
		hs[provider.HashSHA1] = sha1.New()
	}
	ws := make([]io.Writer, 0, len(hs))
	for _, h := range hs {
		ws = append(ws, h)
	}
	n := &countWriter{}
	out, err := to.Put(ctx, key, io.TeeReader(rc, io.MultiWriter(append(ws, n)...)), provider.PutMeta{Size: o.Size})
	if err != nil {
		return out, "", err
	}
	got := map[provider.HashType]string{}
	for t, h := range hs {
		got[t] = hex.EncodeToString(h.Sum(nil))
	}
	if o.Size >= 0 && n.n != o.Size {
		return out, "", fmt.Errorf("%w: read %d bytes, source reported %d", ErrDigestMismatch, n.n, o.Size)
	}
	for _, side := range []struct {
		name string
		h    map[provider.HashType]string
	}{{"source", o.Hashes}, {"destination", out.Hashes}} {
		for t, want := range side.h {
			if g, ok := got[t]; ok && want != "" && !strings.EqualFold(g, want) {
				return out, "", fmt.Errorf("%w: %s %s %s, transferred %s", ErrDigestMismatch, side.name, t, want, g)
			}
		}
	}
	return out, got[provider.HashSHA256], nil
}

type countWriter struct{ n int64 }

func (c *countWriter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

// ErrByteLimit reports a run that stopped at Options.MaxBytes.
var ErrByteLimit = errors.New("transfer limit reached")

// budget hands out Options.MaxBytes to copies. Callers hold the run's mutex.
type budget struct{ max, used int64 }

// take reserves a copy of size bytes (negative = unknown); false = no room.
func (b *budget) take(size int64) bool {
	if b.max <= 0 {
		return true
	}
	if b.used >= b.max || b.used+max(size, 0) > b.max {
		return false
	}
	b.used += max(size, 0)
	return true
}

// settle corrects the reservation once a copy ended having moved n bytes.
func (b *budget) settle(size, n int64) { b.used += max(n, 0) - max(size, 0) }

// Run plans and executes a one-way sync from src to dst. The source is never written.
// NativeExporter is a source that can export documents with no byte content
// of their own (Google Docs, Sheets...) when read; Run enables it on the
// source side only.
type NativeExporter interface{ ExportNative() }

func Run(ctx context.Context, src, dst provider.Provider, opts Options) (*Result, error) {
	emit := opts.OnEvent
	if emit == nil {
		emit = func(string, string) {}
	}
	state := opts.State
	if state == nil {
		state = ManifestState{dst}
	}
	manifest, err := state.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}
	if manifest == nil {
		manifest = map[string]Record{}
	}
	if e, ok := src.(NativeExporter); ok {
		e.ExportNative()
	}
	plan, mode, next, err := planRun(ctx, src, dst, manifest, opts)
	if err != nil {
		return nil, err
	}
	res := &Result{Plan: plan, Errors: map[string]error{}, DryRun: opts.DryRun, Mode: mode}
	if opts.MaxDelete >= 0 && len(plan.Delete) > opts.MaxDelete {
		return res, fmt.Errorf("%w: %d > limit %d", ErrTooManyDeletes, len(plan.Delete), opts.MaxDelete)
	}
	if n, total := len(plan.Delete), len(manifest); opts.MaxDeletePercent > 0 && n > MinDeleteGuard &&
		float64(n)*100 > opts.MaxDeletePercent*float64(max(total, 1)) {
		return res, fmt.Errorf("%w: %d of %d synced objects (%.0f%%) > %.0f%%", ErrTooManyDeletes, n, total,
			float64(n)*100/float64(max(total, 1)), opts.MaxDeletePercent)
	}
	if opts.DryRun {
		for _, c := range plan.Copy {
			emit("copy ("+string(c.Reason)+")", c.Object.Path)
		}
		for _, k := range plan.Delete {
			emit("delete", k)
		}
		return res, nil
	}

	share := opts.Slots.PerRun(bigFiles)
	oneWayKeep(ctx, share, src, dst, &plan, manifest, res, emit)
	res.Plan = plan
	workers := opts.Workers
	if workers <= 0 {
		workers = 4
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	cp := newCheckpoints(state)
	left := budget{max: opts.MaxBytes}
	limited := false
	step := opts.steps(plan.Copy)
	for _, c := range plan.Copy {
		sem <- struct{}{}
		mu.Lock()
		ok := left.take(c.Object.Size)
		mu.Unlock()
		if !ok {
			limited = true
			<-sem
			break
		}
		wg.Add(1)
		go func(c Copy) {
			defer wg.Done()
			defer step(c.Object.Size)
			defer func() { <-sem }()
			out, sum, err := copyOne(ctx, share, src, dst, c.Object)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				left.settle(c.Object.Size, 0)
				res.Errors[c.Object.Path] = err
				emit("error", c.Object.Path)
				return
			}
			rec := Record{Src: c.Object.ETag, Dst: out.ETag, SrcID: c.Object.ID, SHA256: sum}
			manifest[c.Object.Path] = rec
			cp.add(ctx, c.Object.Path, rec)
			res.Copied = append(res.Copied, c.Object.Path)
			if n := c.Object.Size; n >= 0 {
				res.BytesCopied += n
			} else if out.Size > 0 {
				res.BytesCopied += out.Size
				left.settle(-1, out.Size)
			}
			emit("copy ("+string(c.Reason)+")", c.Object.Path)
		}(c)
	}
	wg.Wait()
	sort.Strings(res.Copied)

	if limited {
		plan.Delete = nil // a moved file may not have reached its new place yet
	}
	for _, k := range plan.Delete {
		if err := dst.Delete(ctx, k, ""); err != nil && !errors.Is(err, provider.ErrNotFound) {
			res.Errors[k] = err
			emit("error", k)
			continue
		}
		delete(manifest, k)
		res.Deleted = append(res.Deleted, k)
		emit("delete", k)
	}
	for k, r := range plan.adopt {
		manifest[k] = r
	}
	if err := state.Save(ctx, manifest); err != nil {
		return res, fmt.Errorf("save state: %w", err)
	}
	if limited {
		return res, ErrByteLimit
	}
	// Advance the source token only after a clean run; otherwise the same
	// changes are replayed next time (every step is idempotent).
	if next != "" && res.OK() {
		if err := opts.Cursors.SetCursor(ctx, "src", next); err != nil {
			return res, fmt.Errorf("save cursor: %w", err)
		}
	}
	return res, nil
}

// checkpoints batches finished records for a Checkpointer state. Callers hold
// the run's mutex; a failed checkpoint only costs a re-copy after a crash.
type checkpoints struct {
	c       Checkpointer
	pending map[string]Record
	last    time.Time
}

func newCheckpoints(s State) *checkpoints {
	c, _ := s.(Checkpointer)
	return &checkpoints{c: c, pending: map[string]Record{}, last: time.Now()}
}

func (c *checkpoints) add(ctx context.Context, key string, r Record) {
	if c.c == nil {
		return
	}
	c.pending[key] = r
	if len(c.pending) >= checkpointEvery || time.Since(c.last) >= checkpointAfter {
		if c.c.Checkpoint(ctx, c.pending) == nil {
			c.pending = map[string]Record{}
		}
		c.last = time.Now()
	}
}

// steps starts the count of a run and returns what one finished file calls.
// Progress is in bytes, so one large file counts for what it is.
func (o Options) steps(copies []Copy) func(size int64) {
	if o.Progress == nil {
		return func(int64) {}
	}
	weight := func(size int64) int64 { return max(size, 1) }
	var total int64
	for _, c := range copies {
		total += weight(c.Object.Size)
	}
	o.Progress(0, int(total))
	var done atomic.Int64
	return func(size int64) { o.Progress(int(done.Add(weight(size))), int(total)) }
}
