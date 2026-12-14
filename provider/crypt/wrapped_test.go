package crypt_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/crypt"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

// fakeKMS wraps with its own AES key and counts calls, like a KMS would bill.
type fakeKMS struct {
	aead           cipher.AEAD
	wraps, unwraps atomic.Int32
}

func newKMS() *fakeKMS {
	b, _ := aes.NewCipher(key())
	a, _ := cipher.NewGCM(b)
	return &fakeKMS{aead: a}
}

func (k *fakeKMS) Wrap(_ context.Context, p []byte) ([]byte, error) {
	k.wraps.Add(1)
	n := make([]byte, 12)
	_, _ = rand.Read(n)
	out := k.aead.Seal(n, n, p, nil)
	return append(out, make([]byte, 140)...), nil // KMS blobs are ~180 bytes
}

func (k *fakeKMS) Unwrap(_ context.Context, w []byte) ([]byte, error) {
	k.unwraps.Add(1)
	if len(w) < 12+16+140 {
		return nil, errors.New("bad blob")
	}
	w = w[:len(w)-140]
	return k.aead.Open(nil, w[:12], w[12:], nil)
}

func TestWrappedConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider { return crypt.NewWrapped(memory.New(), newKMS()) })
}

func TestWrappedKMSCallsAndIsolation(t *testing.T) {
	ctx := context.Background()
	inner, kms := memory.New(), newKMS()
	w := crypt.NewWrapped(inner, kms)
	bodies := map[string][]byte{}
	for i := range 50 {
		b := make([]byte, 1000+i*3000)
		_, _ = rand.Read(b)
		k := fmt.Sprintf("f%d", i)
		bodies[k] = b
		o, err := w.Put(ctx, k, bytes.NewReader(b), provider.PutMeta{Size: int64(len(b))})
		if err != nil || o.Size != int64(len(b)) {
			t.Fatalf("put %s: %+v %v", k, o, err)
		}
	}
	if kms.wraps.Load() != 1 {
		t.Fatalf("wraps = %d, want 1 per run", kms.wraps.Load())
	}
	r := crypt.NewWrapped(inner, kms) // a later run reads them back
	for k, want := range bodies {
		rc, o, err := r.Get(ctx, k, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if !bytes.Equal(got, want) || o.Size != int64(len(want)) {
			t.Fatalf("%s: content or size differs (%d vs %d)", k, o.Size, len(want))
		}
		raw, _, _ := inner.Get(ctx, k, nil)
		rb, _ := io.ReadAll(raw)
		raw.Close()
		if bytes.Contains(rb, want[:64]) {
			t.Fatalf("%s stored in plaintext", k)
		}
	}
	if kms.unwraps.Load() != 1 {
		t.Fatalf("unwraps = %d, want 1 (cached per master key)", kms.unwraps.Load())
	}
	if _, _, err := crypt.NewWrapped(inner, newKMS()).Get(ctx, "f1", nil); !errors.Is(err, crypt.ErrBadKey) {
		t.Fatalf("other KMS key: %v", err)
	}
	if _, _, err := crypt.NewWrapped(memory.New(), kms).Get(ctx, "missing", nil); err == nil {
		t.Fatal("missing object read")
	}
	local, _ := crypt.New(inner, key())
	if _, _, err := local.Get(ctx, "f1", nil); !errors.Is(err, crypt.ErrBadKey) {
		t.Fatalf("CSE2 object opened as CSE1: %v", err)
	}
}
