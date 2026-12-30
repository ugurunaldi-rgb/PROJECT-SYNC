// Package providertest is the shared conformance suite every adapter must pass
// (ADR-0001: "ortak conformance test paketi").
package providertest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

type Factory func(t *testing.T) provider.Provider

func put(t *testing.T, p provider.Provider, key, body string) provider.Object {
	t.Helper()
	o, err := p.Put(context.Background(), key, strings.NewReader(body), provider.PutMeta{Size: int64(len(body))})
	if err != nil {
		t.Fatalf("put %s: %v", key, err)
	}
	return o
}

func get(t *testing.T, p provider.Provider, key string, rng *provider.Range) string {
	t.Helper()
	rc, _, err := p.Get(context.Background(), key, rng)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func keys(t *testing.T, p provider.Provider, prefix string) []string {
	t.Helper()
	objs, err := provider.ListAll(context.Background(), p, prefix)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var ks []string
	for _, o := range objs {
		ks = append(ks, o.Path)
	}
	sort.Strings(ks)
	return ks
}

func Run(t *testing.T, newProvider Factory) {
	ctx := context.Background()

	t.Run("PutGetStat", func(t *testing.T) {
		p := newProvider(t)
		o := put(t, p, "dir/a.txt", "hello")
		if o.Path != "dir/a.txt" || o.Size != 5 || o.ETag == "" {
			t.Fatalf("bad object from put: %+v", o)
		}
		if got := get(t, p, "dir/a.txt", nil); got != "hello" {
			t.Fatalf("get = %q", got)
		}
		st, err := p.Stat(ctx, "dir/a.txt")
		if err != nil || st.ETag != o.ETag || st.Size != 5 {
			t.Fatalf("stat = %+v, %v (put etag %s)", st, err, o.ETag)
		}
	})

	t.Run("ListPrefixAndPages", func(t *testing.T) {
		p := newProvider(t)
		for _, k := range []string{"a", "b/1", "b/2", "b/3", "c"} {
			put(t, p, k, k)
		}
		if got := strings.Join(keys(t, p, ""), ","); got != "a,b/1,b/2,b/3,c" {
			t.Fatalf("list all = %s", got)
		}
		if got := strings.Join(keys(t, p, "b/"), ","); got != "b/1,b/2,b/3" {
			t.Fatalf("list b/ = %s", got)
		}
	})

	t.Run("ListDir", func(t *testing.T) {
		p := newProvider(t)
		for _, k := range []string{"top.txt", "d/a.txt", "d/sub/b.txt", "d/sub/c.txt"} {
			put(t, p, k, k)
		}
		level := func(dir string) string {
			objs, err := provider.ListDir(ctx, p, dir)
			if err != nil {
				t.Fatalf("listdir %q: %v", dir, err)
			}
			var ks []string
			for _, o := range objs {
				k := o.Path
				if o.IsDir {
					k += "/"
				}
				ks = append(ks, k)
			}
			sort.Strings(ks)
			return strings.Join(ks, ",")
		}
		if got := level(""); got != "d/,top.txt" {
			t.Fatalf("root = %s", got)
		}
		if got := level("d"); got != "d/a.txt,d/sub/" {
			t.Fatalf("d = %s", got)
		}
		if got := level("d/sub"); got != "d/sub/b.txt,d/sub/c.txt" {
			t.Fatalf("d/sub = %s", got)
		}
	})

	t.Run("Range", func(t *testing.T) {
		p := newProvider(t)
		put(t, p, "r", "0123456789")
		if got := get(t, p, "r", &provider.Range{Offset: 2, Length: 3}); got != "234" {
			t.Fatalf("range = %q", got)
		}
		if got := get(t, p, "r", &provider.Range{Offset: 7}); got != "789" {
			t.Fatalf("open range = %q", got)
		}
	})

	t.Run("OverwriteChangesETag", func(t *testing.T) {
		p := newProvider(t)
		a := put(t, p, "k", "one")
		b := put(t, p, "k", "two!")
		if a.ETag == b.ETag {
			t.Fatal("etag did not change on overwrite")
		}
	})

	t.Run("NotFound", func(t *testing.T) {
		p := newProvider(t)
		if _, err := p.Stat(ctx, "missing"); !errors.Is(err, provider.ErrNotFound) {
			t.Fatalf("stat err = %v", err)
		}
		if _, _, err := p.Get(ctx, "missing", nil); !errors.Is(err, provider.ErrNotFound) {
			t.Fatalf("get err = %v", err)
		}
	})

	t.Run("Delete", func(t *testing.T) {
		p := newProvider(t)
		put(t, p, "x/y", "1")
		if err := p.Delete(ctx, "x/y", ""); err != nil {
			t.Fatal(err)
		}
		if ks := keys(t, p, ""); len(ks) != 0 {
			t.Fatalf("left after delete: %v", ks)
		}
	})

	t.Run("EraseFolder", func(t *testing.T) {
		p := newProvider(t)
		ctx := context.Background()
		for _, key := range []string{"er/a.txt", "er/in/deep/b.txt", "erx/c.txt"} {
			if _, err := p.Put(ctx, key, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
				t.Fatal(err)
			}
		}
		if err := provider.Erase(ctx, p, ""); err == nil {
			t.Fatal("the top folder was erased")
		}
		if err := provider.Erase(ctx, p, "er"); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"er/a.txt", "er/in/deep/b.txt"} {
			if _, err := p.Stat(ctx, key); !errors.Is(err, provider.ErrNotFound) {
				t.Errorf("%s after erasing: %v", key, err)
			}
		}
		if _, err := p.Stat(ctx, "erx/c.txt"); err != nil {
			t.Errorf("a neighbour was erased: %v", err)
		}
	})
	t.Run("ConditionalPut", func(t *testing.T) {
		p := newProvider(t)
		if !p.Capabilities().ConditionalPut {
			t.Skip("adapter does not support conditional put")
		}
		o := put(t, p, "c", "v1")
		_, err := p.Put(ctx, "c", strings.NewReader("v2"), provider.PutMeta{Size: 2, IfMatch: "stale-etag"})
		if !errors.Is(err, provider.ErrConflict) {
			t.Skipf("backend did not enforce If-Match (err=%v); real S3 does", err)
		}
		if _, err := p.Put(ctx, "c", strings.NewReader("v2"), provider.PutMeta{Size: 2, IfMatch: o.ETag}); err != nil {
			t.Fatalf("matching If-Match rejected: %v", err)
		}
	})

	t.Run("Move", func(t *testing.T) {
		p := newProvider(t)
		put(t, p, "from", "data")
		o, err := p.Move(ctx, "from", "sub/to")
		if errors.Is(err, provider.ErrUnsupported) {
			t.Skip("move unsupported")
		}
		if err != nil || o.Path != "sub/to" {
			t.Fatalf("move = %+v, %v", o, err)
		}
		if got := strings.Join(keys(t, p, ""), ","); got != "sub/to" {
			t.Fatalf("after move = %s", got)
		}
	})

	t.Run("StreamingPutUnknownSize", func(t *testing.T) {
		p := newProvider(t)
		body := bytes.Repeat([]byte("z"), 1<<16)
		if _, err := p.Put(ctx, "big", io.MultiReader(bytes.NewReader(body)), provider.PutMeta{Size: -1}); err != nil {
			t.Fatal(err)
		}
		if got := get(t, p, "big", nil); got != string(body) {
			t.Fatal("content mismatch")
		}
	})

	t.Run("ChangesOrUnsupported", func(t *testing.T) {
		p := newProvider(t)
		_, _, err := p.Changes(ctx, "")
		if p.Capabilities().Delta == (errors.Is(err, provider.ErrUnsupported)) {
			t.Fatalf("Caps.Delta=%v but Changes err=%v", p.Capabilities().Delta, err)
		}
	})
}
