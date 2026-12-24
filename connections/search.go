package connections

import (
	"context"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// maxSearchObjects caps how many objects one search reads on clouds that
// cannot search by name themselves.
var maxSearchObjects = 50_000

// Search finds files and folders of connection name, under folder root (""
// = everything), whose name contains query. more is true when the answer may
// be incomplete: limit was reached, ctx ended, or there was too much to read.
func (m *Manager) Search(ctx context.Context, name, root, query string, limit int) (out []Entry, more bool, err error) {
	return m.search(ctx, name, root, query, limit, false)
}

// SearchSimilar is Search for names that are only nearly the words typed. It
// reads the listing: the clouds' own search cannot forgive a mistype.
func (m *Manager) SearchSimilar(ctx context.Context, name, root, query string, limit int) (out []Entry, more bool, err error) {
	return m.search(ctx, name, root, query, limit, true)
}

func (m *Manager) search(ctx context.Context, name, root, query string, limit int, similar bool) (out []Entry, more bool, err error) {
	matches := provider.NameContains
	if similar {
		matches = provider.NameSimilar
	}
	pr, rel, err := m.OpenAt(ctx, name, root)
	if errors.Is(err, ErrNeedFolder) { // S3/Azure/GCS: every bucket
		roots, err := m.roots(ctx, name)
		if err != nil {
			return nil, false, err
		}
		for _, r := range roots {
			if matches(r.Name, query) {
				out = append(out, r)
			}
			if len(out) >= limit || ctx.Err() != nil {
				return out, true, nil
			}
			es, cut, err := m.search(ctx, name, r.Path, query, limit-len(out), similar)
			if err != nil {
				return out, true, err
			}
			out, more = append(out, es...), more || cut
		}
		return out, more, nil
	}
	if err != nil {
		return nil, false, err
	}
	rel = strings.Trim(rel, "/")
	base := strings.TrimSuffix(strings.TrimSuffix(strings.Trim(root, "/"), rel), "/") // bucket on S3/Azure
	add := func(o provider.Object) {
		if strings.HasPrefix(o.Path, ".cloudsync") || strings.Contains(o.Path, "/.cloudsync") {
			return // sync bookkeeping
		}
		e := Entry{Name: path.Base(o.Path), Path: strings.Trim(base+"/"+o.Path, "/"), Dir: o.IsDir, Size: o.Size}
		if !o.ModTime.IsZero() {
			e.Modified = o.ModTime.UTC().Format(time.RFC3339)
		}
		out = append(out, e)
	}
	if s, ok := pr.(provider.Searcher); ok && !similar {
		objs, err := s.Search(ctx, rel, query, limit)
		for _, o := range objs {
			add(o)
		}
		return out, len(objs) >= limit, err
	}
	prefix := rel
	if prefix != "" {
		prefix += "/"
	}
	seen := map[string]bool{} // folders, which listings only show in the files' paths
	cursor := ""
	for read := 0; ; {
		page, err := pr.List(ctx, prefix, cursor)
		if ctx.Err() != nil {
			return out, true, nil
		}
		if err != nil {
			return out, false, err
		}
		for _, o := range page.Objects {
			for i := len(prefix); ; {
				j := strings.IndexByte(o.Path[min(i, len(o.Path)):], '/')
				if j < 0 {
					break
				}
				dir := o.Path[:i+j]
				i += j + 1
				if !seen[dir] {
					seen[dir] = true
					if matches(path.Base(dir), query) {
						add(provider.Object{Path: dir, IsDir: true})
					}
				}
			}
			if !o.IsDir && matches(path.Base(o.Path), query) {
				add(o)
			}
			if len(out) >= limit {
				return out[:limit], true, nil
			}
		}
		if read += len(page.Objects); page.NextCursor == "" {
			return out, false, nil
		}
		if read >= maxSearchObjects {
			return out, true, nil
		}
		cursor = page.NextCursor
	}
}

// Shareable reports whether a connection kind can give links to its files.
// S3 roles are left out: their addresses die with the role's short session.
func Shareable(kind string) bool {
	return kind == OneDriveOAuth || kind == GDriveOAuth || kind == S3Keys
}

// ErrNotShareable: this cloud gives no links through us.
var ErrNotShareable = errors.New("this cloud can't give share links")

// Linker opens connection name for sharing the item at browser path p.
func (m *Manager) Linker(ctx context.Context, name, p string) (provider.Linker, string, error) {
	c, err := m.DB.ConnectionByName(ctx, name)
	if err != nil {
		return nil, "", err
	}
	if !Shareable(c.Kind) {
		return nil, "", ErrNotShareable
	}
	pr, rel, err := m.OpenAt(ctx, name, p)
	if err != nil {
		return nil, "", err
	}
	l, ok := pr.(provider.Linker)
	if !ok {
		return nil, "", ErrNotShareable
	}
	return l, rel, nil
}
