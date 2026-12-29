package syncer

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// Conflict policies for bidirectional runs (MVP-SPEC §5).
const (
	LastWriterWins = "last_writer_wins" // newer modification time wins (default)
	SourceWins     = "source_wins"
	TargetWins     = "target_wins"
	KeepBoth       = "keep_both" // the winner as LWW; the loser is kept on both sides
)

// ConflictDir holds losing versions: .conflict/<UTC time>/<key>. It is never synced.
const ConflictDir = ".conflict/"

// Conflict is a key changed on both sides since the last run.
type Conflict struct {
	Key    string `json:"key"`
	Winner string `json:"winner"`          // "source" or "destination"
	Saved  string `json:"saved,omitempty"` // where the losing version was kept
	src    provider.Object
	dst    provider.Object
}

// ValidPolicy reports whether p names a conflict policy ("" = default).
func ValidPolicy(p string) bool {
	switch p {
	case "", LastWriterWins, SourceWins, TargetWins, KeepBoth:
		return true
	}
	return false
}

// RunBidirectional syncs both ways: changes on either side are copied to the
// other, deletes are propagated, and keys changed on both sides since the last
// run are resolved by opts.ConflictPolicy without losing data (the losing
// version is copied under ConflictDir first). Records keep Src = source ETag
// and Dst = destination ETag as in one-way runs. Every run lists both sides.
func RunBidirectional(ctx context.Context, src, dst provider.Provider, opts Options) (*Result, error) {
	if !ValidPolicy(opts.ConflictPolicy) {
		return nil, fmt.Errorf("%w: unknown conflict policy %q", provider.ErrFatal, opts.ConflictPolicy)
	}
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
	a, err := index(ctx, src, opts)
	if err != nil {
		return nil, fmt.Errorf("list source: %w", err)
	}
	b, err := index(ctx, dst, opts)
	if err != nil {
		return nil, fmt.Errorf("list destination: %w", err)
	}
	plan := planBidirectional(a, b, manifest, opts.ConflictPolicy)
	res := &Result{Plan: plan, Errors: map[string]error{}, DryRun: opts.DryRun, Mode: ModeFull}
	if n := len(plan.Delete) + len(plan.DeleteSrc); opts.MaxDelete >= 0 && n > opts.MaxDelete {
		return res, fmt.Errorf("%w: %d > limit %d", ErrTooManyDeletes, n, opts.MaxDelete)
	}
	if n, total := len(plan.Delete)+len(plan.DeleteSrc), len(manifest); opts.MaxDeletePercent > 0 && n > MinDeleteGuard &&
		float64(n)*100 > opts.MaxDeletePercent*float64(max(total, 1)) {
		return res, fmt.Errorf("%w: %d of %d synced objects (%.0f%%) > %.0f%%", ErrTooManyDeletes, n, total,
			float64(n)*100/float64(max(total, 1)), opts.MaxDeletePercent)
	}
	if opts.DryRun {
		return res, nil
	}

	// Keep losing versions first: nothing is overwritten before it is saved.
	stamp := time.Now().UTC().Format("20060102T150405Z")
	conflicts := plan.Conflicts[:0:0]
	for _, c := range plan.Conflicts {
		c.Saved = ConflictDir + stamp + "/" + c.Key
		var err error
		if c.Winner == "source" { // destination version loses
			_, err = copyAs(ctx, opts.Slots, dst, dst, c.dst, c.Saved)
			if err == nil && opts.ConflictPolicy == KeepBoth {
				_, err = copyAs(ctx, opts.Slots, dst, src, c.dst, c.Saved)
			}
		} else {
			_, err = copyAs(ctx, opts.Slots, src, src, c.src, c.Saved)
			if err == nil && opts.ConflictPolicy == KeepBoth {
				_, err = copyAs(ctx, opts.Slots, src, dst, c.src, c.Saved)
			}
		}
		if err != nil {
			res.Errors[c.Key] = fmt.Errorf("keep losing version: %w", err)
			emit("error", c.Key)
			continue
		}
		emit("conflict ("+c.Winner+" wins)", c.Key)
		conflicts = append(conflicts, c)
		cp := Copy{Object: c.src, Reason: ReasonChanged}
		if c.Winner == "destination" {
			cp = Copy{Object: c.dst, Reason: ReasonChanged, Reverse: true}
		}
		res.Plan.Copy = append(res.Plan.Copy, cp)
	}
	res.Plan.Conflicts = conflicts

	share := opts.Slots.PerRun(bigFiles)
	workers := opts.Workers
	if workers <= 0 {
		workers = 4
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	left := budget{max: opts.MaxBytes}
	limited := false
	step := opts.steps(res.Plan.Copy)
	for _, c := range res.Plan.Copy {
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
			from, to := src, dst
			if c.Reverse {
				from, to = dst, src
			}
			out, sum, err := transfer(ctx, share, from, to, c.Object, c.Object.Path)
			mu.Lock()
			defer mu.Unlock()
			k := c.Object.Path
			if err != nil {
				left.settle(c.Object.Size, 0)
				res.Errors[k] = err
				emit("error", k)
				return
			}
			if c.Reverse {
				manifest[k] = Record{Src: out.ETag, Dst: c.Object.ETag, SrcID: out.ID, SHA256: sum}
				emit("copy <- ("+string(c.Reason)+")", k)
			} else {
				manifest[k] = Record{Src: c.Object.ETag, Dst: out.ETag, SrcID: c.Object.ID, SHA256: sum}
				emit("copy -> ("+string(c.Reason)+")", k)
			}
			res.Copied = append(res.Copied, k)
			if n := c.Object.Size; n >= 0 {
				res.BytesCopied += n
			} else if out.Size > 0 {
				res.BytesCopied += out.Size
				left.settle(-1, out.Size)
			}
		}(c)
	}
	wg.Wait()
	sort.Strings(res.Copied)

	if limited {
		plan.Delete, plan.DeleteSrc = nil, nil // a moved file may not have reached its new place yet
	}
	for _, d := range []struct {
		p    provider.Provider
		keys []string
	}{{dst, plan.Delete}, {src, plan.DeleteSrc}} {
		for _, k := range d.keys {
			if err := d.p.Delete(ctx, k, ""); err != nil && !errors.Is(err, provider.ErrNotFound) {
				res.Errors[k] = err
				emit("error", k)
				continue
			}
			delete(manifest, k)
			res.Deleted = append(res.Deleted, k)
			emit("delete", k)
		}
	}
	for k, r := range plan.adopt {
		if r == (Record{}) {
			delete(manifest, k) // gone on both sides
		} else {
			manifest[k] = r
		}
	}
	if err := state.Save(ctx, manifest); err != nil {
		return res, fmt.Errorf("save state: %w", err)
	}
	if limited {
		return res, ErrByteLimit
	}
	return res, nil
}

// planBidirectional compares both listings with the records of the last run.
func planBidirectional(a, b map[string]provider.Object, manifest map[string]Record, policy string) Plan {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	for k := range manifest {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)

	plan := Plan{adopt: map[string]Record{}}
	for _, k := range sorted {
		s, inA := a[k]
		d, inB := b[k]
		rec, known := manifest[k]
		changedA := inA && (!known || rec.Src != s.ETag)
		changedB := inB && (!known || rec.Dst != d.ETag)
		switch {
		case !inA && !inB: // deleted on both sides
			plan.adopt[k] = Record{}
		case inA && inB && (!known || changedA && changedB):
			if provider.SameContent(s, d) {
				plan.Skip = append(plan.Skip, k)
				plan.adopt[k] = Record{Src: s.ETag, Dst: d.ETag, SrcID: s.ID}
			} else {
				plan.Conflicts = append(plan.Conflicts, Conflict{Key: k, Winner: winner(s, d, policy), src: s, dst: d})
			}
		case inA && changedA: // new or changed on the source; wins over a delete on the destination
			plan.Copy = append(plan.Copy, Copy{Object: s, Reason: reason(inB, known)})
		case inB && changedB:
			plan.Copy = append(plan.Copy, Copy{Object: d, Reason: reason(inA, known), Reverse: true})
		case inA && !inB: // unchanged on the source, deleted on the destination
			plan.DeleteSrc = append(plan.DeleteSrc, k)
		case inB && !inA:
			plan.Delete = append(plan.Delete, k)
		default:
			plan.Skip = append(plan.Skip, k)
		}
	}
	return plan
}

func reason(otherSide, known bool) Reason {
	switch {
	case !known && !otherSide:
		return ReasonNew
	case !otherSide:
		return ReasonDestModified // deleted on the other side, changed here: the change wins
	}
	return ReasonChanged
}

func winner(s, d provider.Object, policy string) string {
	switch policy {
	case SourceWins:
		return "source"
	case TargetWins:
		return "destination"
	}
	if d.ModTime.After(s.ModTime) {
		return "destination"
	}
	return "source" // newer or equal (or unknown) time on the source
}

// copyAs streams o from one provider to key on another (or the same) one.
func copyAs(ctx context.Context, s *slots.Slots, from, to provider.Provider, o provider.Object, key string) (provider.Object, error) {
	out, _, err := transfer(ctx, s, from, to, o, path.Clean(key))
	return out, err
}
