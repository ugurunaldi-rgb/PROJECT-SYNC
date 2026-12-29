package syncer

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// clash is a key of a one-way run that the source and the destination both
// have a version of their own of.
type clash struct{ src, dst provider.Object }

// oneWayKeep settles the clashes: the newer version keeps the name, the older
// one is put beside it at the destination, marked "çakışma" (clash). Nothing
// is overwritten before its copy is saved. The source is never written.
func oneWayKeep(ctx context.Context, s *slots.Slots, src, dst provider.Provider, plan *Plan, manifest map[string]Record, res *Result, emit func(string, string)) {
	mark := " (çakışma " + time.Now().UTC().Format("2006-01-02 150405") + ")"
	for _, c := range plan.clashes {
		k := c.src.Path
		ext := path.Ext(path.Base(k))
		if ext == path.Base(k) {
			ext = ""
		}
		beside := strings.TrimSuffix(k, ext) + mark + ext
		if identical(ctx, src, dst, c) {
			manifest[k] = Record{Src: c.src.ETag, Dst: c.dst.ETag, SrcID: c.src.ID}
			continue
		}
		if c.dst.ModTime.After(c.src.ModTime) {
			_, sum, err := transfer(ctx, s, src, dst, c.src, beside)
			if err != nil {
				res.Errors[k] = fmt.Errorf("keep older version: %w", err)
				emit("error", k)
				continue
			}
			// The destination's own version keeps the name: "kept" matches no
			// ETag, so a later source change keeps both again.
			manifest[k] = Record{Src: c.src.ETag, Dst: "kept", SrcID: c.src.ID, SHA256: sum}
			res.Copied = append(res.Copied, beside)
			res.BytesCopied += max(c.src.Size, 0)
		} else {
			if _, _, err := transfer(ctx, s, dst, dst, c.dst, beside); err != nil {
				res.Errors[k] = fmt.Errorf("keep older version: %w", err)
				emit("error", k)
				continue
			}
			plan.Copy = append(plan.Copy, Copy{Object: c.src, Reason: ReasonChanged})
		}
		emit("conflict", k)
	}
}

// identical reads both sides of a clash and compares them, for clouds that
// report no hash of the same kind. A read error counts as different: both are
// then kept.
func identical(ctx context.Context, src, dst provider.Provider, c clash) bool {
	if c.src.Size < 0 || c.src.Size != c.dst.Size {
		return false
	}
	for t, h := range c.src.Hashes {
		if h != "" && c.dst.Hashes[t] != "" {
			return false // comparable, and SameContent said no
		}
	}
	sum := func(p provider.Provider, key string) string {
		rc, _, err := p.Get(ctx, key, nil)
		if err != nil {
			return ""
		}
		defer rc.Close()
		h := sha256.New()
		if _, err := io.Copy(h, rc); err != nil {
			return ""
		}
		return string(h.Sum(nil))
	}
	a := sum(src, c.src.Path)
	return a != "" && a == sum(dst, c.dst.Path)
}
