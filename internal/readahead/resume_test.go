package readahead

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
)

// cut hands out at most 4 bytes of each download, then drops it.
type cut struct{ *memory.Store }

func (c cut) Get(ctx context.Context, key string, r *provider.Range) (io.ReadCloser, provider.Object, error) {
	rc, o, err := c.Store.Get(ctx, key, r)
	if err != nil {
		return nil, o, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(io.LimitReader(rc, 4), broken{}), rc}, o, nil
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestResume(t *testing.T) {
	resumeWait = 0
	m := memory.New()
	text := "0123456789abcdefghij"
	if _, err := m.Put(t.Context(), "f", strings.NewReader(text), provider.PutMeta{Size: int64(len(text))}); err != nil {
		t.Fatal(err)
	}
	rc, _, err := Open(t.Context(), cut{m}, "f")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil || string(got) != text {
		t.Fatalf("got %q, %v", got, err)
	}
}

// A very long download may break many times: what counts is that it advances.
func TestResumeAsOftenAsItAdvances(t *testing.T) {
	resumeWait = 0
	m := memory.New()
	text := strings.Repeat("0123456789", 20) // 200 bytes, 4 at a time
	if _, err := m.Put(t.Context(), "f", strings.NewReader(text), provider.PutMeta{Size: int64(len(text))}); err != nil {
		t.Fatal(err)
	}
	rc, _, err := Open(t.Context(), cut{m}, "f")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil || string(got) != text {
		t.Fatalf("got %d bytes, %v", len(got), err)
	}
}

// held refuses to reopen a download for a while, then lets it.
type held struct {
	cut
	opened, refuse int
}

func (h *held) Get(ctx context.Context, key string, r *provider.Range) (io.ReadCloser, provider.Object, error) {
	if h.opened++; h.opened > 1 && h.refuse > 0 {
		h.refuse--
		return nil, provider.Object{}, &provider.RateLimitedError{RetryAfter: time.Millisecond}
	}
	return h.cut.Get(ctx, key, r)
}

// A cloud asking to slow down is not a failed attempt: the download waits.
func TestResumeWaitsWhileToldToSlowDown(t *testing.T) {
	resumeWait = 0
	m := memory.New()
	text := "0123456789abcdefghij"
	if _, err := m.Put(t.Context(), "f", strings.NewReader(text), provider.PutMeta{Size: int64(len(text))}); err != nil {
		t.Fatal(err)
	}
	rc, _, err := Open(t.Context(), &held{cut: cut{m}, refuse: 20}, "f")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil || string(got) != text {
		t.Fatalf("got %d bytes, %v", len(got), err)
	}
}
