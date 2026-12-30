// Package webdav is the adapter for WebDAV servers: Nextcloud, ownCloud,
// pCloud, Koofr, Yandex Disk, kDrive, a Synology/QNAP NAS and others.
//
// Uploads are written next to their target and moved into place (remotefs).
// Folders are never removed: DELETE on a WebDAV folder is recursive, so an
// "is it empty" check could race with another upload into it.
package webdav

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/remotefs"
)

// maxListing caps one folder listing's XML.
const maxListing = 64 << 20

// Config is one WebDAV account.
type Config struct {
	URL            string // the WebDAV folder, e.g. https://cloud.example.com/remote.php/webdav
	User, Password string
	// AllowPrivate permits private and loopback addresses, and plain HTTP.
	AllowPrivate bool
}

// ParseURL checks a WebDAV address. Plain http would send the password in
// clear text, so it is only allowed on private installs.
func ParseURL(s string, allowHTTP bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return nil, errors.New("the server address must be a full URL such as https://cloud.example.com/remote.php/webdav")
	}
	if u.Scheme == "http" && !allowHTTP {
		return nil, errors.New("the server address must start with https://")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("the server address must not contain a user name, ? or #")
	}
	return u, nil
}

// Store is a remotefs.Store that also reports the account's quota.
type Store struct {
	*remotefs.Store
	fs *fsys
}

// Open roots cfg's account at folder root below the WebDAV URL. It does not connect.
func Open(cfg Config, root string) (*Store, error) {
	u, err := ParseURL(cfg.URL, cfg.AllowPrivate)
	if err != nil {
		return nil, err
	}
	d := netguard.Dialer(cfg.AllowPrivate, net.Dialer{Timeout: 30 * time.Second})
	f := &fsys{base: u, user: cfg.User, pass: cfg.Password, hc: &http.Client{
		// No Proxy: netguard must see the server's own address.
		Transport: &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 16,
			IdleConnTimeout: time.Minute, TLSHandshakeTimeout: 20 * time.Second, ResponseHeaderTimeout: 10 * time.Minute},
		CheckRedirect: redirect,
	}}
	return &Store{Store: remotefs.New(f, root), fs: f}, nil
}

// redirect follows downloads only (Yandex Disk serves them from another
// host); net/http drops the password when the host changes. Other methods
// would silently turn into GET.
func redirect(req *http.Request, via []*http.Request) error {
	if via[0].Method != http.MethodGet {
		return http.ErrUseLastResponse
	}
	if len(via) >= 5 {
		return errors.New("webdav: too many redirects")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("webdav: refusing a redirect from https to http")
	}
	return nil
}

// Space reports the account's quota (RFC 4331) when the server gives one.
func (s *Store) Space(ctx context.Context) (provider.Space, error) {
	rs, err := s.fs.propfind(ctx, "/", "0")
	if err != nil {
		return provider.Space{}, err
	}
	if len(rs) == 0 || rs[0].used == nil {
		return provider.Space{}, provider.ErrUnsupported
	}
	sp := provider.Space{Used: *rs[0].used}
	if a := rs[0].available; a != nil && *a >= 0 { // negative: unlimited or unknown
		sp.Total = sp.Used + *a
	}
	return sp, nil
}

type fsys struct {
	base       *url.URL
	user, pass string
	hc         *http.Client
}

func (f *fsys) url(p string, dir bool) *url.URL {
	u := f.base.JoinPath() // copy
	u.Path = path.Join("/", f.base.Path, p)
	u.RawPath = ""
	if dir && !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u
}

func (f *fsys) do(ctx context.Context, method string, u *url.URL, body io.Reader, size int64, h map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
		if size == 0 {
			req.Body = http.NoBody
		}
	}
	req.SetBasicAuth(f.user, f.pass)
	req.Header.Set("User-Agent", "project-sync")
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := f.hc.Do(req)
	if err != nil {
		if errors.Is(err, netguard.ErrPrivate) {
			return nil, fmt.Errorf("%w: %w", provider.ErrFatal, netguard.ErrPrivate)
		}
		return nil, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	if res.StatusCode/100 == 2 {
		return res, nil
	}
	defer drain(res)
	return nil, statusErr(method, res)
}

func drain(res *http.Response) {
	_, _ = io.CopyN(io.Discard, res.Body, 64<<10)
	res.Body.Close()
}

type statusError struct {
	class error
	code  int
	msg   string
}

func (e *statusError) Error() string { return e.msg }
func (e *statusError) Unwrap() error { return e.class }

func statusErr(method string, res *http.Response) error {
	e := &statusError{code: res.StatusCode, msg: fmt.Sprintf("webdav: %s: %s", method, res.Status)}
	switch c := res.StatusCode; {
	case c == http.StatusUnauthorized:
		e.class = provider.ErrAuthExpired
	case c == http.StatusNotFound || c == http.StatusGone:
		e.class = provider.ErrNotFound
	case c == http.StatusPreconditionFailed:
		e.class = provider.ErrConflict
	case c == http.StatusTooManyRequests || c == http.StatusServiceUnavailable:
		wait := 5 * time.Second
		if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n > 0 {
			wait = min(time.Duration(n)*time.Second, 5*time.Minute)
		}
		e.class = &provider.RateLimitedError{RetryAfter: wait}
	case c == http.StatusInsufficientStorage:
		e.class, e.msg = provider.ErrFatal, "webdav: the storage is full"
	case c/100 == 3:
		e.class, e.msg = provider.ErrFatal, "webdav: the server redirects to another address; use that address instead"
		if l, err := res.Location(); err == nil {
			e.msg += " (" + l.Scheme + "://" + l.Host + l.Path + ")"
		}
	case c == http.StatusPaymentRequired:
		e.class, e.msg = provider.ErrFatal, "webdav: the storage plan does not include WebDAV access"
	case c == http.StatusLocked || c >= 500:
		e.class = provider.ErrRetryable
	default:
		e.class = provider.ErrFatal
	}
	return e
}

func code(err error) int {
	var e *statusError
	if errors.As(err, &e) {
		return e.code
	}
	return 0
}

const propBody = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/><d:getetag/>%s</d:prop></d:propfind>`

type multistatus struct {
	Responses []struct {
		Href      string `xml:"DAV: href"`
		Propstats []struct {
			Status string `xml:"DAV: status"`
			Prop   struct {
				Collection *struct{} `xml:"DAV: resourcetype>collection"`
				Length     string    `xml:"DAV: getcontentlength"`
				Modified   string    `xml:"DAV: getlastmodified"`
				ETag       string    `xml:"DAV: getetag"`
				Used       string    `xml:"DAV: quota-used-bytes"`
				Available  string    `xml:"DAV: quota-available-bytes"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

type resource struct {
	remotefs.Entry
	path            string // decoded, cleaned href path
	used, available *int64
}

func num(s string) *int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func (f *fsys) propfind(ctx context.Context, p, depth string) ([]resource, error) {
	quota := ""
	if p == "/" && depth == "0" {
		quota = "<d:quota-used-bytes/><d:quota-available-bytes/>"
	}
	body := fmt.Sprintf(propBody, quota)
	res, err := f.do(ctx, "PROPFIND", f.url(p, depth == "1"), strings.NewReader(body), int64(len(body)),
		map[string]string{"Depth": depth, "Content-Type": "application/xml; charset=utf-8"})
	if err != nil {
		return nil, err
	}
	defer drain(res)
	if res.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("%w: this address is not a WebDAV folder (%s)", provider.ErrFatal, res.Status)
	}
	var ms multistatus
	if err := xml.NewDecoder(io.LimitReader(res.Body, maxListing)).Decode(&ms); err != nil {
		return nil, fmt.Errorf("%w: webdav listing: %v", provider.ErrRetryable, err)
	}
	out := make([]resource, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		h, err := url.Parse(strings.TrimSpace(r.Href))
		if err != nil {
			return nil, fmt.Errorf("%w: webdav listing: bad href %q", provider.ErrFatal, r.Href)
		}
		x := resource{path: path.Clean("/" + h.Path)}
		x.Name = path.Base(x.path)
		for _, ps := range r.Propstats {
			if ps.Status != "" && !strings.Contains(ps.Status, " 200") {
				continue
			}
			v := ps.Prop
			x.Dir = x.Dir || v.Collection != nil
			if n := num(v.Length); n != nil {
				x.Size = *n
			}
			if t, err := http.ParseTime(strings.TrimSpace(v.Modified)); err == nil {
				x.ModTime = t
			}
			if v.ETag != "" {
				x.Tag = strings.TrimSpace(v.ETag)
			}
			if n := num(v.Used); n != nil {
				x.used = n
			}
			if n := num(v.Available); n != nil {
				x.available = n
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func (f *fsys) ReadDir(ctx context.Context, dir string) ([]remotefs.Entry, error) {
	rs, err := f.propfind(ctx, dir, "1")
	if err != nil {
		return nil, err
	}
	self := path.Clean(f.url(dir, true).Path)
	out := make([]remotefs.Entry, 0, len(rs))
	for _, r := range rs {
		if r.path != self {
			out = append(out, r.Entry)
		}
	}
	return out, nil
}

func (f *fsys) Stat(ctx context.Context, p string) (remotefs.Entry, error) {
	rs, err := f.propfind(ctx, p, "0")
	if err != nil {
		return remotefs.Entry{}, err
	}
	if len(rs) == 0 {
		return remotefs.Entry{}, provider.ErrNotFound
	}
	return rs[0].Entry, nil
}

func (f *fsys) Open(ctx context.Context, p string, offset int64) (io.ReadCloser, error) {
	h := map[string]string{"Accept-Encoding": "identity"}
	if offset > 0 {
		h["Range"] = fmt.Sprintf("bytes=%d-", offset)
	}
	res, err := f.do(ctx, http.MethodGet, f.url(p, false), nil, 0, h)
	if err != nil {
		return nil, err
	}
	if offset > 0 && res.StatusCode != http.StatusPartialContent { // server ignores ranges
		if _, err := io.CopyN(io.Discard, res.Body, offset); err != nil {
			res.Body.Close()
			return nil, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
		}
	}
	return res.Body, nil
}

func (f *fsys) Create(ctx context.Context, p string, r io.Reader) error {
	return f.CreateSize(ctx, p, r, -1)
}

// maxBuffer is how much of a body of unknown length is held in memory to
// learn its length.
const maxBuffer = 4 << 20

// CreateSize sends the length whenever it can: many servers refuse a chunked
// upload or store it as an empty file. A longer body of unknown length is
// sent chunked; the stored size is checked either way.
func (f *fsys) CreateSize(ctx context.Context, p string, r io.Reader, size int64) error {
	if size < 0 {
		head, err := io.ReadAll(io.LimitReader(r, maxBuffer+1))
		if err != nil {
			return err
		}
		if len(head) <= maxBuffer {
			size = int64(len(head))
		}
		r = io.MultiReader(bytes.NewReader(head), r)
	}
	n := &counter{r: r}
	res, err := f.do(ctx, http.MethodPut, f.url(p, false), n, size, map[string]string{"Content-Type": "application/octet-stream"})
	if err != nil {
		if code(err) == http.StatusRequestEntityTooLarge {
			return fmt.Errorf("%w: webdav: the server does not accept files this large", provider.ErrFatal)
		}
		return err
	}
	drain(res)
	e, err := f.Stat(ctx, p)
	if err != nil {
		return err
	}
	if e.Size != n.n {
		return fmt.Errorf("%w: webdav: sent %d bytes, the server stored %d", provider.ErrRetryable, n.n, e.Size)
	}
	return nil
}

type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (f *fsys) Rename(ctx context.Context, from, to string) error {
	res, err := f.do(ctx, "MOVE", f.url(from, false), nil, 0,
		map[string]string{"Destination": f.url(to, false).String(), "Overwrite": "T"})
	if err != nil {
		return err
	}
	drain(res)
	return nil
}

func (f *fsys) Remove(ctx context.Context, p string) error {
	res, err := f.do(ctx, http.MethodDelete, f.url(p, false), nil, 0, nil)
	if err != nil {
		return err
	}
	drain(res)
	return nil
}

// RemoveAll: DELETE on a collection takes what is in it too.
func (f *fsys) RemoveAll(ctx context.Context, p string) error {
	res, err := f.do(ctx, http.MethodDelete, f.url(p, true), nil, 0, nil)
	if err != nil {
		return err
	}
	drain(res)

	if res.StatusCode == http.StatusMultiStatus { // some of it stayed
		return fmt.Errorf("%w: the server could not delete everything in the folder", provider.ErrFatal)
	}
	return nil
}

// RemoveDir: see the package comment.
func (f *fsys) RemoveDir(context.Context, string) error { return provider.ErrUnsupported }

func (f *fsys) Mkdir(ctx context.Context, p string) error {
	res, err := f.do(ctx, "MKCOL", f.url(p, true), nil, 0, nil)
	if err != nil {
		if code(err) == http.StatusMethodNotAllowed { // already exists
			return nil
		}
		return err
	}
	drain(res)
	return nil
}

// Check logs in and lists folder root.
func Check(ctx context.Context, cfg Config, root string) error {
	s, err := Open(cfg, root)
	if err != nil {
		return err
	}
	_, err = s.ListDir(ctx, "")
	return err
}
