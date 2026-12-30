package transfer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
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
