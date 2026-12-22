// Package s3 is the native adapter for Amazon S3 and S3-compatible stores
// (Cloudflare R2, Backblaze B2, Wasabi, MinIO...).
package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	tmtypes "github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"

	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// partSize is what the transfer manager uses by default.
const partSize = 8 << 20

type Store struct {
	client *s3.Client
	tm     *transfermanager.Client
	bucket string
	prefix string // "" or "dir/"

	// Server-side encryption of new objects (MVP-SPEC §6): "" (bucket
	// default), "AES256" (SSE-S3) or "aws:kms" (SSE-KMS, optional KMSKeyID).
	SSE      string
	KMSKeyID string

	compat   bool  // S3-compatible service, not AWS
	maxParts int64 // multipart limit when below AWS's 10,000 (0 = AWS's)
}

// ApplyQuery sets options from a URI query: ?sse=AES256 or ?sse=aws:kms&kms_key=ARN.
func (s *Store) ApplyQuery(q url.Values) error {
	for k := range q {
		if k != "sse" && k != "kms_key" {
			return fmt.Errorf("s3: unknown option %q (use sse, kms_key)", k)
		}
	}
	switch sse := q.Get("sse"); sse {
	case "", "AES256", "aws:kms":
		s.SSE = sse
	default:
		return fmt.Errorf("s3: sse must be AES256 or aws:kms, got %q", sse)
	}
	if s.KMSKeyID = q.Get("kms_key"); s.KMSKeyID != "" && s.SSE != "aws:kms" {
		return errors.New("s3: kms_key needs sse=aws:kms")
	}
	return nil
}

// singlePut is the largest body the transfer manager sends in one request.
const singlePut = 16 << 20

// trusted drops MD5s taken from ETags that may not be one: under SSE-KMS, and
// on S3-compatible services for objects big enough to be multipart uploads
// (some give those an ETag without the "-N" mark).
func (s *Store) trusted(o provider.Object) provider.Object {
	if s.SSE == "aws:kms" || s.compat && o.Size > singlePut {
		o.Hashes = nil
	}
	return o
}

// New wraps an existing client. prefix scopes the store to a "folder" of the bucket.
func New(client *s3.Client, bucket, prefix string) *Store {
	prefix = strings.Trim(prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	tm := transfermanager.New(client, func(o *transfermanager.Options) {
		o.RequestChecksumCalculation = client.Options().RequestChecksumCalculation
		o.MultipartUploadThreshold = singlePut
		o.PartSizeBytes = partSize
		// Parts wait in memory: one at a time per file (Put adds one when there is room).
		o.Concurrency = 1
	})
	return &Store{client: client, tm: tm, bucket: bucket, prefix: prefix}
}

// Open builds a client from the default AWS credential chain. endpoint may be ""
// (AWS) or the URL of an S3-compatible service, which then uses path-style
// addressing (except Alibaba, which refuses it).
func Open(ctx context.Context, bucket, prefix, endpoint string) (*Store, error) {
	return open(ctx, bucket, prefix, endpoint)
}

// OpenStatic uses an access key instead of the default chain (stored connections).
// region "" keeps the environment's region.
func OpenStatic(ctx context.Context, bucket, prefix, endpoint, region, keyID, secret string,
	opts ...func(*config.LoadOptions) error) (*Store, error) {
	opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(keyID, secret, "")))
	if region != "" {
		opts = append(opts, config.WithRegion(region))
	}
	return open(ctx, bucket, prefix, endpoint, opts...)
}

// OpenRole assumes roleARN (with the customer's external ID) from base
// credentials: the given access key, or the platform's default chain when
// keyID is "". Temporary credentials are refreshed automatically.
func OpenRole(ctx context.Context, bucket, prefix, endpoint, region, roleARN, externalID, keyID, secret string) (*Store, error) {
	var opts []func(*config.LoadOptions) error
	if keyID != "" {
		opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(keyID, secret, "")))
	}
	if region != "" {
		opts = append(opts, config.WithRegion(region))
	}
	base, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}
	role := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(base), roleARN, func(o *stscreds.AssumeRoleOptions) {
		if externalID != "" {
			o.ExternalID = aws.String(externalID)
		}
		o.RoleSessionName = "project-sync"
	})
	return open(ctx, bucket, prefix, endpoint, append(opts, config.WithCredentialsProvider(aws.NewCredentialsCache(role)))...)
}

func open(ctx context.Context, bucket, prefix, endpoint string, opts ...func(*config.LoadOptions) error) (*Store, error) {
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
			o.UsePathStyle = !virtualHostOnly(endpoint)
			// Newer AWS checksum headers are not understood everywhere.
			o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
			o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
			if o.Region == "" {
				o.Region = "us-east-1"
			}
		}
	})
	st := New(client, bucket, prefix)
	st.compat = endpoint != ""
	if strings.HasSuffix(strings.TrimRight(endpoint, "/"), ".scw.cloud") { // Scaleway
		st.maxParts = 1000
	}
	return st, nil
}

// virtualHostOnly: services that only accept https://BUCKET.endpoint/key.
func virtualHostOnly(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return err == nil && strings.HasSuffix(u.Hostname(), ".aliyuncs.com")
}

// Guarded makes the client dial public addresses only (customer-supplied endpoints).
func Guarded() func(*config.LoadOptions) error {
	return config.WithHTTPClient(awshttp.NewBuildableClient().
		WithDialerOptions(func(d *net.Dialer) { d.Control = netguard.Control(false) }).
		WithTransportOptions(func(t *http.Transport) { t.Proxy = nil })) // the guard must see the real address
}

func (s *Store) Capabilities() provider.Caps {
	return provider.Caps{Hashes: []provider.HashType{provider.HashMD5}, MaxObjectSize: 5 << 40,
		ServerSideCopy: true, ConditionalPut: true, ReportsModTime: true}
}

func toObject(key string, size int64, etag *string, mod *time.Time) provider.Object {
	tag := strings.Trim(aws.ToString(etag), `"`)
	o := provider.Object{ID: key, Path: key, Size: size, ETag: tag, ModTime: aws.ToTime(mod)}
	if tag != "" && !strings.Contains(tag, "-") { // multipart ETags are not MD5s
		o.Hashes = map[provider.HashType]string{provider.HashMD5: tag}
	}
	return o
}

// Denied reports whether the service accepted the key but refused the action.
func Denied(err error) bool {
	var api smithy.APIError
	return errors.As(err, &api) && (api.ErrorCode() == "AccessDenied" || api.ErrorCode() == "Forbidden")
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	var api smithy.APIError
	if errors.As(err, &api) {
		switch api.ErrorCode() {
		case "NoSuchKey", "NotFound", "NoSuchBucket":
			return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
		case "PreconditionFailed", "ConditionalRequestConflict":
			return fmt.Errorf("%w: %v", provider.ErrConflict, err)
		case "SlowDown", "TooManyRequests", "RequestLimitExceeded":
			return &provider.RateLimitedError{RetryAfter: time.Second}
		case "ExpiredToken", "TokenRefreshRequired", "InvalidAccessKeyId", "SignatureDoesNotMatch", "InvalidSecurity":
			return fmt.Errorf("%w: %v", provider.ErrAuthExpired, err)
		case "InternalError", "ServiceUnavailable", "RequestTimeout":
			return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
		}
	}
	return err
}

func (s *Store) List(ctx context.Context, path, cursor string) (provider.Page, error) {
	in := &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: aws.String(s.prefix + path)}
	if cursor != "" {
		in.ContinuationToken = &cursor
	}
	out, err := s.client.ListObjectsV2(ctx, in)
	if err != nil {
		return provider.Page{}, mapErr(err)
	}
	var page provider.Page
	for _, o := range out.Contents {
		key := strings.TrimPrefix(aws.ToString(o.Key), s.prefix)
		if key == "" || strings.HasSuffix(key, "/") { // folder markers
			continue
		}
		page.Objects = append(page.Objects, s.trusted(toObject(key, aws.ToInt64(o.Size), o.ETag, o.LastModified)))
	}
	if aws.ToBool(out.IsTruncated) {
		page.NextCursor = aws.ToString(out.NextContinuationToken)
	}
	return page, nil
}

func (s *Store) Stat(ctx context.Context, path string) (provider.Object, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + path)})
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	return s.trusted(toObject(path, aws.ToInt64(out.ContentLength), out.ETag, out.LastModified)), nil
}

func (s *Store) Get(ctx context.Context, path string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	in := &s3.GetObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + path)}
	if rng != nil {
		if rng.Length > 0 {
			in.Range = aws.String(fmt.Sprintf("bytes=%d-%d", rng.Offset, rng.Offset+rng.Length-1))
		} else {
			in.Range = aws.String(fmt.Sprintf("bytes=%d-", rng.Offset))
		}
	}
	out, err := s.client.GetObject(ctx, in)
	if err != nil {
		return nil, provider.Object{}, mapErr(err)
	}
	return out.Body, s.trusted(toObject(path, aws.ToInt64(out.ContentLength), out.ETag, out.LastModified)), nil
}

// Put streams r; the transfer manager switches to multipart for large bodies.
func (s *Store) Put(ctx context.Context, path string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	in := &transfermanager.UploadObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + path), Body: r}
	if meta.Size >= 0 {
		in.ContentLength = aws.Int64(meta.Size)
	}
	if meta.ContentType != "" {
		in.ContentType = &meta.ContentType
	}
	if meta.IfMatch != "" {
		in.IfMatch = aws.String(`"` + meta.IfMatch + `"`)
	}
	if s.SSE != "" {
		in.ServerSideEncryption = tmtypes.ServerSideEncryption(s.SSE)
	}
	if s.KMSKeyID != "" {
		in.SSEKMSKeyID = aws.String(s.KMSKeyID)
	}
	parts, release := readahead.Grow(partSize, meta.Size)
	defer release()
	if _, err := s.tm.UploadObject(ctx, in, func(o *transfermanager.Options) {
		o.Concurrency = int(parts / partSize) // a second part uploads while the first is being stored
		if s.maxParts > 0 {
			o.MaxUploadParts = s.maxParts
		}
	}); err != nil {
		return provider.Object{}, mapErr(err)
	}
	return s.Stat(ctx, path)
}

func (s *Store) Delete(ctx context.Context, path, ifMatch string) error {
	in := &s3.DeleteObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + path)}
	if ifMatch != "" {
		in.IfMatch = aws.String(`"` + ifMatch + `"`)
	}
	_, err := s.client.DeleteObject(ctx, in)
	return mapErr(err)
}

// Move is a server-side copy followed by a delete (S3 has no rename).
func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	_, err := s.client.CopyObject(ctx, &s3.CopyObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + to),
		CopySource: aws.String(s.bucket + "/" + s.prefix + from)})
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	if err := s.Delete(ctx, from, ""); err != nil {
		return provider.Object{}, err
	}
	return s.Stat(ctx, to)
}

// Changes: S3 has no delta API; event notifications (SQS/EventBridge) come later.
func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}

// ListDir lists one "folder" level with the "/" delimiter (provider.DirLister).
func (s *Store) ListDir(ctx context.Context, dir string) ([]provider.Object, error) {
	prefix := s.prefix
	if dir != "" {
		prefix += dir + "/"
	}
	in := &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: aws.String(prefix), Delimiter: aws.String("/")}
	var out []provider.Object
	for {
		res, err := s.client.ListObjectsV2(ctx, in)
		if err != nil {
			return nil, mapErr(err)
		}
		for _, cp := range res.CommonPrefixes {
			key := strings.Trim(strings.TrimPrefix(aws.ToString(cp.Prefix), s.prefix), "/")
			out = append(out, provider.Object{Path: key, IsDir: true})
		}
		for _, o := range res.Contents {
			key := strings.TrimPrefix(aws.ToString(o.Key), s.prefix)
			if key == "" || strings.HasSuffix(key, "/") {
				continue
			}
			out = append(out, s.trusted(toObject(key, aws.ToInt64(o.Size), o.ETag, o.LastModified)))
		}
		if !aws.ToBool(res.IsTruncated) {
			return out, nil
		}
		in.ContinuationToken = res.NextContinuationToken
	}
}

// Buckets lists the buckets the store's credentials can see (file browser root).
func (s *Store) Buckets(ctx context.Context) ([]string, error) {
	res, err := s.client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return nil, mapErr(err)
	}
	var out []string
	for _, b := range res.Buckets {
		out = append(out, aws.ToString(b.Name))
	}
	return out, nil
}

// maxLink is the longest a signed S3 address can work.
const maxLink = 7 * 24 * time.Hour

// CreateLink signs a download address for one file (provider.Linker). It ends
// by itself and cannot be closed earlier.
func (s *Store) CreateLink(ctx context.Context, p string, dir bool, until time.Time) (provider.Link, error) {
	if dir {
		return provider.Link{}, fmt.Errorf("%w: S3 can share files, not folders", provider.ErrUnsupported)
	}
	if _, err := s.Stat(ctx, p); err != nil {
		return provider.Link{}, err
	}
	life := min(time.Until(until), maxLink).Truncate(time.Second)
	req, err := s3.NewPresignClient(s.client).PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + p),
		ResponseContentDisposition: aws.String("attachment")}, s3.WithPresignExpires(life))
	if err != nil {
		return provider.Link{}, mapErr(err)
	}
	return provider.Link{URL: req.URL, Expires: time.Now().Add(life)}, nil
}

func (s *Store) CloseLink(context.Context, string) error { return provider.ErrUnsupported }
