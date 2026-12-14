// Package crypt wraps a provider with client-side (end-to-end) encryption
// (MVP-SPEC §6): every object gets a random 256-bit data key, wrapped with the
// customer's key (AES-256-GCM), and its content is sealed in 64 KiB segments
// (AES-256-GCM, STREAM construction: counter and last-segment flag in the
// nonce, so segments cannot be reordered, dropped or truncated). Without the
// customer key the stored objects cannot be read. Encryption is streaming: no
// plaintext or ciphertext is staged (ADR-0002).
//
// Object layout with a local customer key: magic "CSE1" | wrap nonce (12) |
// wrapped data key (48) | stream nonce prefix (7) | segments (each plaintext
// ≤ 64 KiB + 16-byte tag).
//
// With a key held in the customer's KMS (NewWrapped) the platform never sees
// the customer key: each run makes a random master key, has the KMS wrap it
// once, and derives every object's data key from it with HKDF-SHA256 and a
// random salt. Layout: magic "CSE2" | wrapped length (2) | wrapped master key
// (slot of 512) | salt (16) | stream nonce prefix (7) | segments. Reading
// unwraps each distinct master key once.
package crypt

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	magic      = "CSE1"
	keySize    = 32
	prefixSize = 7
	tagSize    = 16
	headerSize = len(magic) + 12 + keySize + tagSize + prefixSize
	segSize    = 64 << 10

	magic2      = "CSE2"
	wrapSlot    = 512
	saltSize    = 16
	headerSize2 = len(magic2) + 2 + wrapSlot + saltSize + prefixSize
)

// Wrapper wraps and unwraps key material with a key the platform cannot read,
// such as an AWS KMS key.
type Wrapper interface {
	Wrap(ctx context.Context, plaintext []byte) ([]byte, error)
	Unwrap(ctx context.Context, wrapped []byte) ([]byte, error)
}

// ErrBadKey means an object could not be opened with the given key (wrong key,
// or the object was tampered with or is not encrypted).
var ErrBadKey = errors.New("crypt: wrong key or damaged object")

// Store encrypts on Put and decrypts on Get; listings report plaintext sizes.
type Store struct {
	inner provider.Provider
	kek   cipher.AEAD // CSE1
	hdr   int

	w       Wrapper // CSE2
	mu      sync.Mutex
	master  []byte // this store's master key and its wrapped form
	wrapped []byte
	cache   map[string][]byte // wrapped -> unwrapped master keys seen on reads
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
	return &Store{inner: inner, kek: kek, hdr: headerSize}, nil
}

// NewWrapped wraps inner with key material protected by w (customer KMS).
func NewWrapped(inner provider.Provider, w Wrapper) *Store {
	return &Store{inner: inner, w: w, hdr: headerSize2, cache: map[string][]byte{}}
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// CipherSize is the stored size of a plaintext of n bytes (-1 stays -1).
func CipherSize(n int64) int64 { return cipherSize(n, headerSize) }

// PlainSize inverts CipherSize; -1 if c cannot be a valid object size.
func PlainSize(c int64) int64 { return plainSize(c, headerSize) }

func cipherSize(n int64, hdr int) int64 {
	if n < 0 {
		return -1
	}
	segs := max((n+segSize-1)/segSize, 1)
	return int64(hdr) + n + segs*tagSize
}

func plainSize(c int64, hdr int) int64 {
	m := c - int64(hdr)
	if m < tagSize {
		return -1
	}
	segs := (m + segSize + tagSize - 1) / (segSize + tagSize)
	return m - segs*tagSize
}

func (s *Store) plain(o provider.Object) provider.Object {
	if !o.IsDir {
		o.Size = plainSize(o.Size, s.hdr)
		o.Hashes = nil // hashes of ciphertext say nothing about the content
	}
	return o
}

func (s *Store) Capabilities() provider.Caps {
	c := s.inner.Capabilities()
	c.Hashes, c.ServerSideCopy = nil, false
	if c.MaxObjectSize > 0 {
		c.MaxObjectSize = plainSize(c.MaxObjectSize, s.hdr)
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
	d, err := s.decrypter(ctx, rc)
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
	e, err := s.encrypter(ctx, r)
	if err != nil {
		return provider.Object{}, err
	}
	meta.Size = cipherSize(meta.Size, s.hdr)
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
func (s *Store) encrypter(ctx context.Context, r io.Reader) (io.Reader, error) {
	if s.w != nil {
		return s.encrypter2(ctx, r)
	}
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

func (s *Store) decrypter(ctx context.Context, rc io.ReadCloser) (io.ReadCloser, error) {
	if s.w != nil {
		return s.decrypter2(ctx, rc)
	}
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

// masterKey returns this store's master key and its wrapped form, asking the
// KMS once.
func (s *Store) masterKey(ctx context.Context) ([]byte, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.master == nil {
		m := make([]byte, keySize)
		if _, err := rand.Read(m); err != nil {
			return nil, nil, err
		}
		w, err := s.w.Wrap(ctx, m)
		if err != nil {
			return nil, nil, fmt.Errorf("crypt: wrap key: %w", err)
		}
		if len(w) == 0 || len(w) > wrapSlot {
			return nil, nil, fmt.Errorf("crypt: wrapped key is %d bytes (max %d)", len(w), wrapSlot)
		}
		s.master, s.wrapped = m, w
		s.cache[string(w)] = m
	}
	return s.master, s.wrapped, nil
}

func deriveKey(master, salt []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, master, salt, "project-sync CSE2 data key", keySize)
}

func (s *Store) encrypter2(ctx context.Context, r io.Reader) (io.Reader, error) {
	master, wrapped, err := s.masterKey(ctx)
	if err != nil {
		return nil, err
	}
	hdr := make([]byte, headerSize2)
	copy(hdr, magic2)
	binary.BigEndian.PutUint16(hdr[4:], uint16(len(wrapped)))
	copy(hdr[6:], wrapped)
	salt := hdr[6+wrapSlot : 6+wrapSlot+saltSize]
	prefix := hdr[headerSize2-prefixSize:]
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err := rand.Read(prefix); err != nil {
		return nil, err
	}
	dek, err := deriveKey(master, salt)
	if err != nil {
		return nil, err
	}
	aead, err := gcm(dek)
	if err != nil {
		return nil, err
	}
	return &sealer{r: r, aead: aead, prefix: append([]byte(nil), prefix...), out: hdr, cur: make([]byte, 0, segSize)}, nil
}

func (s *Store) decrypter2(ctx context.Context, rc io.ReadCloser) (io.ReadCloser, error) {
	hdr := make([]byte, headerSize2)
	if _, err := io.ReadFull(rc, hdr); err != nil || !bytes.Equal(hdr[:4], []byte(magic2)) {
		return nil, ErrBadKey
	}
	n := int(binary.BigEndian.Uint16(hdr[4:]))
	if n == 0 || n > wrapSlot {
		return nil, ErrBadKey
	}
	wrapped := hdr[6 : 6+n]
	s.mu.Lock()
	master := s.cache[string(wrapped)]
	s.mu.Unlock()
	if master == nil {
		m, err := s.w.Unwrap(ctx, wrapped)
		if err != nil {
			return nil, fmt.Errorf("%w: unwrap: %v", ErrBadKey, err)
		}
		if len(m) != keySize {
			return nil, ErrBadKey
		}
		s.mu.Lock()
		if len(s.cache) >= 1024 {
			clear(s.cache)
		}
		s.cache[string(wrapped)] = m
		s.mu.Unlock()
		master = m
	}
	dek, err := deriveKey(master, hdr[6+wrapSlot:6+wrapSlot+saltSize])
	if err != nil {
		return nil, err
	}
	aead, err := gcm(dek)
	if err != nil {
		return nil, err
	}
	return &opener{rc: rc, aead: aead, prefix: append([]byte(nil), hdr[headerSize2-prefixSize:]...),
		buf: make([]byte, 0, segSize+tagSize)}, nil
}

// Key is a customer key: either the key itself (Local, 32 bytes) or a KMS
// key the platform can only ask to wrap and unwrap.
type Key struct {
	Local []byte
	KMS   Wrapper
}

// Open wraps inner with k.
func (k Key) Open(inner provider.Provider) (*Store, error) {
	if k.KMS != nil {
		return NewWrapped(inner, k.KMS), nil
	}
	return New(inner, k.Local)
}
