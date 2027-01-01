package transfer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

type countingGet struct {
	provider.Provider
	read atomic.Int64
}

type countingBody struct {
	io.ReadCloser
	n *atomic.Int64
}

func (b countingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n.Add(int64(n))
	return n, err
}

func (g *countingGet) Get(ctx context.Context, key string, r *provider.Range) (io.ReadCloser, provider.Object, error) {
	rc, o, err := g.Provider.Get(ctx, key, r)
	return countingBody{rc, &g.read}, o, err
}

// stalledPut takes one byte, then uploads nothing until the source was read further.
type stalledPut struct {
	provider.Provider
	src   *countingGet
	ahead atomic.Bool
}

func (s *stalledPut) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	one := make([]byte, 1)
	if _, err := io.ReadFull(r, one); err != nil {
		return provider.Object{}, err
	}
	for range 400 {
		if s.src.read.Load() >= 5<<20 {
			s.ahead.Store(true)
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	return s.Provider.Put(ctx, key, io.MultiReader(bytes.NewReader(one), r), meta)
}

// While one chunk uploads, the next bytes are already being downloaded.
func TestDownloadsDuringUpload(t *testing.T) {
	m, c, _ := setup()
	body := strings.Repeat("0123456789abcdef", 6<<16) // 6 MB
	put(t, c["a"], "x.bin", body)
	src := &countingGet{Provider: c["a"]}
	dst := &stalledPut{Provider: c["b"], src: src}
	c["a"], c["b"] = src, dst
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "x.bin"}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done || st.BytesDone != int64(len(body)) {
		t.Fatalf("status = %+v", st)
	}
	if !dst.ahead.Load() {
		t.Fatal("the source was not read during the upload")
	}
	if read(t, c["b"], "to/x.bin") != body {
		t.Fatal("content changed")
	}
}

// A folder of small files copies more of them at one time than big ones.
func TestManySmallFilesAtOnce(t *testing.T) {
	m, c, _ := setup()
	m.Slots = slots.New(5)
	slow := &slowPut{Provider: c["b"]}
	c["b"] = slow
	for i := range 40 {
		put(t, c["a"], fmt.Sprintf("d/%d.txt", i), "x")
	}
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "d", Dir: true}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.FilesDone != 40 {
		t.Fatalf("status = %+v", st)
	}
	if n := slow.most.Load(); n != 16 {
		t.Fatalf("%d files at one time, want 16", n)
	}
}

// limitedPut refuses the first n uploads with a rate limit.
type limitedPut struct {
	provider.Provider
	left atomic.Int64
}

func (l *limitedPut) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	if l.left.Add(-1) >= 0 {
		return provider.Object{}, &provider.RateLimitedError{RetryAfter: time.Millisecond}
	}
	return l.Provider.Put(ctx, key, r, meta)
}

// Being told to slow down is not a failure: the file waits and is tried again.
func TestWaitsOutRateLimits(t *testing.T) {
	m, c, _ := setup()
	m.speed = 1000
	put(t, c["a"], "x.txt", "x")
	l := &limitedPut{Provider: c["b"]}
	l.left.Store(5)
	c["b"] = l
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "x.txt"}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done {
		t.Fatalf("status = %+v", st)
	}
}

// A cloud that goes on asking to slow down is waited for, not given up on.
func TestWaitsOutALongRateLimit(t *testing.T) {
	m, c, _ := setup()
	m.speed = 1000
	put(t, c["a"], "x.txt", "x")
	l := &limitedPut{Provider: c["b"]}
	l.left.Store(12)
	c["b"] = l
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "x.txt"}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done {
		t.Fatalf("status = %+v", st)
	}
}

// onceLimited refuses one upload and notes when the others came.
type onceLimited struct {
	provider.Provider
	mu      sync.Mutex
	refused time.Time
	early   int
}

func (l *onceLimited) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	l.mu.Lock()
	if l.refused.IsZero() {
		l.refused = time.Now()
		l.mu.Unlock()
		return provider.Object{}, &provider.RateLimitedError{RetryAfter: 300 * time.Millisecond}
	}
	if time.Since(l.refused) < 250*time.Millisecond {
		l.early++
	}
	l.mu.Unlock()
	return l.Provider.Put(ctx, key, r, meta)
}

// When a cloud asks one transfer to slow down, the others writing to it wait too.
func TestTransfersShareARateLimit(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "x.txt", "x")
	put(t, c["a"], "y.txt", "y")
	l := &onceLimited{Provider: c["b"]}
	c["b"] = l
	var ids []string
	for _, p := range []string{"x.txt", "y.txt"} {
		st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: p}}}, "u")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, st.ID)
		time.Sleep(50 * time.Millisecond)
	}
	for _, id := range ids {
		if st := wait(t, m, id); st.State != Done {
			t.Fatalf("status = %+v", st)
		}
	}
	if l.early != 0 {
		t.Fatalf("%d uploads went out while the cloud had asked for a pause", l.early)
	}
}

// crowded takes only so many uploads in a moment, like a cloud under load.
type crowded struct {
	provider.Provider
	mu    sync.Mutex
	since time.Time
	n     int
}

func (l *crowded) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	l.mu.Lock()
	if time.Since(l.since) > 10*time.Millisecond {
		l.since, l.n = time.Now(), 0
	}
	l.n++
	over := l.n > 8
	l.mu.Unlock()
	if over {
		return provider.Object{}, &provider.RateLimitedError{RetryAfter: 10 * time.Millisecond}
	}
	return l.Provider.Put(ctx, key, r, meta)
}

// Three and five transfers into one crowded cloud all arrive whole.
func TestManyTransfersAtOnce(t *testing.T) {
	for _, n := range []int{3, 5} {
		m, c, _ := setup()
		m.Slots = slots.New(5)
		m.speed = 100
		for i := range n {
			for f := range 60 {
				put(t, c["a"], fmt.Sprintf("d%d/%d.txt", i, f), "x")
			}
		}
		c["b"] = &crowded{Provider: c["b"]}
		var ids []string
		for i := range n {
			st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: fmt.Sprintf("d%d", i), Dir: true}}}, "u")
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, st.ID)
		}
		for _, id := range ids {
			if st := wait(t, m, id); st.State != Done || st.FilesDone != 60 {
				t.Fatalf("%d at once: %+v", n, st)
			}
		}
	}
}

// twins holds a second file under the name d/x.bin, as Google Drive can: by
// name only the first is read, the second only by its id.
type twins struct{ provider.Provider }

func (p twins) List(ctx context.Context, path, cursor string) (provider.Page, error) {
	page, err := p.Provider.List(ctx, path, cursor)
	for i := range page.Objects {
		page.Objects[i].ID = "1"
	}
	for _, o := range page.Objects {
		o.ID, o.Size = "2", 6
		page.Objects = append(page.Objects, o)
	}
	return page, err
}

func (p twins) ByID(path, id string) string { return path + "\x00" + id }

func (p twins) Get(ctx context.Context, key string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	name, id, _ := strings.Cut(key, "\x00")
	if id == "2" {
		return io.NopCloser(strings.NewReader("second")), provider.Object{Path: name, Size: 6}, nil
	}
	return p.Provider.Get(ctx, name, rng)
}

func TestTwoFilesOfOneNameBothArrive(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "d/x.bin", "first")
	c["a"] = twins{c["a"]}
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "d", Dir: true}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done || st.FilesDone != 2 {
		t.Fatalf("status = %+v", st)
	}
	if a, b := read(t, c["b"], "to/d/x.bin"), read(t, c["b"], "to/d/x (2).bin"); a != "first" || b != "second" {
		t.Fatalf("got %q and %q", a, b)
	}
}

// busyStat refuses the first questions about what is already there.
type busyStat struct {
	provider.Provider
	n atomic.Int32
}

func (b *busyStat) Stat(ctx context.Context, key string) (provider.Object, error) {
	if b.n.Add(1) <= 5 {
		return provider.Object{}, &provider.RateLimitedError{RetryAfter: 10 * time.Millisecond}
	}
	return b.Provider.Stat(ctx, key)
}

// A cloud may ask to slow down before the upload too, when asked what it has.
func TestWaitsOutARateLimitBeforeTheUpload(t *testing.T) {
	for _, conflict := range []string{"", "skip", "overwrite"} {
		m, c, _ := setup()
		m.speed = 1000 // the pauses, shortened
		put(t, c["a"], "x.txt", "x")
		c["b"] = &busyStat{Provider: c["b"]}
		st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Conflict: conflict, Items: []Item{{Path: "x.txt"}}}, "u")
		if err != nil {
			t.Fatal(err)
		}
		if st = wait(t, m, st.ID); st.State != Done || st.FilesDone != 1 {
			t.Fatalf("%q: %+v", conflict, st)
		}
	}
}

// A long copy of many files can be throttled for longer than a few minutes.
func TestWaitsOutHalfAnHourOfRateLimits(t *testing.T) {
	m, c, _ := setup()
	m.speed = 1000
	put(t, c["a"], "x.txt", "x")
	l := &limitedPut{Provider: c["b"]}
	l.left.Store(40)
	c["b"] = l
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "x.txt"}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done {
		t.Fatalf("status = %+v", st)
	}
}

// cutPut breaks the first uploads the way a cloud that drops the connection does.
type cutPut struct {
	provider.Provider
	left atomic.Int64
}

func (l *cutPut) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	if l.left.Add(-1) >= 0 {
		return provider.Object{}, fmt.Errorf("%w: stream error: CANCEL; received from peer", provider.ErrRetryable)
	}
	return l.Provider.Put(ctx, key, r, meta)
}

// A dropped upload is tried again for minutes before the user sees an error.
func TestKeepsTryingThroughDroppedConnections(t *testing.T) {
	m, c, _ := setup()
	m.speed = 1000
	put(t, c["a"], "x.txt", "x")
	l := &cutPut{Provider: c["b"]}
	l.left.Store(7)
	c["b"] = l
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "x.txt"}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done {
		t.Fatalf("status = %+v", st)
	}
}

// limitedGet refuses the first read with a rate limit.
type limitedGet struct {
	provider.Provider
	left atomic.Int64
}

func (l *limitedGet) Get(ctx context.Context, key string, r *provider.Range) (io.ReadCloser, provider.Object, error) {
	if l.left.Add(-1) >= 0 {
		return nil, provider.Object{}, &provider.RateLimitedError{RetryAfter: time.Millisecond}
	}
	return l.Provider.Get(ctx, key, r)
}

// The cloud read from asked for the pause, not the one written to.
func TestASlowSourceDoesNotHoldTheDestination(t *testing.T) {
	m, c, _ := setup()
	m.speed = 1000
	put(t, c["a"], "x.txt", "x")
	l := &limitedGet{Provider: c["a"]}
	l.left.Store(1)
	c["a"] = l
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "to", Items: []Item{{Path: "x.txt"}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done {
		t.Fatalf("status = %+v", st)
	}
	if _, held := m.cool.Load("b"); held {
		t.Fatal("uploads into b were held back")
	}
}
