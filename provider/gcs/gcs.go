// Package gcs is the native adapter for Google Cloud Storage.
package gcs

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/iterator"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const pageSize = 1000

type Store struct {
	bucket *storage.BucketHandle
	prefix string // "" or "dir/"
}

// New wraps an existing client. prefix scopes the store to a "folder" of the bucket.
func New(client *storage.Client, bucket, prefix string) *Store {
	prefix = strings.Trim(prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	return &Store{bucket: client.Bucket(bucket), prefix: prefix}
}

// Open builds a client from Application Default Credentials
// (GOOGLE_APPLICATION_CREDENTIALS, gcloud login, workload identity).
// STORAGE_EMULATOR_HOST is honoured by the client library.
func Open(ctx context.Context, bucket, prefix string) (*Store, error) {
	c, err := storage.NewClient(ctx)
	if err != nil {
		return nil, err
	}
	return New(c, bucket, prefix), nil
}

func (s *Store) Capabilities() provider.Caps {
	return provider.Caps{Hashes: []provider.HashType{provider.HashMD5}, MaxObjectSize: 5 << 40,
		ServerSideCopy: true, ConditionalPut: true, ReportsModTime: true}
}

// The object generation is GCS's change token; it is used as ETag so that
// IfMatch maps onto atomic generation preconditions.
func (s *Store) toObject(a *storage.ObjectAttrs) provider.Object {
	key := strings.TrimPrefix(a.Name, s.prefix)
	o := provider.Object{ID: key, Path: key, Size: a.Size, ModTime: a.Updated,
		ETag: strconv.FormatInt(a.Generation, 10)}
	if len(a.MD5) > 0 { // composite objects have only CRC32C
		o.Hashes = map[provider.HashType]string{provider.HashMD5: hex.EncodeToString(a.MD5)}
	}
	return o
}

func generation(etag string) (int64, error) {
	g, err := strconv.ParseInt(etag, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid etag %q", provider.ErrConflict, etag)
	}
	return g, nil
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, storage.ErrObjectNotExist) || errors.Is(err, storage.ErrBucketNotExist) {
		return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
	}
	var g *googleapi.Error
	if errors.As(err, &g) {
		switch {
		case g.Code == http.StatusNotFound:
			return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
		case g.Code == http.StatusPreconditionFailed || g.Code == http.StatusConflict:
			return fmt.Errorf("%w: %v", provider.ErrConflict, err)
		case g.Code == http.StatusTooManyRequests:
			return &provider.RateLimitedError{RetryAfter: time.Second}
		case g.Code == http.StatusUnauthorized:
			return fmt.Errorf("%w: %v", provider.ErrAuthExpired, err)
		case g.Code >= 500:
			return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
		}
	}
	return err
}

func (s *Store) List(ctx context.Context, path, cursor string) (provider.Page, error) {
	it := s.bucket.Objects(ctx, &storage.Query{Prefix: s.prefix + path})
	var attrs []*storage.ObjectAttrs
	next, err := iterator.NewPager(it, pageSize, cursor).NextPage(&attrs)
	if err != nil {
		return provider.Page{}, mapErr(err)
	}
	page := provider.Page{NextCursor: next}
	for _, a := range attrs {
		if a.Name == s.prefix || strings.HasSuffix(a.Name, "/") { // folder markers
			continue
		}
		page.Objects = append(page.Objects, s.toObject(a))
	}
	return page, nil
}

func (s *Store) Stat(ctx context.Context, path string) (provider.Object, error) {
	a, err := s.bucket.Object(s.prefix + path).Attrs(ctx)
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	return s.toObject(a), nil
}

func (s *Store) Get(ctx context.Context, path string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	var off, n int64 = 0, -1
	if rng != nil {
		off = rng.Offset
		if rng.Length > 0 {
			n = rng.Length
		}
	}
	obj, err := s.Stat(ctx, path)
	if err != nil {
		return nil, provider.Object{}, err
	}
	// Pin the generation so the body matches the returned metadata.
	g, _ := generation(obj.ETag)
	r, err := s.bucket.Object(s.prefix+path).Generation(g).NewRangeReader(ctx, off, n)
	if err != nil {
		return nil, provider.Object{}, mapErr(err)
	}
	return r, obj, nil
}

// Put streams r with a resumable upload; IfMatch becomes a generation precondition.
func (s *Store) Put(ctx context.Context, path string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	h := s.bucket.Object(s.prefix + path)
	if meta.IfMatch != "" {
		g, err := generation(meta.IfMatch)
		if err != nil {
			return provider.Object{}, err
		}
		h = h.If(storage.Conditions{GenerationMatch: g})
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := h.NewWriter(ctx)
	w.ContentType = meta.ContentType
	if _, err := io.Copy(w, r); err != nil {
		cancel() // abort the upload
		_ = w.Close()
		return provider.Object{}, mapErr(err)
	}
	if err := w.Close(); err != nil {
		return provider.Object{}, mapErr(err)
	}
	return s.toObject(w.Attrs()), nil
}

func (s *Store) Delete(ctx context.Context, path, ifMatch string) error {
	h := s.bucket.Object(s.prefix + path)
	if ifMatch != "" {
		g, err := generation(ifMatch)
		if err != nil {
			return err
		}
		h = h.If(storage.Conditions{GenerationMatch: g})
	}
	return mapErr(h.Delete(ctx))
}

// Move is a server-side copy followed by a delete of the copied generation.
func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	src, err := s.Stat(ctx, from)
	if err != nil {
		return provider.Object{}, err
	}
	g, _ := generation(src.ETag)
	a, err := s.bucket.Object(s.prefix + to).CopierFrom(s.bucket.Object(s.prefix + from).Generation(g)).Run(ctx)
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	if err := s.Delete(ctx, from, src.ETag); err != nil {
		return provider.Object{}, err
	}
	return s.toObject(a), nil
}

// Changes: GCS has no pull delta API; Pub/Sub notifications come later.
func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}
