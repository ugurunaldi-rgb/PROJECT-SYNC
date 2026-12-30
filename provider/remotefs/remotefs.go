// Package remotefs turns a remote file system reached over a session protocol
// (FTP/FTPS, SFTP, WebDAV) into a Provider. Protocol packages implement FS; Store adds
// keys, listing, atomic uploads and pruning on top.
//
// Change token: the server's own (Entry.Tag), else size + modification time.
// Uploads go to "<name>.cloudsync-tmp" and are renamed into place, so a
// reader never sees a half-written file. Content streams straight through
// (ADR-0002): nothing is staged on our side.
package remotefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// TmpSuffix marks uploads in progress; listings hide them.
const TmpSuffix = ".cloudsync-tmp"

// Entry is one file or folder as the server reports it.
type Entry struct {
	Name    string
	Dir     bool
	Size    int64
	ModTime time.Time
	Tag     string // server's own change token (WebDAV ETag), "" = none
}

// FS is the protocol side. Paths are absolute, '/'-separated. Methods return
// an error wrapping provider.ErrNotFound for missing paths.
type FS interface {
	ReadDir(ctx context.Context, dir string) ([]Entry, error)
	Stat(ctx context.Context, p string) (Entry, error)
	// Open reads p from offset to the end.
	Open(ctx context.Context, p string, offset int64) (io.ReadCloser, error)
	// Create writes r to p, replacing it.
	Create(ctx context.Context, p string, r io.Reader) error
	// Rename moves from onto to, replacing an existing file.
	Rename(ctx context.Context, from, to string) error
	Remove(ctx context.Context, p string) error
	RemoveDir(ctx context.Context, p string) error
	Mkdir(ctx context.Context, p string) error // ok if it already exists
}

// SizedCreator is optionally implemented by an FS whose uploads need the
// length up front (size -1 = unknown).
type SizedCreator interface {
	CreateSize(ctx context.Context, p string, r io.Reader, size int64) error
}

// Store is a Provider over FS rooted at an absolute folder.
type Store struct {
	fs   FS
	root string
}

// New roots fs at folder root ("" or "/" = the server's top folder).
func New(fs FS, root string) *Store {
	return &Store{fs: fs, root: path.Clean("/" + strings.Trim(root, "/"))}
}

func (s *Store) Capabilities() provider.Caps {
	return provider.Caps{ReportsModTime: true}
}

func (s *Store) abs(key string) (string, error) {
	key = strings.Trim(key, "/")
	p := path.Join(s.root, key)
	if key != "" && path.Clean(key) != key || strings.HasPrefix(key, "../") || key == ".." {
		return "", fmt.Errorf("%w: invalid key %q", provider.ErrFatal, key)
	}
	if p != s.root && !strings.HasPrefix(p, strings.TrimSuffix(s.root, "/")+"/") {
		return "", fmt.Errorf("%w: key escapes root: %q", provider.ErrFatal, key)
	}
	return p, nil
}

func object(key string, e Entry) provider.Object {
	if e.Dir {
		return provider.Object{ID: key, Path: key, IsDir: true, ModTime: e.ModTime}
	}
	tag := e.Tag
	if tag == "" {
		tag = strconv.FormatInt(e.Size, 10) + "-" + strconv.FormatInt(e.ModTime.UnixNano(), 10)
	}
	return provider.Object{ID: key, Path: key, Size: e.Size, ModTime: e.ModTime, ETag: tag}
}

func join(dir, name string) string { return strings.TrimPrefix(dir+"/"+name, "/") }

// List walks the folder that contains prefix and returns every file whose key
// starts with it, in one page.
func (s *Store) List(ctx context.Context, prefix, _ string) (provider.Page, error) {
	start := ""
	if i := strings.LastIndex(prefix, "/"); i >= 0 {
		start = prefix[:i]
	}
	var page provider.Page
	queue := []string{start}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		ents, err := s.readDir(ctx, dir)
		if err != nil {
			if dir == start && isNotFound(err) {
				return page, nil
			}
			return page, err
		}
		for _, e := range ents {
			key := join(dir, e.Name)
			if e.Dir {
				if strings.HasPrefix(key+"/", prefix) || strings.HasPrefix(prefix, key+"/") {
					queue = append(queue, key)
				}
				continue
			}
			if strings.HasPrefix(key, prefix) {
				page.Objects = append(page.Objects, object(key, e))
			}
		}
	}
	sort.Slice(page.Objects, func(i, j int) bool { return page.Objects[i].Path < page.Objects[j].Path })
	return page, nil
}

func isNotFound(err error) bool { return errors.Is(err, provider.ErrNotFound) }

func (s *Store) readDir(ctx context.Context, dir string) ([]Entry, error) {
	p, err := s.abs(dir)
	if err != nil {
		return nil, err
	}
	ents, err := s.fs.ReadDir(ctx, p)
	if err != nil {
		return nil, err
	}
	out := ents[:0]
	for _, e := range ents {
		if e.Name == "." || e.Name == ".." || e.Name == "" || strings.HasSuffix(e.Name, TmpSuffix) {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// ListDir lists one folder level (provider.DirLister).
func (s *Store) ListDir(ctx context.Context, dir string) ([]provider.Object, error) {
	ents, err := s.readDir(ctx, dir)
	if err != nil {
		return nil, err
	}
	out := make([]provider.Object, 0, len(ents))
	for _, e := range ents {
		out = append(out, object(join(dir, e.Name), e))
	}
	return out, nil
}

func (s *Store) Stat(ctx context.Context, key string) (provider.Object, error) {
	p, err := s.abs(key)
	if err != nil {
		return provider.Object{}, err
	}
	e, err := s.fs.Stat(ctx, p)
	if err != nil {
		return provider.Object{}, err
	}
	if e.Dir {
		return provider.Object{}, provider.ErrNotFound // keys name files
	}
	return object(key, e), nil
}

type limited struct {
	io.Reader
	io.Closer
}

func (s *Store) Get(ctx context.Context, key string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	o, err := s.Stat(ctx, key)
	if err != nil {
		return nil, o, err
	}
	p, _ := s.abs(key)
	var off int64
	if rng != nil {
		off = rng.Offset
	}
	rc, err := s.fs.Open(ctx, p, off)
	if err != nil {
		return nil, o, err
	}
	if rng != nil && rng.Length > 0 {
		return limited{io.LimitReader(rc, rng.Length), rc}, o, nil
	}
	return rc, o, nil
}

func (s *Store) mkdirs(ctx context.Context, dir string) error {
	if dir == "/" || dir == "." {
		return nil
	}
	if e, err := s.fs.Stat(ctx, dir); err == nil && e.Dir {
		return nil
	}
	if err := s.mkdirs(ctx, path.Dir(dir)); err != nil {
		return err
	}
	return s.fs.Mkdir(ctx, dir)
}

func (s *Store) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	p, err := s.abs(key)
	if err != nil {
		return provider.Object{}, err
	}
	if p == s.root {
		return provider.Object{}, fmt.Errorf("%w: empty key", provider.ErrFatal)
	}
	if err := s.mkdirs(ctx, path.Dir(p)); err != nil {
		return provider.Object{}, err
	}
	tmp := p + TmpSuffix
	if sc, ok := s.fs.(SizedCreator); ok {
		err = sc.CreateSize(ctx, tmp, r, meta.Size)
	} else {
		err = s.fs.Create(ctx, tmp, r)
	}
	if err != nil {
		_ = s.fs.Remove(context.WithoutCancel(ctx), tmp)
		return provider.Object{}, err
	}
	if err := s.fs.Rename(ctx, tmp, p); err != nil {
		_ = s.fs.Remove(context.WithoutCancel(ctx), tmp)
		return provider.Object{}, err
	}
	return s.Stat(ctx, key)
}

func (s *Store) Delete(ctx context.Context, key, ifMatch string) error {
	if ifMatch != "" {
		cur, err := s.Stat(ctx, key)
		if err != nil {
			return err
		}
		if cur.ETag != ifMatch {
			return provider.ErrConflict
		}
	}
	p, err := s.abs(key)
	if err != nil {
		return err
	}
	if err := s.fs.Remove(ctx, p); err != nil {
		return err
	}
	s.prune(ctx, path.Dir(p))
	return nil
}

// TreeRemover is optionally implemented by an FS that removes a folder with
// what is in it in one request.
type TreeRemover interface {
	RemoveAll(ctx context.Context, p string) error
}

// EraseFolder removes the folder at key, never the root, and all that is in it.
func (s *Store) EraseFolder(ctx context.Context, key string) error {
	p, err := s.abs(key)
	if err != nil {
		return err
	}
	if p == s.root {
		return fmt.Errorf("%w: the top folder is not removed", provider.ErrFatal)
	}
	e, err := s.fs.Stat(ctx, p)
	if err != nil {
		return err
	}
	if !e.Dir {
		return provider.ErrNotFound
	}
	if t, ok := s.fs.(TreeRemover); ok {
		return t.RemoveAll(ctx, p)
	}
	return s.erase(ctx, p)
}

func (s *Store) erase(ctx context.Context, dir string) error {
	ents, err := s.fs.ReadDir(ctx, dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.Name == "." || e.Name == ".." || strings.Contains(e.Name, "/") {
			continue
		}
		if child := path.Join(dir, e.Name); e.Dir {
			err = s.erase(ctx, child)
		} else {
			err = s.fs.Remove(ctx, child)
		}
		if err != nil {
			return err
		}
	}
	return s.fs.RemoveDir(ctx, dir)
}

// prune removes now-empty parent folders up to the root.
func (s *Store) prune(ctx context.Context, dir string) {
	for dir != s.root && strings.HasPrefix(dir, s.root) && dir != "/" {
		ents, err := s.fs.ReadDir(ctx, dir)
		if err != nil {
			return
		}
		for _, e := range ents {
			if e.Name != "." && e.Name != ".." {
				return
			}
		}
		if s.fs.RemoveDir(ctx, dir) != nil {
			return
		}
		dir = path.Dir(dir)
	}
}

func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	src, err := s.abs(from)
	if err != nil {
		return provider.Object{}, err
	}
	dst, err := s.abs(to)
	if err != nil {
		return provider.Object{}, err
	}
	if err := s.mkdirs(ctx, path.Dir(dst)); err != nil {
		return provider.Object{}, err
	}
	if err := s.fs.Rename(ctx, src, dst); err != nil {
		return provider.Object{}, err
	}
	s.prune(ctx, path.Dir(src))
	return s.Stat(ctx, to)
}

func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}
