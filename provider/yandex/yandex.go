// Package yandex is Yandex Disk over its REST API with a user's sign-in. (Its
// WebDAV door is only open to paid plans.)
package yandex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/remotefs"
)

// DefaultAPI is Yandex's address of the disk.
const DefaultAPI = "https://cloud-api.yandex.net/v1/disk"

type fsys struct {
	api    string
	tokens oauth2.TokenSource
	hc     *http.Client
}

// Store is the remote file system plus the account's quota.
type Store struct {
	*remotefs.Store
	fs *fsys
}

// New roots the account at folder root. api "" = Yandex itself.
func New(tokens oauth2.TokenSource, api, root string) *Store {
	if api == "" {
		api = DefaultAPI
	}
	f := &fsys{api: strings.TrimRight(api, "/"), tokens: tokens, hc: http.DefaultClient}
	return &Store{Store: remotefs.New(f, root), fs: f}
}

// SetHTTPClient sends the requests through hc.
func (s *Store) SetHTTPClient(hc *http.Client) { s.fs.hc = hc }

// Space reports the account's quota; what lies in the bin counts as used.
func (s *Store) Space(ctx context.Context) (provider.Space, error) {
	var d struct {
		Total int64 `json:"total_space"`
		Used  int64 `json:"used_space"`
		Trash int64 `json:"trash_size"`
	}
	err := s.fs.call(ctx, http.MethodGet, "", nil, &d)
	return provider.Space{Used: d.Used, Total: d.Total, Trash: d.Trash}, err
}

// send performs one request. Only Yandex's API gets the sign-in: the
// addresses it hands out for a file's bytes carry their own.
func (f *fsys) send(req *http.Request) (*http.Response, error) {
	// A request with nothing to send again waits here when told to.
	for a := 1; ; a++ {
		res, err := f.once(req)
		var rl *provider.RateLimitedError
		if req.Body != nil || a >= 8 || !errors.As(err, &rl) {
			return res, err
		}
		select {
		case <-time.After(time.Duration(a) * pause):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
}

// pause is the first wait after being told to slow down; each next is longer.
var pause = 3 * time.Second

func (f *fsys) once(req *http.Request) (*http.Response, error) {
	if strings.HasPrefix(req.URL.String(), f.api) {
		t, err := f.tokens.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: yandex sign-in: %w", provider.ErrFatal, err)
		}
		req.Header.Set("Authorization", "OAuth "+t.AccessToken)
	}
	res, err := f.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: yandex: %v", provider.ErrRetryable, err)
	}
	if res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 500))
	kind := provider.ErrFatal
	switch {
	case res.StatusCode == http.StatusNotFound:
		kind = provider.ErrNotFound
	case bytes.Contains(b, []byte("DiskUploadTrafficLimitExceeded")):
		// also a 423, but it lasts until the month ends: waiting is no use
		return nil, &apiError{res.StatusCode, errMonthFull{}}
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusLocked:
		// too many requests, or the disk busy with another one: both ask to wait
		secs, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		kind = &provider.RateLimitedError{RetryAfter: time.Duration(max(secs, 3)) * time.Second}
	case res.StatusCode >= 500 && res.StatusCode != 507:
		kind = provider.ErrRetryable
	}
	return nil, &apiError{res.StatusCode, fmt.Errorf("%w: yandex %d %s", kind, res.StatusCode, b)}
}

// errMonthFull: the account may upload no more until its month is over.
type errMonthFull struct{}

func (errMonthFull) Error() string   { return "the Yandex monthly upload limit is used up" }
func (errMonthFull) Is(t error) bool { return t == provider.ErrFatal }

type apiError struct {
	code int
	err  error
}

func (e *apiError) Error() string { return e.err.Error() }
func (e *apiError) Unwrap() error { return e.err }

// call asks the API at sub ("/resources"...) and decodes the answer into out.
func (f *fsys) call(ctx context.Context, method, sub string, q url.Values, out any) error {
	u := f.api + sub
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return err
	}
	res, err := f.send(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: yandex answer: %v", provider.ErrRetryable, err)
	}
	return nil
}

type resource struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	MD5      string    `json:"md5"`
	Embedded struct {
		Items []resource `json:"items"`
		Total int        `json:"total"`
	} `json:"_embedded"`
}

func (r resource) entry() remotefs.Entry {
	return remotefs.Entry{Name: r.Name, Dir: r.Type == "dir", Size: r.Size, ModTime: r.Modified, Tag: r.MD5}
}

func at(p string) url.Values { return url.Values{"path": {"disk:" + path.Join("/", p)}} }

func (f *fsys) ReadDir(ctx context.Context, dir string) ([]remotefs.Entry, error) {
	var out []remotefs.Entry
	for offset := 0; ; {
		q := at(dir)
		q.Set("limit", "1000")
		q.Set("offset", strconv.Itoa(offset))
		var r resource
		if err := f.call(ctx, http.MethodGet, "/resources", q, &r); err != nil {
			return nil, err
		}
		for _, x := range r.Embedded.Items {
			out = append(out, x.entry())
		}
		offset += len(r.Embedded.Items)
		if len(r.Embedded.Items) == 0 || offset >= r.Embedded.Total {
			return out, nil
		}
	}
}

func (f *fsys) Stat(ctx context.Context, p string) (remotefs.Entry, error) {
	q := at(p)
	q.Set("limit", "0")
	var r resource
	err := f.call(ctx, http.MethodGet, "/resources", q, &r)
	return r.entry(), err
}

// link asks where the bytes of a file are to be read from or written to.
func (f *fsys) link(ctx context.Context, sub string, q url.Values) (string, error) {
	var l struct {
		Href string `json:"href"`
	}
	err := f.call(ctx, http.MethodGet, sub, q, &l)
	return l.Href, err
}

func (f *fsys) Open(ctx context.Context, p string, offset int64) (io.ReadCloser, error) {
	href, err := f.link(ctx, "/resources/download", at(p))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, href, nil)
	if err != nil {
		return nil, err
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	res, err := f.send(req)
	if err != nil {
		return nil, err
	}
	if offset > 0 && res.StatusCode != http.StatusPartialContent {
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

func (f *fsys) CreateSize(ctx context.Context, p string, r io.Reader, size int64) error {
	q := at(p)
	q.Set("overwrite", "true")
	href, err := f.link(ctx, "/resources/upload", q)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, href, io.NopCloser(r))
	if err != nil {
		return err
	}
	req.ContentLength = size // -1: sent in chunks
	if size == 0 {
		req.Body = http.NoBody
	}
	res, err := f.send(req)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (f *fsys) Rename(ctx context.Context, from, to string) error {
	q := url.Values{"from": at(from)["path"], "path": at(to)["path"], "overwrite": {"true"}}
	return f.call(ctx, http.MethodPost, "/resources/move", q, nil)
}

// Remove puts p in the disk's bin. A folder with files is moved there in the
// background: it is not reported done before it is, or it would still be
// listed and be removed a second time.
func (f *fsys) Remove(ctx context.Context, p string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, f.api+"/resources?"+at(p).Encode(), nil)
	if err != nil {
		return err
	}
	res, err := f.send(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var op struct {
		Href string `json:"href"`
	}
	if res.StatusCode != http.StatusAccepted || json.NewDecoder(res.Body).Decode(&op) != nil || !strings.HasPrefix(op.Href, f.api) {
		return nil
	}
	return f.wait(ctx, op.Href)
}

// poll is how often an operation is asked about; after two minutes of them it
// is left to finish by itself.
var poll = time.Second

func (f *fsys) wait(ctx context.Context, href string) error {
	for i := 0; i < 120; i++ {
		var o struct {
			Status string `json:"status"`
		}
		if err := f.call(ctx, http.MethodGet, strings.TrimPrefix(href, f.api), nil, &o); err != nil {
			return err
		}
		switch o.Status {
		case "success":
			return nil
		case "failed":
			return fmt.Errorf("%w: yandex could not remove it", provider.ErrRetryable)
		}
		select {
		case <-time.After(poll):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// RemoveAll puts a folder, with what is in it, in the disk's bin.
func (f *fsys) RemoveAll(ctx context.Context, p string) error { return f.Remove(ctx, p) }

// RemoveDir: folders are left, as over WebDAV.
func (f *fsys) RemoveDir(context.Context, string) error { return provider.ErrUnsupported }

func (f *fsys) Mkdir(ctx context.Context, p string) error {
	err := f.call(ctx, http.MethodPut, "/resources", at(p), nil)
	if e, ok := err.(*apiError); ok && e.code == http.StatusConflict { // it exists
		return nil
	}
	return err
}
