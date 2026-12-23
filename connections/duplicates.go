package connections

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// File is one file of a connection, as compared by the duplicate finder.
type File struct {
	Connection string `json:"connection"`
	Entry
	Hashes map[provider.HashType]string `json:"-"`
}

// Group is a set of files that hold the same bytes (Sure), or only look like
// it: same name and size, on clouds that report no fingerprint in common.
type Group struct {
	Size  int64  `json:"size"`
	Sure  bool   `json:"sure"`
	Files []File `json:"files"`
}

// Duplicates groups the files that are copies of each other, those taking the
// most room first. Empty files and files of unknown size are left out.
func Duplicates(files []File) []Group {
	up := make([]int, len(files))
	for i := range up {
		up[i] = i
	}
	find := func(i int) int {
		for up[i] != i {
			up[i] = up[up[i]]
			i = up[i]
		}
		return i
	}
	guessed := make([]bool, len(files)) // joined by name only
	byHash, byName := map[string]int{}, map[string][]int{}
	for i, f := range files {
		if f.Size <= 0 {
			continue
		}
		size := strconv.FormatInt(f.Size, 10) + "/"
		for t, h := range f.Hashes {
			if h == "" {
				continue
			}
			k := size + string(t) + "/" + h
			if j, ok := byHash[k]; ok {
				up[find(i)] = find(j)
			} else {
				byHash[k] = i
			}
		}
		k := size + provider.FoldName(f.Name)
		for _, j := range byName[k] {
			if find(i) != find(j) && !comparable(f, files[j]) {
				up[find(i)] = find(j)
				guessed[i] = true
			}
		}
		byName[k] = append(byName[k], i)
	}
	sets := map[int]*Group{}
	for i, f := range files {
		if f.Size <= 0 {
			continue
		}
		g := sets[find(i)]
		if g == nil {
			g = &Group{Size: f.Size, Sure: true}
			sets[find(i)] = g
		}
		g.Files, g.Sure = append(g.Files, f), g.Sure && !guessed[i]
	}
	out := []Group{}
	for _, g := range sets {
		if len(g.Files) > 1 {
			slices.SortFunc(g.Files, byPlace)
			out = append(out, *g)
		}
	}
	slices.SortFunc(out, func(a, b Group) int {
		return cmp.Or(cmp.Compare(b.Size*int64(len(b.Files)-1), a.Size*int64(len(a.Files)-1)), byPlace(a.Files[0], b.Files[0]))
	})
	return out
}

func byPlace(a, b File) int {
	return cmp.Or(cmp.Compare(a.Connection, b.Connection), cmp.Compare(a.Path, b.Path))
}

// comparable reports whether two files carry a fingerprint of the same type.
func comparable(a, b File) bool {
	for t, h := range a.Hashes {
		if h != "" && b.Hashes[t] != "" {
			return true
		}
	}
	return false
}

// Files lists the files of connection name under folder root ("" =
// everything). more is true when there was too much, or too little time, to
// read it all.
func (m *Manager) Files(ctx context.Context, name, root string, limit int) (out []File, more bool, err error) {
	pr, rel, err := m.OpenAt(ctx, name, root)
	if errors.Is(err, ErrNeedFolder) { // S3/Azure/GCS: every bucket
		roots, err := m.roots(ctx, name)
		if err != nil {
			return nil, false, err
		}
		for _, r := range roots {
			if len(out) >= limit || ctx.Err() != nil {
				return out, true, nil
			}
			fs, cut, err := m.Files(ctx, name, r.Path, limit-len(out))
			if err != nil {
				return out, true, err
			}
			out, more = append(out, fs...), more || cut
		}
		return out, more, nil
	}
	if err != nil {
		return nil, false, err
	}
	rel = strings.Trim(rel, "/")
	base := strings.TrimSuffix(strings.TrimSuffix(strings.Trim(root, "/"), rel), "/") // bucket on S3/Azure
	prefix := rel
	if prefix != "" {
		prefix += "/"
	}
	for cursor := ""; ; {
		page, err := pr.List(ctx, prefix, cursor)
		if ctx.Err() != nil {
			return out, true, nil
		}
		if err != nil {
			return out, false, err
		}
		for _, o := range page.Objects {
			if o.IsDir || strings.HasPrefix(o.Path, ".cloudsync") || strings.Contains(o.Path, "/.cloudsync") {
				continue
			}
			if len(out) >= limit {
				return out, true, nil
			}
			p := strings.Trim(base+"/"+o.Path, "/")
			out = append(out, File{Connection: name, Hashes: o.Hashes,
				Entry: Entry{Name: p[strings.LastIndexByte(p, '/')+1:], Path: p, Size: o.Size}})
		}
		if cursor = page.NextCursor; cursor == "" {
			return out, false, nil
		}
	}
}
