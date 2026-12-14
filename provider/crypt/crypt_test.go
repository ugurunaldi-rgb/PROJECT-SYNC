package crypt_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/crypt"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

func key() []byte { k := make([]byte, 32); _, _ = rand.Read(k); return k }

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		s, err := crypt.New(memory.New(), key())
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}

func TestRoundTripSizesAndKey(t *testing.T) {
	ctx := context.Background()
	inner := memory.New()
	k := key()
	s, _ := crypt.New(inner, k)
	for _, n := range []int{0, 1, 64<<10 - 1, 64 << 10, 64<<10 + 1, 200_000} {
		body := make([]byte, n)
		_, _ = rand.Read(body)
		o, err := s.Put(ctx, "f", bytes.NewReader(body), provider.PutMeta{Size: int64(n)})
		if err != nil || o.Size != int64(n) {
			t.Fatalf("n=%d put %+v %v", n, o, err)
		}
		raw, _ := inner.Stat(ctx, "f")
		if raw.Size != crypt.CipherSize(int64(n)) || crypt.PlainSize(raw.Size) != int64(n) {
			t.Fatalf("n=%d stored %d, want %d", n, raw.Size, crypt.CipherSize(int64(n)))
		}
		rc, _, err := s.Get(ctx, "f", nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || !bytes.Equal(got, body) {
			t.Fatalf("n=%d round trip: %v", n, err)
		}
		// Unknown size streams too.
		if _, err := s.Put(ctx, "g", io.LimitReader(bytes.NewReader(body), int64(n)), provider.PutMeta{Size: -1}); err != nil {
			t.Fatal(err)
		}
	}

	// The stored bytes are not the plaintext, and another key cannot read them.
	_, _ = s.Put(ctx, "secret", bytes.NewReader([]byte("top secret text")), provider.PutMeta{Size: 15})
	rc, _, _ := inner.Get(ctx, "secret", nil)
	raw, _ := io.ReadAll(rc)
	if bytes.Contains(raw, []byte("secret text")) {
		t.Fatal("plaintext stored")
	}
	other, _ := crypt.New(inner, key())
	if _, _, err := other.Get(ctx, "secret", nil); !errors.Is(err, crypt.ErrBadKey) {
		t.Fatalf("wrong key: %v", err)
	}
	// Truncation is detected.
	_, _ = inner.Put(ctx, "cut", bytes.NewReader(raw[:len(raw)-1]), provider.PutMeta{Size: int64(len(raw) - 1)})
	if rc, _, err := s.Get(ctx, "cut", nil); err == nil {
		if _, err := io.ReadAll(rc); !errors.Is(err, crypt.ErrBadKey) {
			t.Fatalf("truncated object read: %v", err)
		}
	}
}

// Syncing into an encrypted destination is incremental like any other.
func TestSyncIntoEncrypted(t *testing.T) {
	ctx := context.Background()
	src := memory.New()
	_, _ = src.Put(ctx, "a", bytes.NewReader([]byte("hello")), provider.PutMeta{Size: 5})
	dst, _ := crypt.New(memory.New(), key())
	if r, err := syncer.Run(ctx, src, dst, syncer.Options{MaxDelete: -1}); err != nil || len(r.Copied) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := syncer.Run(ctx, src, dst, syncer.Options{MaxDelete: -1}); err != nil || len(r.Copied) != 0 {
		t.Fatalf("second run copied %v %v", r.Copied, err)
	}
}
