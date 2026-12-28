// Package azblob is the native adapter for Azure Blob Storage (block blobs).
package azblob

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/bloberror"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/service"

	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

type Store struct {
	cc     *container.Client
	prefix string // "" or "dir/"
}

// New wraps an existing container client. prefix scopes the store to a virtual folder.
func New(cc *container.Client, prefix string) *Store {
	prefix = strings.Trim(prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	return &Store{cc: cc, prefix: prefix}
}

// Open connects to a container. Credentials, in order:
// AZURE_STORAGE_CONNECTION_STRING, otherwise DefaultAzureCredential (env, managed
// identity, az login) against endpoint or https://$AZURE_STORAGE_ACCOUNT.blob.core.windows.net.
func Open(containerName, prefix, endpoint string) (*Store, error) {
	if cs := os.Getenv("AZURE_STORAGE_CONNECTION_STRING"); cs != "" {
		return OpenConnString(cs, containerName, prefix)
	}
	if endpoint == "" {
		acct := os.Getenv("AZURE_STORAGE_ACCOUNT")
		if acct == "" {
			return nil, errors.New("azure: set AZURE_STORAGE_CONNECTION_STRING or AZURE_STORAGE_ACCOUNT")
		}
		endpoint = "https://" + acct + ".blob.core.windows.net"
	}
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, err
	}
	cc, err := container.NewClient(strings.TrimRight(endpoint, "/")+"/"+containerName, cred, nil)
	if err != nil {
		return nil, err
	}
	return New(cc, prefix), nil
}

// Option adjusts the client built from a connection string.
type Option func(*azcore.ClientOptions)

// Guarded makes the client dial public addresses only (a customer's connection
// string names the server).
func Guarded() Option {
	return func(o *azcore.ClientOptions) { o.Transport = netguard.HTTPClient() }
}

func clientOptions(opts []Option) (o azcore.ClientOptions) {
	for _, f := range opts {
		f(&o)
	}
	return o
}

// OpenConnString connects with a connection string (account key or SAS).
func OpenConnString(connString, containerName, prefix string, opts ...Option) (*Store, error) {
	cc, err := container.NewClientFromConnectionString(connString, containerName,
		&container.ClientOptions{ClientOptions: clientOptions(opts)})
	if err != nil {
		return nil, errors.New("azure: invalid connection string") // never echo it: it holds the key
	}
	return New(cc, prefix), nil
}

func (s *Store) Capabilities() provider.Caps {
	return provider.Caps{Hashes: []provider.HashType{provider.HashMD5}, MaxObjectSize: 190 << 40,
		ServerSideCopy: true, ConditionalPut: true, ReportsModTime: true}
}

func (s *Store) blob(path string) *blockblob.Client { return s.cc.NewBlockBlobClient(s.prefix + path) }

func toObject(key string, size *int64, etag *azcore.ETag, mod *time.Time, md5sum []byte) provider.Object {
	o := provider.Object{ID: key, Path: key, Size: deref(size)}
	if etag != nil {
		o.ETag = strings.Trim(string(*etag), `"`)
	}
	if mod != nil {
		o.ModTime = *mod
	}
	if len(md5sum) > 0 {
		o.Hashes = map[provider.HashType]string{provider.HashMD5: hex.EncodeToString(md5sum)}
	}
	return o
}

func ifMatch(etag string) *blob.AccessConditions {
	if etag == "" {
		return nil
	}
	e := azcore.ETag(`"` + etag + `"`)
	return &blob.AccessConditions{ModifiedAccessConditions: &blob.ModifiedAccessConditions{IfMatch: &e}}
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case bloberror.HasCode(err, bloberror.BlobNotFound, bloberror.ContainerNotFound, bloberror.CannotVerifyCopySource):
		return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
	case bloberror.HasCode(err, bloberror.ConditionNotMet, bloberror.TargetConditionNotMet, bloberror.SourceConditionNotMet):
		return fmt.Errorf("%w: %v", provider.ErrConflict, err)
	case bloberror.HasCode(err, bloberror.ServerBusy):
		return &provider.RateLimitedError{RetryAfter: time.Second}
	}
	var re *azcore.ResponseError
	if errors.As(err, &re) {
		switch {
		case re.StatusCode == http.StatusNotFound:
			return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
		case re.StatusCode == http.StatusPreconditionFailed:
			return fmt.Errorf("%w: %v", provider.ErrConflict, err)
		case re.StatusCode == http.StatusTooManyRequests:
			return &provider.RateLimitedError{RetryAfter: time.Second}
		case re.StatusCode == http.StatusUnauthorized:
			return fmt.Errorf("%w: %v", provider.ErrAuthExpired, err)
		case re.StatusCode >= 500:
			return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
		}
	}
	return err
}

func (s *Store) List(ctx context.Context, path, cursor string) (provider.Page, error) {
	opts := &container.ListBlobsFlatOptions{Prefix: to.Ptr(s.prefix + path)}
	if cursor != "" {
		opts.Marker = &cursor
	}
	resp, err := s.cc.NewListBlobsFlatPager(opts).NextPage(ctx)
	if err != nil {
		return provider.Page{}, mapErr(err)
	}
	var page provider.Page
	for _, b := range resp.Segment.BlobItems {
		key := strings.TrimPrefix(deref(b.Name), s.prefix)
		if key == "" || strings.HasSuffix(key, "/") || b.Properties == nil { // folder markers
			continue
		}
		p := b.Properties
		page.Objects = append(page.Objects, toObject(key, p.ContentLength, p.ETag, p.LastModified, p.ContentMD5))
	}
	page.NextCursor = deref(resp.NextMarker)
	return page, nil
}

func (s *Store) Stat(ctx context.Context, path string) (provider.Object, error) {
	p, err := s.blob(path).GetProperties(ctx, nil)
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	return toObject(path, p.ContentLength, p.ETag, p.LastModified, p.ContentMD5), nil
}

func (s *Store) Get(ctx context.Context, path string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	opts := &blob.DownloadStreamOptions{}
	if rng != nil {
		opts.Range = blob.HTTPRange{Offset: rng.Offset, Count: max(rng.Length, 0)}
	}
	resp, err := s.blob(path).DownloadStream(ctx, opts)
	if err != nil {
		return nil, provider.Object{}, mapErr(err)
	}
	md5sum := resp.ContentMD5
	if rng != nil {
		md5sum = resp.BlobContentMD5 // ContentMD5 would describe the range only
	}
	o := toObject(path, resp.ContentLength, resp.ETag, resp.LastModified, md5sum)
	if cr := deref(resp.ContentRange); cr != "" { // "bytes 2-4/10" -> full size
		if i := strings.LastIndexByte(cr, '/'); i >= 0 {
			if n, err := strconv.ParseInt(cr[i+1:], 10, 64); err == nil {
				o.Size = n
			}
		}
	}
	return resp.Body, o, nil
}

// Put streams r as staged blocks. Multi-block blobs get no service MD5, so the
// adapter hashes while streaming and stores it, keeping cross-cloud comparisons cheap.
func (s *Store) Put(ctx context.Context, path string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	h := md5.New()
	hdr := blob.HTTPHeaders{}
	if meta.ContentType != "" {
		hdr.BlobContentType = &meta.ContentType
	}
	bc := s.blob(path)
	// A blob has at most 50,000 blocks: with the default 1 MiB a file over
	// about 48 GiB would fail at its end.
	up, err := bc.UploadStream(ctx, io.TeeReader(r, h), &blockblob.UploadStreamOptions{
		BlockSize: max(1<<20, meta.Size/49_000+1), HTTPHeaders: &hdr, AccessConditions: ifMatch(meta.IfMatch)})
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	hdr.BlobContentMD5 = h.Sum(nil)
	cur := strings.Trim(string(deref(up.ETag)), `"`)
	if _, err := bc.SetHTTPHeaders(ctx, hdr, &blob.SetHTTPHeadersOptions{AccessConditions: ifMatch(cur)}); err != nil {
		return provider.Object{}, mapErr(err)
	}
	return s.Stat(ctx, path)
}

func (s *Store) Delete(ctx context.Context, path, etag string) error {
	_, err := s.blob(path).Delete(ctx, &blob.DeleteOptions{AccessConditions: ifMatch(etag)})
	return mapErr(err)
}

// Move is a server-side copy (polled to completion) followed by a conditional delete.
func (s *Store) Move(ctx context.Context, from, dstPath string) (provider.Object, error) {
	src, err := s.Stat(ctx, from)
	if err != nil {
		return provider.Object{}, err
	}
	dst := s.blob(dstPath)
	if _, err := dst.StartCopyFromURL(ctx, s.blob(from).URL(), nil); err != nil {
		return provider.Object{}, mapErr(err)
	}
	for {
		p, err := dst.GetProperties(ctx, nil)
		if err != nil {
			return provider.Object{}, mapErr(err)
		}
		st := blob.CopyStatusType("")
		if p.CopyStatus != nil {
			st = *p.CopyStatus
		}
		if st == "" || st == blob.CopyStatusTypeSuccess {
			break
		}
		if st != blob.CopyStatusTypePending {
			return provider.Object{}, fmt.Errorf("%w: copy %s: %s", provider.ErrRetryable, st, *p.CopyStatusDescription)
		}
		select {
		case <-ctx.Done():
			return provider.Object{}, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	if err := s.Delete(ctx, from, src.ETag); err != nil {
		return provider.Object{}, err
	}
	return s.Stat(ctx, dstPath)
}

// Changes: the change feed (blob inventory / Event Grid) comes later.
func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// Containers lists the containers a connection string can see (file browser root).
func Containers(ctx context.Context, connString string, opts ...Option) ([]string, error) {
	sc, err := service.NewClientFromConnectionString(connString,
		&service.ClientOptions{ClientOptions: clientOptions(opts)})
	if err != nil {
		return nil, errors.New("azure: invalid connection string")
	}
	var out []string
	pager := sc.NewListContainersPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, mapErr(err)
		}
		for _, c := range page.ContainerItems {
			out = append(out, deref(c.Name))
		}
	}
	return out, nil
}
