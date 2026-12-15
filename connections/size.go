package connections

import (
	"context"
	"errors"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// ErrNoQuota: the connection's provider does not report storage use.
var ErrNoQuota = errors.New("this cloud does not report its storage use")

// Quota returns the storage use of the account behind connection name.
func (m *Manager) Quota(ctx context.Context, name string) (provider.Quota, error) {
	pr, _, err := m.OpenAt(ctx, name, "")
	if errors.Is(err, ErrNeedFolder) {
		return provider.Quota{}, ErrNoQuota
	}
	if err != nil {
		return provider.Quota{}, err
	}
	q, ok := pr.(provider.QuotaReporter)
	if !ok {
		return provider.Quota{}, ErrNoQuota
	}
	return q.Quota(ctx)
}

// FolderSize is the total size of the files under a folder. Complete is
// false when the count stopped at SizeLimit objects or SizeTimeout.
type FolderSize struct {
	Bytes    int64 `json:"bytes"`
	Files    int64 `json:"files"`
	Complete bool  `json:"complete"`
}

// Limits of one folder size count (hover tooltips in the file browser).
var (
	SizeLimit   = 100_000
	SizeTimeout = 20 * time.Second
)

// Size adds up the files under browser path p of connection name.
func (m *Manager) Size(ctx context.Context, name, p string) (FolderSize, error) {
	pr, rel, err := m.OpenAt(ctx, name, p)
	if err != nil {
		return FolderSize{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, SizeTimeout)
	defer cancel()
	prefix := ""
	if rel != "" {
		prefix = rel + "/"
	}
	var out FolderSize
	n := 0
	for cursor := ""; ; {
		page, err := pr.List(ctx, prefix, cursor)
		if err != nil {
			if ctx.Err() != nil && n > 0 {
				return out, nil // timed out: report what was counted
			}
			return FolderSize{}, err
		}
		for _, o := range page.Objects {
			if o.IsDir {
				continue
			}
			n++
			out.Files++
			if o.Size > 0 {
				out.Bytes += o.Size
			}
		}
		if page.NextCursor == "" {
			out.Complete = true
			return out, nil
		}
		if n >= SizeLimit {
			return out, nil
		}
		cursor = page.NextCursor
	}
}
