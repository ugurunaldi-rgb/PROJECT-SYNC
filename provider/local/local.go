// Package local exposes a directory as a Provider. Keys use '/' separators.
package local

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const tmpSuffix = ".cloudsync-tmp"

type Store struct{ root string }

func New(root string) (*Store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &Store{root: abs}, nil
}

func (s *Store) Capabilities() provider.Caps {
	// No hashes: hashing every file on each scan is too expensive; size+mtime is the change token.
	return provider.Caps{ConditionalPut: true, ReportsModTime: true}
}

func (s *Store) path(key string) (string, error) {
	p := filepath.Join(s.root, filepath.FromSlash(key))
	if p != s.root && !strings.HasPrefix(p, s.root+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: key escapes root: %q", provider.ErrFatal, key)
	}
	return p, nil
}

func object(key string, fi fs.FileInfo) provider.Object {
	return provider.Object{ID: key, Path: key, Size: fi.Size(), ModTime: fi.ModTime(),
		ETag: strconv.FormatInt(fi.Size(), 10) + "-" + strconv.FormatInt(fi.ModTime().UnixNano(), 10)}
}

func mapErr(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return provider.ErrNotFound
	}
	return err
}

// List walks the whole tree in one page; cursors are unnecessary for local disks.
func (s *Store) List(_ context.Context, prefix, _ string) (provider.Page, error) {
	var page provider.Page
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, tmpSuffix) {
			return err
		}
		rel, _ := filepath.Rel(s.root, p)
		key := filepath.ToSlash(rel)
		if !strings.HasPrefix(key, prefix) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		page.Objects = append(page.Objects, object(key, fi))
		return nil
	})
	return page, err
}

func (s *Store) Stat(_ context.Context, key string) (provider.Object, error) {
	p, err := s.path(key)
	if err != nil {
		return provider.Object{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	return object(key, fi), nil
}

type rangeReader struct {
	io.Reader
	f *os.File
}

func (r rangeReader) Close() error { return r.f.Close() }

func (s *Store) Get(_ context.Context, key string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, provider.Object{}, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, provider.Object{}, mapErr(err)
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, provider.Object{}, err
	}
	var r io.Reader = f
	if rng != nil {
		n := rng.Length
		if n <= 0 {
			n = fi.Size()
		}
		r = io.NewSectionReader(f, rng.Offset, n)
	}
	return rangeReader{r, f}, object(key, fi), nil
}

func (s *Store) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	p, err := s.path(key)
	if err != nil {
		return provider.Object{}, err
	}
	if meta.IfMatch != "" {
		cur, err := s.Stat(ctx, key)
		if err != nil || cur.ETag != meta.IfMatch {
			return provider.Object{}, provider.ErrConflict
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return provider.Object{}, err
	}
	tmp := p + tmpSuffix
	f, err := os.Create(tmp)
	if err != nil {
		return provider.Object{}, err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(tmp)
		return provider.Object{}, err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return provider.Object{}, err
	}
	if err := os.Rename(tmp, p); err != nil { // atomic replace
		return provider.Object{}, err
	}
	return s.Stat(ctx, key)
}

func (s *Store) Delete(ctx context.Context, key, ifMatch string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if ifMatch != "" {
		cur, err := s.Stat(ctx, key)
		if err != nil {
			return err
		}
		if cur.ETag != ifMatch {
			return provider.ErrConflict
		}
	}
	if err := os.Remove(p); err != nil {
		return mapErr(err)
	}
	// prune now-empty parent directories
	for dir := filepath.Dir(p); dir != s.root && strings.HasPrefix(dir, s.root); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			break
		}
	}
	return nil
}

func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	src, err := s.path(from)
	if err != nil {
		return provider.Object{}, err
	}
	dst, err := s.path(to)
	if err != nil {
		return provider.Object{}, err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return provider.Object{}, err
	}
	if err := os.Rename(src, dst); err != nil {
		return provider.Object{}, mapErr(err)
	}
	return s.Stat(ctx, to)
}

func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}

// ListDir lists one folder level (provider.DirLister).
func (s *Store) ListDir(_ context.Context, dir string) ([]provider.Object, error) {
	p, err := s.path(dir)
	if err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		return nil, mapErr(err)
	}
	var out []provider.Object
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), tmpSuffix) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue // removed while listing
		}
		key := strings.TrimPrefix(dir+"/"+e.Name(), "/")
		o := object(key, fi)
		if e.IsDir() {
			o = provider.Object{ID: key, Path: key, IsDir: true, ModTime: fi.ModTime()}
		}
		out = append(out, o)
	}
	return out, nil
}
