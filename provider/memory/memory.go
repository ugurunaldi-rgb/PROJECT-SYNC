// Package memory is an in-process Provider used for tests and experiments.
package memory

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const pageSize = 2 // tiny on purpose so tests exercise pagination

type entry struct {
	data    []byte
	modTime time.Time
	etag    string
}

type Store struct {
	mu     sync.Mutex
	objs   map[string]entry
	sorted []string // all keys in order; nil after a change
}

func New() *Store { return &Store{objs: map[string]entry{}} }

func (s *Store) Capabilities() provider.Caps {
	return provider.Caps{Hashes: []provider.HashType{provider.HashMD5}, ConditionalPut: true, ServerSideCopy: true, ReportsModTime: true}
}

func (s *Store) obj(path string, e entry) provider.Object {
	return provider.Object{ID: path, Path: path, Size: int64(len(e.data)), ModTime: e.modTime,
		Hashes: map[provider.HashType]string{provider.HashMD5: e.etag}, ETag: e.etag}
}

func (s *Store) List(_ context.Context, path, cursor string) (provider.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sorted == nil {
		s.sorted = make([]string, 0, len(s.objs))
		for k := range s.objs {
			s.sorted = append(s.sorted, k)
		}
		sort.Strings(s.sorted)
	}
	// The cursor is the last key returned, as with S3's StartAfter, so pages
	// stay correct while the store changes and each page costs O(log n).
	from := path
	if cursor > from {
		from = cursor + "\x00"
	}
	i := sort.SearchStrings(s.sorted, from)
	var page provider.Page
	for ; i < len(s.sorted) && len(page.Objects) < pageSize; i++ {
		k := s.sorted[i]
		if !strings.HasPrefix(k, path) {
			break
		}
		page.Objects = append(page.Objects, s.obj(k, s.objs[k]))
	}
	if n := len(page.Objects); n == pageSize && i < len(s.sorted) && strings.HasPrefix(s.sorted[i], path) {
		page.NextCursor = page.Objects[n-1].Path
	}
	return page, nil
}

func (s *Store) Stat(_ context.Context, path string) (provider.Object, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.objs[path]
	if !ok {
		return provider.Object{}, provider.ErrNotFound
	}
	return s.obj(path, e), nil
}

func (s *Store) Get(_ context.Context, path string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.objs[path]
	if !ok {
		return nil, provider.Object{}, provider.ErrNotFound
	}
	data := e.data
	if rng != nil {
		off := min(rng.Offset, int64(len(data)))
		data = data[off:]
		if rng.Length > 0 && rng.Length < int64(len(data)) {
			data = data[:rng.Length]
		}
	}
	return io.NopCloser(bytes.NewReader(data)), s.obj(path, e), nil
}

func (s *Store) Put(_ context.Context, path string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return provider.Object{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if meta.IfMatch != "" && s.objs[path].etag != meta.IfMatch {
		return provider.Object{}, provider.ErrConflict
	}
	sum := md5.Sum(data)
	e := entry{data: data, modTime: time.Now(), etag: hex.EncodeToString(sum[:])}
	s.objs[path] = e
	s.sorted = nil
	return s.obj(path, e), nil
}

func (s *Store) Delete(_ context.Context, path, ifMatch string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.objs[path]
	if !ok {
		return provider.ErrNotFound
	}
	if ifMatch != "" && e.etag != ifMatch {
		return provider.ErrConflict
	}
	delete(s.objs, path)
	s.sorted = nil
	return nil
}

func (s *Store) Move(_ context.Context, from, to string) (provider.Object, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.objs[from]
	if !ok {
		return provider.Object{}, provider.ErrNotFound
	}
	delete(s.objs, from)
	s.objs[to] = e
	s.sorted = nil
	return s.obj(to, e), nil
}

func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}
