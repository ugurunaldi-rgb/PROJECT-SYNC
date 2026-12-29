// Package readahead reads a file's next bytes while the bytes before them are
// being uploaded. Clouds take big files in chunks, one after the other; without
// it the download waits during each upload and the upload during each download.
package readahead

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	block = 1 << 20
	// Max is what one file holds at most: one big upload chunk (20 MB).
	Max = 20 * block
)

// Budget caps the memory that makes copies faster but that they can do
// without. All files of the process share it: a file copied alone gets all it
// can use, and with many files, which keep the line busy anyway, some get none.
type Budget struct {
	mu   sync.Mutex
	left int64
}

func NewBudget(bytes int64) *Budget { return &Budget{left: bytes} }

// Shared is the process's budget (CLOUDSYNC_BUFFER_MB).
var Shared = NewBudget(DefaultBudget)

// DefaultBudget fits a 1 GB server that runs serve and worker.
const DefaultBudget = 48 << 20

// Reserve takes n bytes if they are free. Give them back with Release.
func (b *Budget) Reserve(n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.left {
		return false
	}
	b.left -= n
	return true
}

func (b *Budget) Release(n int64) {
	b.mu.Lock()
	b.left += n
	b.mu.Unlock()
}

type chunk struct {
	buf []byte // a whole block
	n   int
	err error // after buf[:n]
}

// Reader is an io.ReadCloser that reads ahead. Read and Close are for one goroutine.
type Reader struct {
	src    io.ReadCloser
	stop   func()
	budget *Budget
	limit  int // blocks

	full chan chunk
	free chan []byte
	quit chan struct{}
	done chan struct{}

	cur chunk
	pos int
}

// New reads src ahead. size is the file's size (-1 = unknown). stop, which may
// be nil, makes a pending read of src return (cancel its context); Close calls it.
func New(src io.ReadCloser, size int64, b *Budget, stop func()) *Reader {
	limit := int64(Max / block)
	if size >= 0 {
		limit = min(limit, size/block+1)
	}
	r := &Reader{src: src, stop: stop, budget: b, limit: int(limit),
		full: make(chan chunk, limit), free: make(chan []byte, limit),
		quit: make(chan struct{}), done: make(chan struct{})}
	go r.fill()
	return r
}

func (r *Reader) fill() {
	defer close(r.done)
	defer close(r.full)
	blocks := 1 // the first one is always allowed: without it nothing moves
	defer func() { r.budget.Release(int64(blocks-1) * block) }()
	buf := make([]byte, block)
	for {
		n, err := io.ReadFull(r.src, buf)
		if err == io.ErrUnexpectedEOF {
			err = io.EOF
		}
		r.full <- chunk{buf, n, err} // has room for every block
		if err != nil {
			return
		}
		select {
		case buf = <-r.free:
			continue
		case <-r.quit:
			return
		default:
		}
		if blocks < r.limit && r.budget.Reserve(block) {
			blocks++
			buf = make([]byte, block)
			continue
		}
		select {
		case buf = <-r.free:
		case <-r.quit:
			return
		}
	}
}

func (r *Reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for r.pos == r.cur.n {
		if r.cur.err != nil {
			return 0, r.cur.err
		}
		if r.cur.buf != nil {
			r.free <- r.cur.buf // has room for every block
		}
		c, ok := <-r.full
		if !ok { // closed
			return 0, io.ErrClosedPipe
		}
		r.cur, r.pos = c, 0
	}
	n := copy(p, r.cur.buf[r.pos:r.cur.n])
	r.pos += n
	return n, nil
}

// Close stops reading ahead, gives the memory back and closes the source.
func (r *Reader) Close() error {
	close(r.quit)
	if r.stop != nil {
		r.stop()
	}
	select {
	case <-r.done:
	case <-time.After(2 * time.Second): // a source that ignores stop: closing it ends the read
	}
	return r.src.Close()
}

// Open gets key from p. A big file is read ahead; a small one has nothing to gain.
func Open(ctx context.Context, p provider.Provider, key string) (io.ReadCloser, provider.Object, error) {
	ctx, cancel := context.WithCancel(ctx)
	rc, o, err := p.Get(ctx, key, nil)
	if err != nil {
		cancel()
		return nil, o, err
	}
	if o.Size > 0 {
		rc = Resume(ctx, p, key, o.ETag, rc, 0, o.Size)
	}
	if o.Size >= 0 && o.Size <= block {
		return plain{rc, cancel}, o, nil
	}
	return New(rc, o.Size, Shared, cancel), o, nil
}

type plain struct {
	io.ReadCloser
	cancel func()
}

func (p plain) Close() error {
	defer p.cancel()
	return p.ReadCloser.Close()
}

// Grow doubles the chunk size of an upload of size bytes when there is memory
// for it: a cloud needs some time to store each chunk, so fewer are faster.
// Call release when the upload ends.
func Grow(chunk, size int64) (n int64, release func()) {
	if size <= 2*chunk || !Shared.Reserve(chunk) {
		return chunk, func() {}
	}
	b := Shared
	return 2 * chunk, func() { b.Release(chunk) }
}
