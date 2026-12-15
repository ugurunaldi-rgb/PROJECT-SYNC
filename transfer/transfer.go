// Package transfer runs one-shot copies started from the panel's file
// browser: files and folders dragged from one connection onto a folder of
// another. Content streams from source to destination (ADR-0002: no staging
// copies); progress lives in memory and the moved volume is metered.
package transfer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// Opener opens connection conn at browser path p, returning the adapter and
// the path inside it (connections.Manager.OpenAt).
type Opener func(ctx context.Context, conn, p string) (provider.Provider, string, error)

// Item is one dragged file or folder (a browser path of the source connection).
type Item struct {
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
}

type Request struct {
	SrcConn string `json:"source_connection"`
	Items   []Item `json:"items"`
	DstConn string `json:"destination_connection"`
	DstPath string `json:"destination_path"` // folder to drop into
	Org     int64  `json:"-"`                // tenant that started it (set by the API)
}

// States of a transfer.
const (
	Listing  = "listing"
	Copying  = "copying"
	Done     = "done"
	Partial  = "partial" // finished, some files failed
	Failed   = "failed"
	Canceled = "canceled"
)

// Status is a transfer's progress as the panel shows it.
type Status struct {
	ID        string     `json:"id"`
	Request   Request    `json:"request"`
	By        string     `json:"by,omitempty"`
	State     string     `json:"state"`
	Files     int64      `json:"files"`
	FilesDone int64      `json:"files_done"`
	Skipped   int64      `json:"skipped"` // already identical at the destination
	Bytes     int64      `json:"bytes"`   // known total (-1 sizes excluded)
	BytesDone int64      `json:"bytes_done"`
	Current   string     `json:"current,omitempty"`
	Errors    []string   `json:"errors,omitempty"`
	Started   time.Time  `json:"started"`
	Finished  *time.Time `json:"finished,omitempty"`
}

// Manager runs transfers in this process and remembers the latest ones.
type Manager struct {
	Open    Opener
	Workers int // parallel files per transfer (default 4)
	Keep    int // finished transfers remembered (default 50)
	// Meter records what a finished transfer moved (billing); may be nil.
	Meter func(ctx context.Context, bytes, files int64) error
	Logf  func(format string, args ...any)
	// Finished is called when a transfer ends (live updates); may be nil.
	Finished func(st Status)

	mu   sync.Mutex
	jobs []*job
}

type job struct {
	mu     sync.Mutex
	st     Status
	bytes  atomic.Int64
	cancel context.CancelFunc
}

func (j *job) snapshot() Status {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.st
	s.BytesDone = j.bytes.Load()
	s.Errors = append([]string(nil), j.st.Errors...)
	return s
}

func (j *job) update(f func(*Status)) {
	j.mu.Lock()
	f(&j.st)
	j.mu.Unlock()
}

const maxErrors = 20

func (j *job) fail(key string, err error) {
	j.update(func(s *Status) {
		if len(s.Errors) < maxErrors {
			s.Errors = append(s.Errors, key+": "+err.Error())
		}
	})
}

// ErrBadRequest marks requests the caller must fix.
var ErrBadRequest = errors.New("bad transfer request")

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadRequest, fmt.Sprintf(format, a...))
}

func validate(r Request) error {
	switch {
	case r.SrcConn == "" || r.DstConn == "":
		return bad("source and destination connections are required")
	case len(r.Items) == 0:
		return bad("nothing to transfer")
	case len(r.Items) > 1000:
		return bad("at most 1000 items per transfer")
	}
	dst := strings.Trim(r.DstPath, "/")
	for _, it := range r.Items {
		p := strings.Trim(it.Path, "/")
		if p == "" {
			return bad("cannot transfer a whole connection; open it and select items")
		}
		if r.SrcConn == r.DstConn && (path.Dir(p) == dst || path.Dir(p) == "." && dst == "") {
			return bad("%q is already in this folder", p)
		}
		if r.SrcConn == r.DstConn && it.Dir && (dst == p || strings.HasPrefix(dst+"/", p+"/")) {
			return bad("cannot copy folder %q into itself", p)
		}
	}
	return nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Start validates r, opens the destination and starts the copy in the background.
func (m *Manager) Start(ctx context.Context, r Request, by string) (Status, error) {
	if err := validate(r); err != nil {
		return Status{}, err
	}
	dst, dstRel, err := m.Open(ctx, r.DstConn, r.DstPath)
	if err != nil {
		return Status{}, fmt.Errorf("destination: %w", err)
	}
	run, cancel := context.WithCancel(context.WithoutCancel(ctx))
	j := &job{st: Status{ID: newID(), Request: r, By: by, State: Listing, Started: time.Now().UTC()}, cancel: cancel}
	m.mu.Lock()
	m.jobs = append([]*job{j}, m.jobs...)
	m.trim()
	m.mu.Unlock()
	go m.run(run, j, dst, dstRel)
	return j.snapshot(), nil
}

// trim forgets the oldest finished transfers beyond Keep. Callers hold m.mu.
func (m *Manager) trim() {
	keep := m.Keep
	if keep <= 0 {
		keep = 50
	}
	if len(m.jobs) <= keep {
		return
	}
	out := m.jobs[:0]
	for i, j := range m.jobs {
		if i < keep || j.snapshot().Finished == nil {
			out = append(out, j)
		}
	}
	m.jobs = out
}

// List returns the remembered transfers, newest first.
func (m *Manager) List() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j.snapshot())
	}
	return out
}

// Get returns one transfer.
func (m *Manager) Get(id string) (Status, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.st.ID == id {
			return j.snapshot(), true
		}
	}
	return Status{}, false
}

// Cancel stops a running transfer; files already copied stay.
func (m *Manager) Cancel(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.st.ID == id {
			j.cancel()
			return true
		}
	}
	return false
}

// file is one object to copy.
type file struct {
	src     provider.Provider
	srcKey  string
	dstKey  string
	size    int64
	display string
}

func (m *Manager) run(ctx context.Context, j *job, dst provider.Provider, dstRel string) {
	defer j.cancel()
	files, err := m.plan(ctx, j, dstRel)
	if err == nil {
		j.update(func(s *Status) { s.State = Copying })
		m.copyAll(ctx, j, dst, files)
	}
	st := j.snapshot()
	state := Done
	switch {
	case ctx.Err() != nil:
		state = Canceled
	case err != nil:
		state = Failed
		j.fail("", err)
	case len(st.Errors) > 0 || st.FilesDone+st.Skipped < st.Files:
		state = Partial
	}
	moved := j.bytes.Load()
	if m.Meter != nil && moved > 0 {
		if merr := m.Meter(context.WithoutCancel(ctx), moved, st.FilesDone); merr != nil && m.Logf != nil {
			m.Logf("transfer %s: record usage: %v", st.ID, merr)
		}
	}
	now := time.Now().UTC()
	j.update(func(s *Status) { s.State, s.Finished, s.Current = state, &now, "" })
	if m.Logf != nil {
		m.Logf("transfer %s %s: %d/%d files, %d bytes", st.ID, state, st.FilesDone, st.Files, moved)
	}
	if m.Finished != nil {
		m.Finished(j.snapshot())
	}
}

// plan lists every dragged item into files with their destination keys.
func (m *Manager) plan(ctx context.Context, j *job, dstRel string) ([]file, error) {
	r := j.st.Request
	var files []file
	for _, it := range r.Items {
		src, rel, err := m.Open(ctx, r.SrcConn, it.Path)
		if err != nil {
			return nil, fmt.Errorf("source %s: %w", it.Path, err)
		}
		name := path.Base(strings.Trim(it.Path, "/"))
		target := strings.Trim(path.Join(dstRel, name), "/")
		if !it.Dir {
			o, err := src.Stat(ctx, rel)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", it.Path, err)
			}
			files = append(files, file{src: src, srcKey: rel, dstKey: target, size: o.Size, display: it.Path})
			continue
		}
		prefix := ""
		if rel != "" {
			prefix = rel + "/"
		}
		objs, err := provider.ListAll(ctx, src, prefix)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", it.Path, err)
		}
		for _, o := range objs {
			sub := strings.TrimPrefix(o.Path, prefix)
			if o.IsDir || sub == "" || strings.HasPrefix(sub, ".cloudsync/") {
				continue
			}
			files = append(files, file{src: src, srcKey: o.Path, dstKey: target + "/" + sub, size: o.Size,
				display: strings.Trim(it.Path, "/") + "/" + sub})
		}
	}
	sort.Slice(files, func(a, b int) bool { return files[a].display < files[b].display })
	var total int64
	for _, f := range files {
		if f.size > 0 {
			total += f.size
		}
	}
	j.update(func(s *Status) { s.Files, s.Bytes = int64(len(files)), total })
	return files, nil
}

func (m *Manager) copyAll(ctx context.Context, j *job, dst provider.Provider, files []file) {
	workers := m.Workers
	if workers <= 0 {
		workers = 4
	}
	ch := make(chan file)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range ch {
				j.update(func(s *Status) { s.Current = f.display })
				skipped, err := copyFile(ctx, j, dst, f)
				switch {
				case err != nil && ctx.Err() == nil:
					j.fail(f.display, err)
				case err != nil:
				case skipped:
					j.update(func(s *Status) { s.Skipped++ })
				default:
					j.update(func(s *Status) { s.FilesDone++ })
				}
			}
		}()
	}
	for _, f := range files {
		select {
		case ch <- f:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(ch)
	wg.Wait()
}

// counter adds what is read to the transfer's byte progress.
type counter struct {
	r io.Reader
	n *atomic.Int64
	c int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	c.c += int64(n)
	return n, err
}

// copyFile streams one file. An identical file (same size) at the target is
// skipped; a different one is kept and the copy gets a " (2)" style name.
func copyFile(ctx context.Context, j *job, dst provider.Provider, f file) (skipped bool, err error) {
	key, same, err := freeKey(ctx, dst, f)
	if err != nil || same {
		return same, err
	}
	const attempts = 3
	for a := 1; ; a++ {
		var rc io.ReadCloser
		var o provider.Object
		rc, o, err = f.src.Get(ctx, f.srcKey, nil)
		if err == nil {
			size := f.size
			if o.Size >= 0 && o.Size != size {
				size = o.Size
			}
			c := &counter{r: rc, n: &j.bytes}
			var put provider.Object
			put, err = dst.Put(ctx, key, c, provider.PutMeta{Size: size})
			rc.Close()
			if err == nil && size >= 0 && put.Size >= 0 && put.Size != size {
				err = fmt.Errorf("size mismatch after upload: %d != %d", put.Size, size)
			}
			if err != nil {
				j.bytes.Add(-c.c) // retried or failed: not moved
			}
		}
		if err == nil || a == attempts || ctx.Err() != nil || !errors.Is(err, provider.ErrRetryable) {
			return false, err
		}
		wait := time.Duration(a) * 2 * time.Second
		var rl *provider.RateLimitedError
		if errors.As(err, &rl) && rl.RetryAfter > wait {
			wait = rl.RetryAfter
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
}

// freeKey picks the destination key: f.dstKey if free, "same" if an
// identical-size file is already there, else "name (2).ext", "name (3).ext"...
func freeKey(ctx context.Context, dst provider.Provider, f file) (key string, same bool, err error) {
	dir, base := path.Split(f.dstKey)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 1; n <= 100; n++ {
		key = f.dstKey
		if n > 1 {
			key = fmt.Sprintf("%s%s (%d)%s", dir, stem, n, ext)
		}
		o, err := dst.Stat(ctx, key)
		switch {
		case errors.Is(err, provider.ErrNotFound):
			return key, false, nil
		case err != nil:
			return "", false, err
		case n == 1 && f.size >= 0 && o.Size == f.size:
			return key, true, nil
		}
	}
	return "", false, errors.New("too many copies with this name at the destination")
}

// FreeKey picks where an upload of size bytes to key goes: key if free,
// same=true if a file of that size is already there, else "name (2).ext"...
func FreeKey(ctx context.Context, dst provider.Provider, key string, size int64) (string, bool, error) {
	return freeKey(ctx, dst, file{dstKey: key, size: size})
}
