package jobs

import (
	"context"
	"sort"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// Preview is what the next run of a pair would do, computed without changing
// anything (MVP-SPEC §9.7).
type Preview struct {
	Mode          string   `json:"mode"` // full or delta
	CopyCount     int      `json:"copy_count"`
	CopyBytes     int64    `json:"copy_bytes"`     // known sizes only
	UnknownSizes  int      `json:"unknown_sizes"`  // e.g. Google Docs, sized at export
	DeleteCount   int      `json:"delete_count"`   // 0 unless delete_missing is on
	SkipCount     int      `json:"skip_count"`     // already in sync
	SyncedObjects int      `json:"synced_objects"` // objects the pair has synced so far
	Copy          []string `json:"copy"`           // first PreviewLimit keys
	Delete        []string `json:"delete"`
	// Bidirectional pairs: copies and deletes towards the source, and keys
	// changed on both sides (resolved by the conflict policy).
	CopyBack  []string `json:"copy_back,omitempty"`
	DeleteSrc []string `json:"delete_src,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	// DeleteBlocked: a scheduled run would stop at the delete limits and wait
	// for approval (run with allow_deletes).
	DeleteBlocked bool `json:"delete_blocked"`
	// EgressUSDPerGB is the source provider's list price for data leaving it
	// (internet egress, first tier); EstimatedCostUSD = CopyBytes in GB × that.
	EgressUSDPerGB   float64 `json:"egress_usd_per_gb"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
}

// PreviewLimit caps the keys listed per action.
const PreviewLimit = 200

// egress is the list price (USD/GB, first internet tier) for reading out of
// each source. Microsoft 365 and Google Drive do not bill egress.
var egress = map[string]float64{"s3": 0.09, "gs": 0.12, "az": 0.087}

// EgressPerGB returns the source's egress list price for uri.
func EgressPerGB(uri string) float64 {
	scheme, _, ok := strings.Cut(uri, "://")
	if !ok {
		return 0
	}
	return egress[scheme]
}

// PreviewPair plans the pair's next run as a dry run.
func PreviewPair(ctx context.Context, db *pgstate.DB, pairID int64, open Opener, openConn ConnOpener, key KeyFunc) (*Preview, error) {
	cfg, err := db.PairConfig(ctx, pairID)
	if err != nil {
		return nil, err
	}
	src, dst, err := openSides(ctx, cfg, open, openConn, key)
	if err != nil {
		return nil, err
	}
	pair := db.OpenPair(cfg.ID)
	manifest, err := pair.Load(ctx)
	if err != nil {
		return nil, err
	}
	opts := syncer.Options{State: pair, Cursors: pair, Only: cfg.Only, Delete: cfg.Delete, MaxDelete: -1, DryRun: true}
	var res *syncer.Result
	if cfg.Mode == pgstate.ModeBisync {
		opts.Cursors, opts.ConflictPolicy = nil, cfg.ConflictPolicy
		res, err = syncer.RunBidirectional(ctx, src, dst, opts)
	} else {
		res, err = syncer.Run(ctx, src, dst, opts)
	}
	if err != nil {
		return nil, err
	}
	return summarize(res, cfg, len(manifest)), nil
}

func summarize(res *syncer.Result, cfg pgstate.PairConfig, synced int) *Preview {
	p := &Preview{Mode: res.Mode, CopyCount: len(res.Plan.Copy) + len(res.Plan.Conflicts),
		DeleteCount: len(res.Plan.Delete) + len(res.Plan.DeleteSrc),
		SkipCount:   len(res.Plan.Skip), SyncedObjects: synced, Copy: []string{}, Delete: []string{}}
	capped := func(list []string, k string) []string {
		if len(list) < PreviewLimit {
			list = append(list, k)
		}
		return list
	}
	var cost float64
	for _, c := range res.Plan.Copy {
		from := cfg.Src
		if c.Reverse {
			from, p.CopyBack = cfg.Dst, capped(p.CopyBack, c.Object.Path)
		} else {
			p.Copy = capped(p.Copy, c.Object.Path)
		}
		if c.Object.Size >= 0 {
			p.CopyBytes += c.Object.Size
			cost += float64(c.Object.Size) / (1 << 30) * EgressPerGB(from)
		} else {
			p.UnknownSizes++
		}
	}
	for _, c := range res.Plan.Conflicts {
		p.Conflicts = capped(p.Conflicts, c.Key)
	}
	sort.Strings(p.Copy)
	for _, k := range res.Plan.Delete {
		p.Delete = capped(p.Delete, k)
	}
	for _, k := range res.Plan.DeleteSrc {
		p.DeleteSrc = capped(p.DeleteSrc, k)
	}
	n := p.DeleteCount
	p.DeleteBlocked = cfg.MaxDelete >= 0 && n > cfg.MaxDelete ||
		n > syncer.MinDeleteGuard && float64(n)*100 > DeleteGuardPercent*float64(max(synced, 1))
	p.EgressUSDPerGB = EgressPerGB(cfg.Src)
	p.EstimatedCostUSD = cost
	return p
}
