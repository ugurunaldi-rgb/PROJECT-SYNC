package readahead

import (
	"bytes"
	"errors"
	"io"
	"math/rand"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

func data(n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(1)).Read(b)
	return b
}

// source counts what was read from it and whether it was closed.
type source struct {
	io.Reader
	read   atomic.Int64
	closed atomic.Bool
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p)
	s.read.Add(int64(n))
	return n, err
}
func (s *source) Close() error { s.closed.Store(true); return nil }

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestContentUnchanged(t *testing.T) {
	want := data(5<<20 + 123)
	for name, b := range map[string]*Budget{"room": NewBudget(64 << 20), "no room": NewBudget(0)} {
		r := New(&source{Reader: iotest.HalfReader(bytes.NewReader(want))}, -1, b, nil)
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: %d bytes, err %v", name, len(got), err)
		}
		r.Close()
	}
}

// The next chunk is read while the caller is busy uploading the last one.
func TestReadsWhileCallerIsBusy(t *testing.T) {
	src := &source{Reader: bytes.NewReader(data(100 << 20))}
	b := NewBudget(200 << 20)
	r := New(src, 100<<20, b, nil)
	defer r.Close()
	if _, err := io.ReadFull(r, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "nothing read ahead", func() bool { return src.read.Load() >= Max })
	time.Sleep(20 * time.Millisecond)
	if n := src.read.Load(); n > Max+2*block {
		t.Fatalf("read %d ahead, want at most about %d", n, Max)
	}
}

func TestStaysInBudgetAndGivesItBack(t *testing.T) {
	src := &source{Reader: bytes.NewReader(data(30 << 20))}
	b := NewBudget(3 * block)
	r := New(src, 30<<20, b, nil)
	eventually(t, "budget not used", func() bool { return src.read.Load() >= 4*block })
	time.Sleep(20 * time.Millisecond)
	if n := src.read.Load(); n != 4*block { // its own block and three from the budget
		t.Fatalf("read %d ahead, want %d", n, 4*block)
	}
	if b.Reserve(1) {
		t.Fatal("budget should be used up")
	}
	r.Close()
	if !b.Reserve(3 * block) {
		t.Fatal("budget not given back")
	}
	if !src.closed.Load() {
		t.Fatal("source not closed")
	}
}

func TestErrorComesAfterTheData(t *testing.T) {
	boom := errors.New("boom")
	want := data(2<<20 + 5)
	r := New(&source{Reader: io.MultiReader(bytes.NewReader(want), iotest.ErrReader(boom))}, -1, NewBudget(8<<20), nil)
	defer r.Close()
	got, err := io.ReadAll(r)
	if !errors.Is(err, boom) || !bytes.Equal(got, want) {
		t.Fatalf("%d bytes, err %v", len(got), err)
	}
}

// Close ends a read that hangs: stop is what makes it return (a context's cancel).
func TestCloseStopsAHangingRead(t *testing.T) {
	pr, pw := io.Pipe()
	r := New(pr, -1, NewBudget(8<<20), func() { pw.CloseWithError(io.ErrClosedPipe) })
	done := make(chan struct{})
	go func() { r.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Close hangs")
	}
}

// A big file uploads in double chunks when there is memory for them.
func TestGrow(t *testing.T) {
	defer func(b *Budget) { Shared = b }(Shared)
	Shared = NewBudget(10)
	if n, release := Grow(10, 15); n != 10 {
		t.Fatalf("a file of two chunks got chunks of %d", n)
	} else {
		release()
	}
	n, release := Grow(10, 100)
	if n != 20 {
		t.Fatalf("chunk = %d, want 20", n)
	}
	if n, _ := Grow(10, 100); n != 10 {
		t.Fatalf("chunk = %d without memory for it, want 10", n)
	}
	release()
	if n, _ := Grow(10, -1); n != 10 {
		t.Fatalf("chunk = %d for an unknown size, want 10", n)
	}
	if n, _ := Grow(10, 100); n != 20 {
		t.Fatal("memory not given back")
	}
}
