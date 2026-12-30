// Package provider defines the storage adapter contract from ADR-0001.
// Every cloud (S3, Azure Blob, GCS, Drive, OneDrive, rclone fallback...)
// implements Provider; the sync engine only talks to this interface.
package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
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

// FolderMaker is a provider with real folders that can make an empty one.
type FolderMaker interface {
	MakeFolder(ctx context.Context, path string) error
}

// FolderRemover is a provider that puts a folder, with what is in it, in the
// recycle bin.
type FolderRemover interface {
	RemoveFolder(ctx context.Context, path string) error
}

// FolderEraser removes a folder with what is in it where there is no
// FolderRemover: it may be for good.
type FolderEraser interface {
	EraseFolder(ctx context.Context, path string) error
}

// Erase removes the folder at path, never the top one, with every file in it.
func Erase(ctx context.Context, p Provider, path string) error {
	if e, ok := p.(FolderEraser); ok {
		return e.EraseFolder(ctx, path)
	}
	dir := strings.Trim(path, "/")
	if dir == "" {
		return fmt.Errorf("%w: the top folder is not removed", ErrFatal)
	}
	for cursor := ""; ; {
		page, err := p.List(ctx, dir+"/", cursor)
		if err != nil {
			return err
		}
		for _, o := range page.Objects {
			if err := p.Delete(ctx, o.Path, ""); err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	_ = p.Delete(ctx, dir+"/", "") // the marker an object store keeps for an empty folder
	return nil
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

// DirLister is optionally implemented by adapters that can list one folder
// level natively (file browsers). Paths are folder paths without a trailing
// slash ("" = root); entries carry IsDir for sub-folders.
type DirLister interface {
	ListDir(ctx context.Context, dir string) ([]Object, error)
}

// ListDir returns the direct children of dir: files, and sub-folders with
// IsDir set (Size 0 unless the adapter reports a folder size). Adapters
// without DirLister are listed recursively and folded into one level.
func ListDir(ctx context.Context, p Provider, dir string) ([]Object, error) {
	dir = strings.Trim(dir, "/")
	if dl, ok := p.(DirLister); ok {
		return dl.ListDir(ctx, dir)
	}
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	all, err := ListAll(ctx, p, prefix)
	if err != nil {
		return nil, err
	}
	var out []Object
	seen := map[string]int{}
	for _, o := range all {
		rest, ok := strings.CutPrefix(o.Path, prefix)
		if !ok || rest == "" {
			continue
		}
		name, _, sub := strings.Cut(rest, "/")
		if !sub {
			out = append(out, o)
			continue
		}
		if i, ok := seen[name]; ok {
			out[i].Size += o.Size
			if o.ModTime.After(out[i].ModTime) {
				out[i].ModTime = o.ModTime
			}
			continue
		}
		seen[name] = len(out)
		out = append(out, Object{Path: prefix + name, IsDir: true, Size: o.Size, ModTime: o.ModTime})
	}
	return out, nil
}

// Space is an account's storage quota in bytes. Total is 0 when the provider
// reports no limit.
type Space struct {
	Used  int64 `json:"used"`
	Total int64 `json:"total"`
	// What Used is made of, as far as the cloud tells: files, what lies in the
	// recycle bin (Google, OneDrive, Yandex), and what other apps keep (Gmail
	// and Photos).
	Files int64 `json:"files,omitempty"`
	Trash int64 `json:"trash,omitempty"`
	Other int64 `json:"other,omitempty"`
}

// DirSizer is optionally implemented by adapters that can add up all the
// folders under dir at once; the keys are the names of dir's folders.
type DirSizer interface {
	DirSizes(ctx context.Context, dir string) (map[string]int64, error)
}

// SpaceReporter is optionally implemented by adapters that can report the
// account's used and total storage (OneDrive, Google Drive, Dropbox, Box).
type SpaceReporter interface {
	Space(ctx context.Context) (Space, error)
}

// CheckRange fails a read that asked for a part and was answered with the
// whole file: its first bytes must not pass for that part.
func CheckRange(resp *http.Response, rng *Range) error {
	if rng == nil || rng.Offset <= 0 || resp.StatusCode != http.StatusOK {
		return nil
	}
	resp.Body.Close()
	return errors.New("the cloud sent the whole file instead of the part asked for")
}
