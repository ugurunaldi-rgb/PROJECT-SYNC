// Package onedrive is the native adapter for OneDrive and SharePoint document
// libraries through Microsoft Graph, using path-based addressing and the delta API.
package onedrive

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	DefaultEndpoint = "https://graph.microsoft.com/v1.0"
	chunkUnit       = 320 << 10 // upload session chunks must be multiples of 320 KiB
	listPageSize    = 200
)

// TokenSource returns a bearer token for Graph.
type TokenSource func(ctx context.Context) (string, error)

type Store struct {
	hc     *http.Client
	drive  string // e.g. https://graph.microsoft.com/v1.0/me/drive
	prefix string // "" or "a/b"
	token  TokenSource

	// SimpleUploadLimit is the largest body sent with a single PUT; larger or
	// unknown-size bodies use a resumable upload session (Graph limit: 250 MB).
	SimpleUploadLimit int64
	ChunkSize         int64 // multiple of 320 KiB
	// RetryPause is the wait before a dropped piece is sent again, times the try.
	RetryPause time.Duration
}

// New builds a store for driveURL (".../me/drive", ".../drives/{id}", ".../sites/{id}/drive").
func New(hc *http.Client, driveURL, prefix string, ts TokenSource) *Store {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Store{hc: hc, drive: strings.TrimRight(driveURL, "/"), prefix: strings.Trim(prefix, "/"),
		token: ts, SimpleUploadLimit: 4 << 20, ChunkSize: 32 * chunkUnit, RetryPause: 2 * time.Second}
}

// Target resolves the parts of an onedrive:// URI (host and path) to a Graph
// drive path (relative to the endpoint) and the folder prefix inside it:
//
//	me/folder                  -> /me/drive        (delegated sign-in only)
//	users/{UPN or id}/folder   -> /users/{u}/drive (a user's OneDrive)
//	sites/{site id}/folder     -> /sites/{s}/drive (a site's default document library)
//	{drive id}/folder          -> /drives/{id}     (any drive, e.g. another library)
func Target(host, path string) (drivePath, prefix string, err error) {
	path = strings.TrimPrefix(path, "/")
	switch host {
	case "":
		return "", "", errors.New("onedrive: missing drive (me, users/UPN, sites/SITE_ID or a drive id)")
	case "me":
		return "/me/drive", path, nil
	case "users", "sites":
		id, rest, _ := strings.Cut(path, "/")
		if id == "" {
			return "", "", fmt.Errorf("onedrive: %s/ needs an id, e.g. onedrive://%s/ID/folder", host, host)
		}
		return "/" + host + "/" + url.PathEscape(id) + "/drive", rest, nil
	}
	return "/drives/" + url.PathEscape(host), path, nil
}

// Open connects to the drive named by an onedrive:// URI's host and path (see
// Target). Token: MS_GRAPH_TOKEN if set, otherwise DefaultAzureCredential
// (AZURE_TENANT_ID/AZURE_CLIENT_ID/AZURE_CLIENT_SECRET app registration,
// managed identity or az login).
func Open(host, path, endpoint string) (*Store, error) {
	drivePath, prefix, err := Target(host, path)
	if err != nil {
		return nil, err
	}
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	driveURL := strings.TrimRight(endpoint, "/") + drivePath
	if tok := os.Getenv("MS_GRAPH_TOKEN"); tok != "" {
		return New(nil, driveURL, prefix, func(context.Context) (string, error) { return tok, nil }), nil
	}
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, err
	}
	return New(nil, driveURL, prefix, func(ctx context.Context) (string, error) {
		t, err := cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{"https://graph.microsoft.com/.default"}})
		return t.Token, err
	}), nil
}

func (s *Store) Capabilities() provider.Caps {
	return provider.Caps{Delta: true, Hashes: []provider.HashType{provider.HashQuickXor, provider.HashSHA1, provider.HashSHA256},
		MaxObjectSize: 250 << 30, ServerSideCopy: true, ConditionalPut: true, ReportsModTime: true}
}

// ---- Graph plumbing ----

type item struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	ETag     string    `json:"eTag"`
	Modified time.Time `json:"lastModifiedDateTime"`
	File     *struct {
		Hashes struct {
			QuickXor string `json:"quickXorHash"`
			SHA1     string `json:"sha1Hash"`
			SHA256   string `json:"sha256Hash"`
		} `json:"hashes"`
	} `json:"file"`
	Folder  *struct{} `json:"folder"`
	Deleted *struct{} `json:"deleted"`
	Root    *struct{} `json:"root"`
	Parent  struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	} `json:"parentReference"`
}

type collection struct {
	Value     []item `json:"value"`
	NextLink  string `json:"@odata.nextLink"`
	DeltaLink string `json:"@odata.deltaLink"`
}

var errGone = errors.New("gone")

func escape(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

func (s *Store) full(p string) string { return strings.Trim(path.Join(s.prefix, p), "/") }

func (s *Store) rel(full string) string {
	if s.prefix == "" {
		return full
	}
	return strings.TrimPrefix(full, s.prefix+"/")
}

func (s *Store) itemURL(full string) string {
	if full == "" {
		return s.drive + "/root"
	}
	return s.drive + "/root:/" + escape(full) + ":"
}

func (s *Store) childrenURL(full string) string {
	if full == "" {
		return s.drive + "/root/children"
	}
	return s.itemURL(full) + "/children"
}

func (s *Store) do(ctx context.Context, method, u string, body io.Reader, size int64, hdr map[string]string, auth bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if body != nil && size >= 0 {
		req.ContentLength = size
	}
	for k, v := range hdr {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	if auth {
		tok, err := s.token(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", provider.ErrAuthExpired, err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	if resp.StatusCode < 400 {
		return resp, nil
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	err = fmt.Errorf("graph %s %s: %d %s", method, u, resp.StatusCode, bytes.TrimSpace(msg))
	switch c := resp.StatusCode; {
	case c == http.StatusNotFound:
		return nil, fmt.Errorf("%w: %v", provider.ErrNotFound, err)
	case c == http.StatusPreconditionFailed || c == http.StatusConflict:
		return nil, fmt.Errorf("%w: %v", provider.ErrConflict, err)
	case c == http.StatusGone:
		return nil, fmt.Errorf("%w: %v", errGone, err)
	case c == http.StatusTooManyRequests || c == http.StatusServiceUnavailable:
		wait := time.Second
		if n, e := strconv.Atoi(resp.Header.Get("Retry-After")); e == nil {
			wait = time.Duration(n) * time.Second
		}
		return nil, &provider.RateLimitedError{RetryAfter: wait}
	case c == http.StatusUnauthorized:
		return nil, fmt.Errorf("%w: %v", provider.ErrAuthExpired, err)
	case c >= 500:
		return nil, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	return nil, err
}

func (s *Store) call(ctx context.Context, method, u string, in any, hdr map[string]string, out any) error {
	var body io.Reader
	size := int64(-1)
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body, size = bytes.NewReader(b), int64(len(b))
		if hdr == nil {
			hdr = map[string]string{}
		}
		hdr["Content-Type"] = "application/json"
	}
	resp, err := s.do(ctx, method, u, body, size, hdr, true)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// key turns an item into a store-relative key using its parent path
// ("/drive/root:/a/b"); ok is false when Graph omitted the path.
func (s *Store) key(it item) (string, bool) {
	i := strings.Index(it.Parent.Path, "root:")
	if i < 0 {
		return "", false
	}
	dir, _ := url.PathUnescape(strings.Trim(it.Parent.Path[i+len("root:"):], "/"))
	return strings.Trim(dir+"/"+it.Name, "/"), true
}

func (s *Store) toObject(it item, key string) provider.Object {
	o := provider.Object{ID: it.ID, Path: key, Size: it.Size, ModTime: it.Modified, ETag: it.ETag, IsDir: it.Folder != nil}
	if it.File != nil {
		h := map[provider.HashType]string{}
		set := func(t provider.HashType, v string) {
			if v != "" {
				h[t] = v
			}
		}
		set(provider.HashQuickXor, it.File.Hashes.QuickXor)
		set(provider.HashSHA1, strings.ToLower(it.File.Hashes.SHA1))
		set(provider.HashSHA256, strings.ToLower(it.File.Hashes.SHA256))
		if len(h) > 0 {
			o.Hashes = h
		}
	}
	return o
}

// ---- Provider ----

type listCursor struct {
	Next   string   `json:"n,omitempty"` // nextLink of the folder being read
	Dir    string   `json:"d,omitempty"` // folder the nextLink belongs to
	Queue  []string `json:"q,omitempty"` // folders still to read (full paths)
	Filter string   `json:"f,omitempty"` // full key prefix
}

// List walks the folder tree breadth-first, one Graph page per call.
func (s *Store) List(ctx context.Context, p, cursor string) (provider.Page, error) {
	var c listCursor
	if cursor == "" {
		c.Filter = s.full(p)
		start := c.Filter
		if p != "" && !strings.HasSuffix(p, "/") { // partial name: read the parent
			start = strings.Trim(path.Dir(c.Filter), "./")
		} else if c.Filter != "" {
			c.Filter += "/"
		}
		c.Queue = []string{start}
	} else {
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || json.Unmarshal(b, &c) != nil {
			return provider.Page{}, fmt.Errorf("%w: bad cursor", provider.ErrFatal)
		}
	}
	u := c.Next
	if u == "" {
		c.Dir, c.Queue = c.Queue[0], c.Queue[1:]
		u = s.childrenURL(c.Dir) + "?$top=" + strconv.Itoa(listPageSize)
	}
	var col collection
	err := s.call(ctx, http.MethodGet, u, nil, nil, &col)
	if err != nil && !errors.Is(err, provider.ErrNotFound) { // missing folder = empty listing
		return provider.Page{}, err
	}
	var page provider.Page
	for _, it := range col.Value {
		full := strings.Trim(c.Dir+"/"+it.Name, "/")
		switch {
		case it.Folder != nil:
			if strings.HasPrefix(full+"/", c.Filter) || strings.HasPrefix(c.Filter, full+"/") {
				c.Queue = append(c.Queue, full)
			}
		case it.File != nil && strings.HasPrefix(full, c.Filter):
			page.Objects = append(page.Objects, s.toObject(it, s.rel(full)))
		}
	}
	c.Next = col.NextLink
	if c.Next != "" || len(c.Queue) > 0 {
		b, _ := json.Marshal(c)
		page.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return page, nil
}

func (s *Store) Stat(ctx context.Context, p string) (provider.Object, error) {
	var it item
	if err := s.call(ctx, http.MethodGet, s.itemURL(s.full(p)), nil, nil, &it); err != nil {
		return provider.Object{}, err
	}
	return s.toObject(it, p), nil
}

func (s *Store) Get(ctx context.Context, p string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	o, err := s.Stat(ctx, p)
	if err != nil {
		return nil, provider.Object{}, err
	}
	hdr := map[string]string{}
	if rng != nil {
		hdr["Range"] = fmt.Sprintf("bytes=%d-", rng.Offset)
		if rng.Length > 0 {
			hdr["Range"] += strconv.FormatInt(rng.Offset+rng.Length-1, 10)
		}
	}
	// Graph answers with a redirect to a pre-authenticated download URL.
	resp, err := s.do(ctx, http.MethodGet, s.itemURL(s.full(p))+"/content", nil, -1, hdr, true)
	if err != nil {
		return nil, provider.Object{}, err
	}
	if err := provider.CheckRange(resp, rng); err != nil {
		return nil, provider.Object{}, err
	}
	return resp.Body, o, nil
}

func (s *Store) Put(ctx context.Context, p string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	size := meta.Size
	// Stream-through only (no staging copies on our side): an upload session
	// needs the total size up front, so unknown sizes are allowed only for
	// bodies that fit one request, peeked in memory.
	if size < 0 {
		buf, err := io.ReadAll(io.LimitReader(r, s.SimpleUploadLimit+1))
		if err != nil {
			return provider.Object{}, err
		}
		if int64(len(buf)) > s.SimpleUploadLimit {
			return provider.Object{}, fmt.Errorf("%w: onedrive needs PutMeta.Size for bodies over %d bytes", provider.ErrUnsupported, s.SimpleUploadLimit)
		}
		r, size = bytes.NewReader(buf), int64(len(buf))
	}
	if size <= s.SimpleUploadLimit {
		ct := meta.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		resp, err := s.do(ctx, http.MethodPut, s.itemURL(s.full(p))+"/content", r, size,
			map[string]string{"If-Match": meta.IfMatch, "Content-Type": ct}, true)
		if err != nil {
			return provider.Object{}, err
		}
		defer resp.Body.Close()
		var it item
		if err := json.NewDecoder(resp.Body).Decode(&it); err != nil {
			return provider.Object{}, err
		}
		return s.toObject(it, p), nil
	}
	return s.uploadSession(ctx, p, r, size, meta.IfMatch)
}

func (s *Store) uploadSession(ctx context.Context, p string, r io.Reader, size int64, ifMatch string) (provider.Object, error) {
	var sess struct {
		UploadURL string `json:"uploadUrl"`
	}
	in := map[string]any{"item": map[string]any{"@microsoft.graph.conflictBehavior": "replace"}}
	if err := s.call(ctx, http.MethodPost, s.itemURL(s.full(p))+"/createUploadSession", in,
		map[string]string{"If-Match": ifMatch}, &sess); err != nil {
		return provider.Object{}, err
	}
	chunk, release := readahead.Grow(max(s.ChunkSize/chunkUnit, 1)*chunkUnit, size)
	defer release()
	buf := make([]byte, chunk)
	for off := int64(0); off < size; {
		n, err := io.ReadFull(r, buf[:min(chunk, size-off)])
		if err != nil {
			s.cancel(sess.UploadURL)
			return provider.Object{}, err
		}
		resp, err := s.putChunk(ctx, sess.UploadURL, buf[:n], off, size)
		if err != nil {
			s.cancel(sess.UploadURL)
			return provider.Object{}, err
		}
		off += int64(n)
		if off == size {
			defer resp.Body.Close()
			var it item
			if err := json.NewDecoder(resp.Body).Decode(&it); err != nil {
				return provider.Object{}, err
			}
			return s.toObject(it, p), nil
		}
		resp.Body.Close()
	}
	return provider.Object{}, fmt.Errorf("%w: empty upload session", provider.ErrFatal)
}

// chunkTries is how often one piece of a large upload is sent before the file
// is given up: the pieces already there are kept.
const chunkTries = 5

// slowPieces is how often a piece is tried while OneDrive asks to slow down.
const slowPieces = 30

// putChunk sends one piece, again if the connection drops.
func (s *Store) putChunk(ctx context.Context, u string, b []byte, off, size int64) (resp *http.Response, err error) {
	var first error                // the dropped connection: what follows from it is not final
	for a, slowed := 1, 0; ; a++ { // a-slowed is the number of real faults
		// The upload URL is pre-authenticated: Graph rejects an Authorization header here.
		resp, err = s.do(ctx, http.MethodPut, u, bytes.NewReader(b), int64(len(b)),
			map[string]string{"Content-Range": fmt.Sprintf("bytes %d-%d/%d", off, off+int64(len(b))-1, size)}, false)
		var rl *provider.RateLimitedError
		if errors.As(err, &rl) {
			// Before the first piece nothing is lost: the caller waits, for every
			// file. Later the piece waits here, or the file would start again.
			if slowed++; off == 0 || slowed >= slowPieces {
				return nil, err
			}
			select {
			case <-time.After(max(time.Duration(slowed)*s.RetryPause, min(rl.RetryAfter, 5*time.Minute))):
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if err == nil {
			return resp, nil
		}
		if !errors.Is(err, provider.ErrRetryable) {
			if first != nil && ctx.Err() == nil {
				return nil, first // the piece did arrive, or the session is gone: send the file again
			}
			return nil, err
		}
		if a-slowed >= chunkTries {
			return nil, err
		}
		first = cmp.Or(first, err)
		select {
		case <-time.After(time.Duration(a-slowed) * s.RetryPause):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		// A piece that arrived although its answer was lost cannot be sent twice.
		var st struct {
			Next []string `json:"nextExpectedRanges"`
		}
		if r, serr := s.do(ctx, http.MethodGet, u, nil, -1, nil, false); serr == nil {
			serr = json.NewDecoder(r.Body).Decode(&st)
			r.Body.Close()
			if serr == nil && len(st.Next) > 0 {
				end := off + int64(len(b))
				if end < size && strings.HasPrefix(st.Next[0], fmt.Sprintf("%d-", end)) {
					return &http.Response{Body: http.NoBody}, nil // it had arrived: go on
				}
				if !strings.HasPrefix(st.Next[0], fmt.Sprintf("%d-", off)) {
					return nil, err // the session moved on: start the file again
				}
			}
		}
	}
}

func (s *Store) cancel(uploadURL string) {
	ctx, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if resp, err := s.do(ctx, http.MethodDelete, uploadURL, nil, -1, nil, false); err == nil {
		resp.Body.Close()
	}
}

// MakeFolder implements provider.FolderMaker.
func (s *Store) MakeFolder(ctx context.Context, p string) error {
	_, err := s.ensureFolder(ctx, s.full(p))
	return err
}

func (s *Store) Delete(ctx context.Context, p, ifMatch string) error {
	return s.call(ctx, http.MethodDelete, s.itemURL(s.full(p)), nil, map[string]string{"If-Match": ifMatch}, nil)
}

// RemoveFolder: the same call as for a file takes the folder's content along.
func (s *Store) RemoveFolder(ctx context.Context, p string) error { return s.Delete(ctx, p, "") }

// ensureFolder returns the id of folder full, creating missing levels.
func (s *Store) ensureFolder(ctx context.Context, full string) (string, error) {
	var it item
	err := s.call(ctx, http.MethodGet, s.itemURL(full), nil, nil, &it)
	if err == nil {
		if it.Folder == nil && it.Root == nil {
			return "", fmt.Errorf("%w: %s is a file", provider.ErrConflict, full)
		}
		return it.ID, nil
	}
	if !errors.Is(err, provider.ErrNotFound) || full == "" {
		return "", err
	}
	parent, err := s.ensureFolder(ctx, strings.Trim(path.Dir(full), "./"))
	if err != nil {
		return "", err
	}
	in := map[string]any{"name": path.Base(full), "folder": map[string]any{}, "@microsoft.graph.conflictBehavior": "fail"}
	err = s.call(ctx, http.MethodPost, s.drive+"/items/"+url.PathEscape(parent)+"/children", in, nil, &it)
	if errors.Is(err, provider.ErrConflict) { // created concurrently
		return s.ensureFolder(ctx, full)
	}
	return it.ID, err
}

// Move renames/moves server-side, replacing an existing target.
func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	dst := s.full(to)
	parent, err := s.ensureFolder(ctx, strings.Trim(path.Dir(dst), "./"))
	if err != nil {
		return provider.Object{}, err
	}
	in := map[string]any{"name": path.Base(dst), "parentReference": map[string]string{"id": parent},
		"@microsoft.graph.conflictBehavior": "replace"}
	var it item
	if err := s.call(ctx, http.MethodPatch, s.itemURL(s.full(from)), in, nil, &it); err != nil {
		return provider.Object{}, err
	}
	return s.toObject(it, to), nil
}

// Changes reads the drive's delta feed. token "" enumerates everything and
// returns the first token; the returned token is the opaque deltaLink.
// Items outside the store prefix are dropped. Deleted items may carry only an
// ID (Graph often omits their path), so the engine matches them by Object.ID.
func (s *Store) Changes(ctx context.Context, token string) (provider.ChangeSet, string, error) {
	u := token
	if u == "" {
		u = s.drive + "/root/delta"
	}
	var cs provider.ChangeSet
	for {
		var col collection
		if err := s.call(ctx, http.MethodGet, u, nil, nil, &col); err != nil {
			if errors.Is(err, errGone) {
				return provider.ChangeSet{Reset: true}, "", nil
			}
			return provider.ChangeSet{}, "", err
		}
		for _, it := range col.Value {
			if it.Root != nil {
				continue
			}
			full, ok := s.key(it)
			if ok && s.prefix != "" && !strings.HasPrefix(full, s.prefix+"/") {
				continue
			}
			o := s.toObject(it, "")
			if ok {
				o.Path = s.rel(full)
			}
			switch {
			case it.Deleted != nil:
				cs.Changes = append(cs.Changes, provider.Change{Kind: provider.Deleted, Object: o})
			case it.File != nil && ok:
				cs.Changes = append(cs.Changes, provider.Change{Kind: provider.Upsert, Object: o})
			}
		}
		if col.DeltaLink != "" {
			return cs, col.DeltaLink, nil
		}
		if col.NextLink == "" {
			return cs, "", fmt.Errorf("%w: delta page without next or delta link", provider.ErrFatal)
		}
		u = col.NextLink
	}
}

// DriveURL is the Graph drive URL this store talks to.
func (s *Store) DriveURL() string { return s.drive }

// LatestCursor returns a delta token for "now" without enumerating the drive.
func (s *Store) LatestCursor(ctx context.Context) (string, error) {
	var col collection
	if err := s.call(ctx, http.MethodGet, s.drive+"/root/delta?token=latest", nil, nil, &col); err != nil {
		return "", err
	}
	if col.DeltaLink == "" {
		return "", fmt.Errorf("%w: no deltaLink for token=latest", provider.ErrFatal)
	}
	return col.DeltaLink, nil
}

// ListDir lists one folder level (provider.DirLister). Folder sizes are the
// totals OneDrive reports for their contents.
func (s *Store) ListDir(ctx context.Context, dir string) ([]provider.Object, error) {
	full := s.full(dir)
	u := s.childrenURL(full) + "?$top=" + strconv.Itoa(listPageSize)
	var out []provider.Object
	for u != "" {
		var col collection
		if err := s.call(ctx, http.MethodGet, u, nil, nil, &col); err != nil {
			return nil, err
		}
		for _, it := range col.Value {
			if it.Folder == nil && it.File == nil {
				continue // OneNote packages and other non-file items
			}
			out = append(out, s.toObject(it, s.rel(strings.Trim(full+"/"+it.Name, "/"))))
		}
		u = col.NextLink
	}
	return out, nil
}

// Space reports the drive's quota.
func (s *Store) Space(ctx context.Context) (provider.Space, error) {
	var d struct {
		Quota struct {
			Used  int64 `json:"used"`
			Total int64 `json:"total"`
			Trash int64 `json:"deleted"` // in the recycle bin
		} `json:"quota"`
	}
	if err := s.call(ctx, http.MethodGet, s.drive+"?$select=quota", nil, nil, &d); err != nil {
		return provider.Space{}, err
	}
	return provider.Space{Used: d.Quota.Used, Total: d.Quota.Total, Trash: d.Quota.Trash}, nil
}

// searchPages bounds one Search: Graph also matches file contents, so many
// answers may be left out here.
const searchPages = 5

// Search finds items by name (provider.Searcher).
func (s *Store) Search(ctx context.Context, dir, name string, limit int) ([]provider.Object, error) {
	q := url.PathEscape(strings.ReplaceAll(name, "'", "''"))
	base := s.drive + "/root"
	if full := s.full(dir); full != "" {
		base = s.itemURL(full)
	}
	u := base + "/search(q='" + q + "')?$top=" + strconv.Itoa(listPageSize)
	var out []provider.Object
	for page := 0; u != "" && page < searchPages && len(out) < limit; page++ {
		var col collection
		if err := s.call(ctx, http.MethodGet, u, nil, nil, &col); err != nil {
			return out, err // what was found before stays
		}
		for _, it := range col.Value {
			if it.Folder == nil && it.File == nil || !provider.NameContains(it.Name, name) {
				continue
			}
			full, ok := s.key(it)
			if !ok { // search answers often leave the path out
				if err := s.call(ctx, http.MethodGet, s.drive+"/items/"+url.PathEscape(it.ID), nil, nil, &it); err != nil {
					if errors.Is(err, provider.ErrNotFound) {
						continue // shared from another drive, or just deleted
					}
					return nil, err
				}
				if full, ok = s.key(it); !ok {
					continue
				}
			}
			if s.prefix != "" && !strings.HasPrefix(full, s.prefix+"/") {
				continue
			}
			if out = append(out, s.toObject(it, s.rel(full))); len(out) == limit {
				break
			}
		}
		u = col.NextLink
	}
	return out, nil
}

// CreateLink makes a view link for anyone (provider.Linker). Graph keeps one
// such link per item and app and returns it again when asked twice.
func (s *Store) CreateLink(ctx context.Context, p string, _ bool, _ time.Time) (provider.Link, error) {
	var it item
	if err := s.call(ctx, http.MethodGet, s.itemURL(s.full(p)), nil, nil, &it); err != nil {
		return provider.Link{}, err
	}
	var perm struct {
		ID   string `json:"id"`
		Link struct {
			URL string `json:"webUrl"`
		} `json:"link"`
	}
	err := s.call(ctx, http.MethodPost, s.drive+"/items/"+url.PathEscape(it.ID)+"/createLink",
		map[string]string{"type": "view", "scope": "anonymous"}, nil, &perm)
	if err != nil {
		return provider.Link{}, err
	}
	return provider.Link{URL: perm.Link.URL, ID: it.ID + "/" + perm.ID}, nil
}

// CloseLink removes the link's permission.
func (s *Store) CloseLink(ctx context.Context, id string) error {
	item, perm, ok := strings.Cut(id, "/")
	if !ok {
		return fmt.Errorf("%w: bad link id", provider.ErrFatal)
	}
	return s.call(ctx, http.MethodDelete, s.drive+"/items/"+url.PathEscape(item)+"/permissions/"+url.PathEscape(perm), nil, nil, nil)
}
