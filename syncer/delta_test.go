package syncer_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/graphfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/provider/onedrive"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

type memCursors map[string]string

func (m memCursors) Cursor(_ context.Context, side string) (string, error) { return m[side], nil }
func (m memCursors) SetCursor(_ context.Context, side, tok string) error {
	m[side] = tok
	return nil
}

// countingSrc counts full listings so delta runs can prove they skipped them.
type countingSrc struct {
	*onedrive.Store
	lists int
}

func (c *countingSrc) List(ctx context.Context, p, cur string) (provider.Page, error) {
	if cur == "" {
		c.lists++
	}
	return c.Store.List(ctx, p, cur)
}

func TestDeltaMode(t *testing.T) {
	fake := graphfake.New(t)
	od := onedrive.New(nil, fake.URL, "docs", func(context.Context) (string, error) { return graphfake.Token, nil })
	src := &countingSrc{Store: od}
	dst := memory.New()
	cur := memCursors{}
	opts := syncer.Options{Cursors: cur, Delete: true}
	put(t, od, "a", "1", "d/b", "2")

	res := run(t, src, dst, opts)
	if res.Mode != syncer.ModeFull || len(res.Copied) != 2 || cur["src"] == "" || src.lists != 1 {
		t.Fatalf("first run: mode=%s copied=%v cursor=%q lists=%d", res.Mode, res.Copied, cur["src"], src.lists)
	}

	put(t, od, "a", "1-changed", "c", "3")
	if err := od.Delete(ctx, "d/b", ""); err != nil {
		t.Fatal(err)
	}
	res = run(t, src, dst, opts)
	if res.Mode != syncer.ModeDelta || src.lists != 1 {
		t.Fatalf("second run should be delta without listing: mode=%s lists=%d", res.Mode, src.lists)
	}
	eq(t, res.Copied, []string{"a", "c"})
	eq(t, res.Deleted, []string{"d/b"})
	if got := read(t, dst, "a"); got != "1-changed" {
		t.Fatalf("a = %q", got)
	}

	res = run(t, src, dst, opts)
	if res.Mode != syncer.ModeDelta || len(res.Copied)+len(res.Deleted) != 0 {
		t.Fatalf("idle run: %s %v %v", res.Mode, res.Copied, res.Deleted)
	}

	// An expired token falls back to a full listing and stores a fresh token.
	cur["src"] = od.DriveURL() + "/root/delta?token=gone"
	res = run(t, src, dst, opts)
	if res.Mode != syncer.ModeFull || src.lists != 2 || strings.Contains(cur["src"], "gone") {
		t.Fatalf("reset: mode=%s lists=%d cursor=%q", res.Mode, src.lists, cur["src"])
	}

	// --full forces a reconcile even with a valid token.
	res = run(t, src, dst, syncer.Options{Cursors: cur, Full: true})
	if res.Mode != syncer.ModeFull || len(res.Copied) != 0 {
		t.Fatalf("full: %s %v", res.Mode, res.Copied)
	}
}
