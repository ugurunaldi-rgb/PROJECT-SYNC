// Package crypt wraps a provider with client-side (end-to-end) encryption
// (MVP-SPEC §6): every object gets a random 256-bit data key, wrapped with the
// customer's key (AES-256-GCM), and its content is sealed in 64 KiB segments
// (AES-256-GCM, STREAM construction: counter and last-segment flag in the
// nonce, so segments cannot be reordered, dropped or truncated). Without the
// customer key the stored objects cannot be read. Encryption is streaming: no
// plaintext or ciphertext is staged (ADR-0002).
//
// Object layout: magic "CSE1" | wrap nonce (12) | wrapped data key (48) |
// stream nonce prefix (7) | segments (each plaintext ≤ 64 KiB + 16-byte tag).
package crypt

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	magic      = "CSE1"
	keySize    = 32
	prefixSize = 7
	tagSize    = 16
	headerSize = len(magic) + 12 + keySize + tagSize + prefixSize
	segSize    = 64 << 10
)

// ErrBadKey means an object could not be opened with the given key (wrong key,
// or the object was tampered with or is not encrypted).
var ErrBadKey = errors.New("crypt: wrong key or damaged object")

// Store encrypts on Put and decrypts on Get; listings report plaintext sizes.
type Store struct {
	inner provider.Provider
	kek   cipher.AEAD
}

// New wraps inner with the customer key (32 bytes).
func New(inner provider.Provider, key []byte) (*Store, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("crypt: key must be %d bytes, got %d", keySize, len(key))
	}
	kek, err := gcm(key)
	if err != nil {
		return nil, err
	}
	return &Store{inner: inner, kek: kek}, nil
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// CipherSize is the stored size of a plaintext of n bytes (-1 stays -1).
func CipherSize(n int64) int64 {
	if n < 0 {
		return -1
	}
	segs := max((n+segSize-1)/segSize, 1)
	return int64(headerSize) + n + segs*tagSize
}

// PlainSize inverts CipherSize; -1 if c cannot be a valid object size.
func PlainSize(c int64) int64 {
	m := c - int64(headerSize)
	if m < tagSize {
		return -1
	}
	segs := (m + segSize + tagSize - 1) / (segSize + tagSize)
	return m - segs*tagSize
}

func (s *Store) plain(o provider.Object) provider.Object {
	if !o.IsDir {
		o.Size = PlainSize(o.Size)
		o.Hashes = nil // hashes of ciphertext say nothing about the content
	}
	return o
}

func (s *Store) Capabilities() provider.Caps {
	c := s.inner.Capabilities()
	c.Hashes, c.ServerSideCopy = nil, false
	if c.MaxObjectSize > 0 {
		c.MaxObjectSize = PlainSize(c.MaxObjectSize)
	}
	return c
}

func (s *Store) List(ctx context.Context, p, cursor string) (provider.Page, error) {
	page, err := s.inner.List(ctx, p, cursor)
	for i := range page.Objects {
		page.Objects[i] = s.plain(page.Objects[i])
	}
	return page, err
}

func (s *Store) Stat(ctx context.Context, p string) (provider.Object, error) {
	o, err := s.inner.Stat(ctx, p)
	return s.plain(o), err
}

func (s *Store) Get(ctx context.Context, p string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	rc, o, err := s.inner.Get(ctx, p, nil)
	if err != nil {
		return nil, o, err
	}
	d, err := s.decrypter(rc)
	if err != nil {
		rc.Close()
		return nil, provider.Object{}, fmt.Errorf("%s: %w", p, err)
	}
	if rng != nil { // decrypt from the start (segments are authenticated in order), skip to the range
		if _, err := io.CopyN(io.Discard, d, rng.Offset); err != nil && err != io.EOF {
			d.Close()
			return nil, provider.Object{}, err
		}
		if rng.Length > 0 {
			return struct {
				io.Reader
				io.Closer
			}{io.LimitReader(d, rng.Length), d}, s.plain(o), nil
		}
	}
	return d, s.plain(o), nil
}

func (s *Store) Put(ctx context.Context, p string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	e, err := s.encrypter(r)
	if err != nil {
		return provider.Object{}, err
	}
	meta.Size = CipherSize(meta.Size)
	meta.ContentType = "application/octet-stream"
	o, err := s.inner.Put(ctx, p, e, meta)
	return s.plain(o), err
}

func (s *Store) Delete(ctx context.Context, p, ifMatch string) error {
	return s.inner.Delete(ctx, p, ifMatch)
}

func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	o, err := s.inner.Move(ctx, from, to)
	return s.plain(o), err
}

func (s *Store) Changes(ctx context.Context, token string) (provider.ChangeSet, string, error) {
	cs, next, err := s.inner.Changes(ctx, token)
	for i := range cs.Changes {
		cs.Changes[i].Object = s.plain(cs.Changes[i].Object)
	}
	return cs, next, err
}

// encrypter returns a reader of the sealed object for plaintext r.
func (s *Store) encrypter(r io.Reader) (io.Reader, error) {
	dek := make([]byte, keySize)
	hdr := make([]byte, 0, headerSize)
	wrapNonce := make([]byte, 12)
	prefix := make([]byte, prefixSize)
	for _, b := range [][]byte{dek, wrapNonce, prefix} {
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
	}
	hdr = append(hdr, magic...)
	hdr = append(hdr, wrapNonce...)
	hdr = s.kek.Seal(hdr, wrapNonce, dek, []byte(magic))
	hdr = append(hdr, prefix...)
	aead, err := gcm(dek)
	if err != nil {
		return nil, err
	}
	return &sealer{r: r, aead: aead, prefix: prefix, out: hdr, cur: make([]byte, 0, segSize)}, nil
}

func nonce(prefix []byte, ctr uint32, last bool) []byte {
	n := make([]byte, 12)
	copy(n, prefix)
	binary.BigEndian.PutUint32(n[prefixSize:], ctr)
	if last {
		n[11] = 1
	}
	return n
}

type sealer struct {
	r      io.Reader
	aead   cipher.AEAD
	prefix []byte
	ctr    uint32
	out    []byte // sealed bytes not yet returned
	cur    []byte // next plaintext segment, read ahead to know if it is the last
	primed bool
	done   bool
	err    error
}

func (s *sealer) Read(p []byte) (int, error) {
	for len(s.out) == 0 {
		if s.done {
			return 0, io.EOF
		}
		if s.err != nil && s.err != io.EOF {
			return 0, s.err
		}
		if !s.primed {
			s.cur, s.err = readSeg(s.r, s.cur[:0])
			s.primed = true
			if s.err != nil && s.err != io.EOF {
				return 0, s.err
			}
		}
		var next []byte
		last := s.err == io.EOF
		if !last {
			next, s.err = readSeg(s.r, make([]byte, 0, segSize))
			if s.err != nil && s.err != io.EOF {
				return 0, s.err
			}
			last = s.err == io.EOF && len(next) == 0
		}
		s.out = s.aead.Seal(s.out[:0], nonce(s.prefix, s.ctr, last), s.cur, nil)
		s.ctr++
		s.cur = next
		s.done = last
	}
	n := copy(p, s.out)
	s.out = s.out[n:]
	return n, nil
}

// readSeg fills buf up to segSize; io.EOF means the input ended (buf may hold data).
func readSeg(r io.Reader, buf []byte) ([]byte, error) {
	n, err := io.ReadFull(r, buf[:segSize])
	buf = buf[:n]
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		return buf, io.EOF
	}
	return buf, err
}

func (s *Store) decrypter(rc io.ReadCloser) (io.ReadCloser, error) {
	hdr := make([]byte, headerSize)
	if _, err := io.ReadFull(rc, hdr); err != nil || !bytes.Equal(hdr[:4], []byte(magic)) {
		return nil, ErrBadKey
	}
	wrapNonce := hdr[4:16]
	dek, err := s.kek.Open(nil, wrapNonce, hdr[16:16+keySize+tagSize], []byte(magic))
	if err != nil {
		return nil, ErrBadKey
	}
	aead, err := gcm(dek)
	if err != nil {
		return nil, err
	}
	return &opener{rc: rc, aead: aead, prefix: append([]byte(nil), hdr[headerSize-prefixSize:]...),
		buf: make([]byte, 0, segSize+tagSize)}, nil
}

type opener struct {
	rc     io.ReadCloser
	aead   cipher.AEAD
	prefix []byte
	ctr    uint32
	buf    []byte // next sealed segment, read ahead
	primed bool
	out    []byte
	done   bool
}

func (o *opener) Read(p []byte) (int, error) {
	for len(o.out) == 0 {
		if o.done {
			return 0, io.EOF
		}
		if !o.primed {
			var err error
			if o.buf, err = readFull(o.rc, o.buf[:0]); err != nil && err != io.EOF {
				return 0, err
			}
			o.primed = true
		}
		next, err := readFull(o.rc, make([]byte, 0, segSize+tagSize))
		if err != nil && err != io.EOF {
			return 0, err
		}
		last := len(next) == 0
		pt, oerr := o.aead.Open(o.buf[:0], nonce(o.prefix, o.ctr, last), o.buf, nil)
		if oerr != nil {
			return 0, ErrBadKey
		}
		o.ctr++
		o.out, o.buf, o.done = pt, next, last
	}
	n := copy(p, o.out)
	o.out = o.out[n:]
	return n, nil
}

func readFull(r io.Reader, buf []byte) ([]byte, error) {
	n, err := io.ReadFull(r, buf[:cap(buf)])
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	return buf[:n], err
}

func (o *opener) Close() error { return o.rc.Close() }
