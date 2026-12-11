// Package provider defines the storage adapter contract from ADR-0001.
// Every cloud (S3, Azure Blob, GCS, Drive, OneDrive, rclone fallback...)
// implements Provider; the sync engine only talks to this interface.
package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

type HashType string

const (
	HashMD5    HashType = "md5"
	HashSHA256 HashType = "sha256"
	HashSHA1   HashType = "sha1"
	// HashQuickXor is OneDrive's base64 QuickXorHash.
	HashQuickXor HashType = "quickxor"
)

// Caps describes what an adapter supports so the engine can pick a strategy.
type Caps struct {
	Delta          bool       // Changes() is implemented
	Hashes         []HashType // hashes reported in Object.Hashes
	MaxObjectSize  int64      // 0 = unlimited
	ServerSideCopy bool
	ConditionalPut bool // PutMeta.IfMatch is enforced atomically
	ReportsModTime bool
}

type Object struct {
	ID, Path string
	Size     int64
	ModTime  time.Time
	Hashes   map[HashType]string
	ETag     string // opaque change token; compare only with the same provider
	IsDir    bool
}

type Page struct {
	Objects    []Object
	NextCursor string // "" = last page
}

type Range struct{ Offset, Length int64 } // Length <= 0 means "to the end"

type PutMeta struct {
	Size        int64 // -1 if unknown
	ContentType string
	IfMatch     string // only write if current ETag matches ("" = unconditional)
}

type ChangeKind int

const (
	Upsert ChangeKind = iota
	Deleted
	Moved
)

type Change struct {
	Kind    ChangeKind
	Object  Object
	OldPath string
}

type ChangeSet struct {
	Changes []Change
	Reset   bool // token invalid: caller must do a full rescan
}

type Provider interface {
	Capabilities() Caps
	// List returns objects recursively under path ("" = everything), one page at a time.
	List(ctx context.Context, path, cursor string) (Page, error)
	Stat(ctx context.Context, path string) (Object, error)
	Get(ctx context.Context, path string, rng *Range) (io.ReadCloser, Object, error)
	Put(ctx context.Context, path string, r io.Reader, meta PutMeta) (Object, error)
	Delete(ctx context.Context, path string, ifMatch string) error
	Move(ctx context.Context, from, to string) (Object, error)            // ErrUnsupported if not available
	Changes(ctx context.Context, token string) (ChangeSet, string, error) // ErrUnsupported if no delta API
}

// Error classes (ADR-0001 §1). Adapters wrap native errors with these.
var (
	ErrUnsupported = errors.New("unsupported")
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("conflict")
	ErrAuthExpired = errors.New("auth expired")
	ErrRetryable   = errors.New("retryable")
	ErrFatal       = errors.New("fatal")
)

// RateLimitedError tells the engine to back off for RetryAfter.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("rate limited, retry after %s", e.RetryAfter)
}
func (e *RateLimitedError) Is(t error) bool { return t == ErrRetryable }

// ListAll drains every page of List.
func ListAll(ctx context.Context, p Provider, path string) ([]Object, error) {
	var out []Object
	cursor := ""
	for {
		page, err := p.List(ctx, path, cursor)
		if err != nil {
			return nil, err
		}
		out = append(out, page.Objects...)
		if page.NextCursor == "" {
			return out, nil
		}
		cursor = page.NextCursor
	}
}

// SameContent reports whether a and b are provably identical via a shared hash.
func SameContent(a, b Object) bool {
	if a.Size != b.Size {
		return false
	}
	for t, h := range a.Hashes {
		if h != "" && b.Hashes[t] == h {
			return true
		}
	}
	return false
}
