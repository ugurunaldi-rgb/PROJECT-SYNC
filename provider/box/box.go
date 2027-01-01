// Package box is the native adapter for Box through the Content API 2.0.
// Box addresses items by id, so paths are resolved folder by folder (folder
// ids are cached). ETag is Box's etag; If-Match is enforced by Box. Box has
// only an account-wide event stream, so Changes is unsupported.
package box

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	DefaultAPI    = "https://api.box.com/2.0"
	DefaultUpload = "https://upload.box.com/api/2.0"
	fields        = "type,id,name,size,etag,sha1,modified_at"
)

// Store is a folder in one Box account. The http.Client must add the bearer
// token (oauth2.Client or Bearer).
type Store struct {
	hc          *http.Client
	API, Upload string
	rootID      string // Box folder id of the URI host ("0" = All Files)
	prefix      string

	// SimpleUploadLimit is the largest known-size body sent in one request;
	// larger ones use a chunked upload session (Box: from 20 MB).
	SimpleUploadLimit int64
	RetryPause        time.Duration // before a piece of a large upload is sent again

	mu   sync.Mutex
	dirs map[string]string // full path -> folder id
}

func New(hc *http.Client, rootID, prefix string) *Store {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Store{hc: hc, API: DefaultAPI, Upload: DefaultUpload, rootID: cmp.Or(rootID, "0"),
		prefix: strings.Trim(prefix, "/"), SimpleUploadLimit: 50 << 20, RetryPause: 2 * time.Second, dirs: map[string]string{}}
}

// Open serves box://root/folder (or box://FOLDER_ID/folder) with the token in
// BOX_TOKEN; stored connections use the connections package instead.
func Open(host, p, endpoint string) (*Store, error) {
	tok := os.Getenv("BOX_TOKEN")
	if tok == "" {
		return nil, errors.New("box: set BOX_TOKEN or use a stored Box connection")
	}
	s := New(&http.Client{Transport: Bearer(tok, nil)}, RootID(host), p)
	s.SetEndpoint(endpoint)
	return s, nil
}

// RootID maps a box:// URI host to a folder id.
func RootID(host string) string {
	if host == "root" || host == "" {
		return "0"
	}
	return host
}

// SetEndpoint points the API and upload hosts at one fake server
// (base/2.0 and base/api/2.0).
func (s *Store) SetEndpoint(base string) {
	if base != "" {
		base = strings.TrimRight(base, "/")
		s.API, s.Upload = base+"/2.0", base+"/api/2.0"
	}
}

// Bearer is a RoundTripper adding a fixed bearer token.
func Bearer(tok string, next http.RoundTripper) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	return rt(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer "+tok)
		return next.RoundTrip(r)
	})
}

type rt func(*http.Request) (*http.Response, error)

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (s *Store) Capabilities() provider.Caps {
	return provider.Caps{Hashes: []provider.HashType{provider.HashSHA1}, ServerSideCopy: true, ConditionalPut: true, ReportsModTime: true}
}

// ---- API plumbing ----

type item struct {
	Type     string    `json:"type"`
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	ETag     string    `json:"etag"`
	SHA1     string    `json:"sha1"`
	Modified time.Time `json:"modified_at"`
}

func (s *Store) object(dir string, it item) provider.Object {
	o := provider.Object{ID: it.ID, Path: strings.TrimPrefix(path.Join(dir, it.Name), "/"), Size: it.Size, ModTime: it.Modified,
		ETag: it.ETag, IsDir: it.Type == "folder"}
	if it.SHA1 != "" {
		o.Hashes = map[provider.HashType]string{provider.HashSHA1: it.SHA1}
	}
	return o
}

func classify(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var e struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &e)
	msg := cmp.Or(e.Code+": "+e.Message, strings.TrimSpace(string(body)))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: box: %s", provider.ErrAuthExpired, msg)
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w: box: %s", provider.ErrNotFound, msg)
	case resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusPreconditionFailed:
		return fmt.Errorf("%w: box: %s", provider.ErrConflict, msg)
	case resp.StatusCode == http.StatusTooManyRequests:
		secs, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &provider.RateLimitedError{RetryAfter: time.Duration(max(secs, 1)) * time.Second}
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: box %d: %s", provider.ErrRetryable, resp.StatusCode, msg)
	}
	return fmt.Errorf("%w: box %d: %s", provider.ErrFatal, resp.StatusCode, msg)
}

// call sends a request; a JSON in is encoded, an io.Reader is sent as is.
func (s *Store) call(ctx context.Context, method, u string, in any, hdr map[string]string, out any) error {
	resp, err := s.send(ctx, method, u, in, hdr)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (s *Store) send(ctx context.Context, method, u string, in any, hdr map[string]string) (*http.Response, error) {
	var body io.Reader
	ctype := ""
	switch v := in.(type) {
	case nil:
	case io.Reader:
		body = v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		body, ctype = bytes.NewReader(b), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	for k, v := range hdr {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, classify(resp)
	}
	return resp, nil
}

// items lists one folder.
func (s *Store) items(ctx context.Context, folderID string) ([]item, error) {
	var out []item
	marker := ""
	for {
		q := url.Values{"fields": {fields}, "limit": {"1000"}, "usemarker": {"true"}}
		if marker != "" {
			q.Set("marker", marker)
		}
		var res struct {
			Entries    []item `json:"entries"`
			NextMarker string `json:"next_marker"`
		}
		if err := s.call(ctx, http.MethodGet, s.API+"/folders/"+folderID+"/items?"+q.Encode(), nil, nil, &res); err != nil {
			return nil, err
		}
		out = append(out, res.Entries...)
		if res.NextMarker == "" {
			return out, nil
		}
		marker = res.NextMarker
	}
}

func (s *Store) full(p string) string { return strings.Trim(path.Join(s.prefix, p), "/") }

// folderID resolves the folder at full path, creating missing levels when
// create is set.
func (s *Store) folderID(ctx context.Context, full string, create bool) (string, error) {
	if full == "" {
		return s.rootID, nil
	}
	s.mu.Lock()
	id, ok := s.dirs[full]
	s.mu.Unlock()
	if ok {
		return id, nil
	}
	parent, name := path.Split(full)
	pid, err := s.folderID(ctx, strings.TrimSuffix(parent, "/"), create)
	if err != nil {
		return "", err
	}
	its, err := s.items(ctx, pid)
	if err != nil {
		return "", err
	}
	for _, it := range its {
		if it.Name == name {
			if it.Type != "folder" {
				return "", fmt.Errorf("%w: %s is a file", provider.ErrConflict, full)
			}
			s.remember(full, it.ID)
			return it.ID, nil
		}
	}
	if !create {
		return "", fmt.Errorf("%w: folder %s", provider.ErrNotFound, full)
	}
	var it item
	err = s.call(ctx, http.MethodPost, s.API+"/folders?fields=id", map[string]any{"name": name, "parent": map[string]string{"id": pid}}, nil, &it)
	if errors.Is(err, provider.ErrConflict) { // created concurrently
		s.mu.Lock()
		delete(s.dirs, full)
		s.mu.Unlock()
		return s.folderID(ctx, full, false)
	}
	if err != nil {
		return "", err
	}
	s.remember(full, it.ID)
	return it.ID, nil
}

func (s *Store) remember(full, id string) {
	s.mu.Lock()
	s.dirs[full] = id
	s.mu.Unlock()
}

func (s *Store) forget(full string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.dirs {
		if k == full || strings.HasPrefix(k, full+"/") {
			delete(s.dirs, k)
		}
	}
}

// lookup finds the file at store path p.
func (s *Store) lookup(ctx context.Context, p string) (item, string, error) {
	full := s.full(p)
	dir, name := path.Split(full)
	dir = strings.TrimSuffix(dir, "/")
	pid, err := s.folderID(ctx, dir, false)
	if err != nil {
		return item{}, "", err
	}
	its, err := s.items(ctx, pid)
	if err != nil {
		return item{}, "", err
	}
	for _, it := range its {
		if it.Name == name && it.Type == "file" {
			return it, pid, nil
		}
	}
	return item{}, pid, fmt.Errorf("%w: %s", provider.ErrNotFound, p)
}

// ---- Provider ----

// List walks the folder holding prefix and returns every file under it in
// one page.
func (s *Store) List(ctx context.Context, prefix, _ string) (provider.Page, error) {
	dir := ""
	if i := strings.LastIndexByte(prefix, '/'); i >= 0 {
		dir = prefix[:i]
	}
	var pg provider.Page
	var walk func(rel string) error
	walk = func(rel string) error {
		id, err := s.folderID(ctx, s.full(rel), false)
		if err != nil {
			return err
		}
		its, err := s.items(ctx, id)
		if err != nil {
			return err
		}
		for _, it := range its {
			o := s.object(rel, it)
			switch {
			case it.Type == "folder":
				s.remember(s.full(o.Path), it.ID)
				if strings.HasPrefix(o.Path+"/", prefix) || strings.HasPrefix(prefix, o.Path+"/") {
					if err := walk(o.Path); err != nil {
						return err
					}
				}
			case it.Type == "file" && strings.HasPrefix(o.Path, prefix):
				pg.Objects = append(pg.Objects, o)
			}
		}
		return nil
	}
	if err := walk(dir); err != nil && !errors.Is(err, provider.ErrNotFound) {
		return provider.Page{}, err
	}
	return pg, nil
}

func (s *Store) ListDir(ctx context.Context, dir string) ([]provider.Object, error) {
	dir = strings.Trim(dir, "/")
	id, err := s.folderID(ctx, s.full(dir), false)
	if errors.Is(err, provider.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	its, err := s.items(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []provider.Object
	for _, it := range its {
		if it.Type == "file" || it.Type == "folder" {
			o := s.object(dir, it)
			if o.IsDir {
				s.remember(s.full(o.Path), it.ID)
			}
			out = append(out, o)
		}
	}
	return out, nil
}

func (s *Store) Stat(ctx context.Context, p string) (provider.Object, error) {
	it, _, err := s.lookup(ctx, p)
	if err != nil {
		return provider.Object{}, err
	}
	return s.object(path.Dir("/"+p), it), nil
}

func (s *Store) Get(ctx context.Context, p string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	it, _, err := s.lookup(ctx, p)
	if err != nil {
		return nil, provider.Object{}, err
	}
	hdr := map[string]string{}
	if rng != nil && (rng.Offset > 0 || rng.Length > 0) {
		if rng.Length > 0 {
			hdr["Range"] = fmt.Sprintf("bytes=%d-%d", rng.Offset, rng.Offset+rng.Length-1)
		} else {
			hdr["Range"] = fmt.Sprintf("bytes=%d-", rng.Offset)
		}
	}
	resp, err := s.send(ctx, http.MethodGet, s.API+"/files/"+it.ID+"/content", nil, hdr)
	if err != nil {
		return nil, provider.Object{}, err
	}
	if err := provider.CheckRange(resp, rng); err != nil {
		return nil, provider.Object{}, err
	}
	return resp.Body, s.object(path.Dir("/"+p), it), nil
}

// Put uploads r to p: a streamed multipart request, or a chunked upload
// session for known sizes above SimpleUploadLimit (one part in memory).
func (s *Store) Put(ctx context.Context, p string, r io.Reader, pm provider.PutMeta) (provider.Object, error) {
	full := s.full(p)
	dir, name := path.Split(full)
	pid, err := s.folderID(ctx, strings.TrimSuffix(dir, "/"), true)
	if err != nil {
		return provider.Object{}, err
	}
	cur, _, err := s.lookup(ctx, p)
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		return provider.Object{}, err
	}
	if pm.IfMatch != "" && cur.ETag != pm.IfMatch {
		return provider.Object{}, fmt.Errorf("%w: %s changed (etag %q)", provider.ErrConflict, p, cur.ETag)
	}
	var it item
	if pm.Size > s.SimpleUploadLimit {
		it, err = s.chunked(ctx, pid, name, cur.ID, r, pm)
	} else {
		it, err = s.simple(ctx, pid, name, cur.ID, r, pm)
	}
	// The name is being taken by an upload still in progress, or one that went
	// through although its answer was lost: the next try finds that file.
	if pm.IfMatch == "" && errors.Is(err, provider.ErrConflict) &&
		(strings.Contains(err.Error(), "item_name_in_use") || strings.Contains(err.Error(), "name_temporarily_reserved")) {
		return provider.Object{}, &provider.RateLimitedError{RetryAfter: 2 * time.Second}
	}
	if err != nil {
		return provider.Object{}, err
	}
	return s.object(path.Dir("/"+p), it), nil
}

func (s *Store) simple(ctx context.Context, pid, name, fileID string, r io.Reader, pm provider.PutMeta) (item, error) {
	attrs, _ := json.Marshal(map[string]any{"name": name, "parent": map[string]string{"id": pid}})
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := mw.WriteField("attributes", string(attrs))
		if err == nil {
			var fw io.Writer
			if fw, err = mw.CreateFormFile("file", name); err == nil {
				if _, err = io.Copy(fw, r); err == nil {
					err = mw.Close()
				}
			}
		}
		pw.CloseWithError(err)
	}()
	u := s.Upload + "/files/content?fields=" + fields
	if fileID != "" {
		u = s.Upload + "/files/" + fileID + "/content?fields=" + fields
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, pr)
	if err != nil {
		pr.Close()
		return item{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if pm.IfMatch != "" {
		req.Header.Set("If-Match", pm.IfMatch)
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return item{}, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return item{}, classify(resp)
	}
	var res struct {
		Entries []item `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil || len(res.Entries) == 0 {
		return item{}, fmt.Errorf("box: bad upload response: %v", err)
	}
	return res.Entries[0], nil
}

type part struct {
	PartID string `json:"part_id"`
	Offset int64  `json:"offset"`
	Size   int64  `json:"size"`
	SHA1   string `json:"sha1"`
}

func (s *Store) chunked(ctx context.Context, pid, name, fileID string, r io.Reader, pm provider.PutMeta) (item, error) {
	var sess struct {
		ID       string `json:"id"`
		PartSize int64  `json:"part_size"`
	}
	in := map[string]any{"folder_id": pid, "file_size": pm.Size, "file_name": name}
	u := s.Upload + "/files/upload_sessions"
	if fileID != "" {
		in = map[string]any{"file_size": pm.Size}
		u = s.Upload + "/files/" + fileID + "/upload_sessions"
	}
	if err := s.call(ctx, http.MethodPost, u, in, nil, &sess); err != nil {
		return item{}, err
	}
	base := s.Upload + "/files/upload_sessions/" + sess.ID
	whole := sha1.New()
	buf := make([]byte, sess.PartSize)
	var parts []part
	for off := int64(0); off < pm.Size; {
		n, err := io.ReadFull(r, buf[:min(sess.PartSize, pm.Size-off)])
		if err != nil {
			_ = s.call(ctx, http.MethodDelete, base, nil, nil, nil)
			return item{}, fmt.Errorf("box: reading part at %d: %w", off, err)
		}
		whole.Write(buf[:n])
		sum := sha1.Sum(buf[:n])
		var res struct {
			Part part `json:"part"`
		}
		hdr := map[string]string{"Content-Type": "application/octet-stream", "Digest": "sha=" + base64.StdEncoding.EncodeToString(sum[:]),
			"Content-Range": fmt.Sprintf("bytes %d-%d/%d", off, off+int64(n)-1, pm.Size)}
		err = provider.SendPiece(ctx, s.RetryPause, func(try int) error {
			err := s.call(ctx, http.MethodPut, base, bytes.NewReader(buf[:n]), hdr, &res)
			if try > 1 && err != nil { // it may have arrived although the answer was lost
				var have struct {
					Entries []part `json:"entries"`
				}
				q := fmt.Sprintf("%s/parts?offset=%d&limit=1", base, len(parts))
				if s.call(ctx, http.MethodGet, q, nil, nil, &have) == nil && len(have.Entries) == 1 &&
					have.Entries[0].SHA1 == hex.EncodeToString(sum[:]) {
					res.Part = have.Entries[0]
					return nil
				}
			}
			return err
		})
		if err != nil {
			return item{}, err
		}
		parts = append(parts, res.Part)
		off += int64(n)
	}
	hdr := map[string]string{"Digest": "sha=" + base64.StdEncoding.EncodeToString(whole.Sum(nil)), "If-Match": pm.IfMatch}
	for try := 0; ; try++ {
		var resp *http.Response
		var done error // after anything but "slow down" the file may be there
		err := provider.SendPiece(ctx, s.RetryPause, func(int) error {
			resp, done = s.send(ctx, http.MethodPost, base+"/commit?fields="+fields, map[string]any{"parts": parts}, hdr)
			var rl *provider.RateLimitedError
			if errors.As(done, &rl) {
				return done
			}
			return nil
		})
		err = cmp.Or(err, done)
		if err != nil {
			return item{}, err
		}
		if resp.StatusCode == http.StatusAccepted && try < 30 { // parts still being processed
			resp.Body.Close()
			wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			select {
			case <-ctx.Done():
				return item{}, ctx.Err()
			case <-time.After(time.Duration(max(wait, 1)) * time.Second):
			}
			continue
		}
		defer resp.Body.Close()
		var res struct {
			Entries []item `json:"entries"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil || len(res.Entries) == 0 {
			return item{}, fmt.Errorf("box: bad commit response: %v", err)
		}
		return res.Entries[0], nil
	}
}

// MakeFolder implements provider.FolderMaker.
func (s *Store) MakeFolder(ctx context.Context, p string) error {
	_, err := s.folderID(ctx, s.full(p), true)
	return err
}

func (s *Store) Delete(ctx context.Context, p, ifMatch string) error {
	it, _, err := s.lookup(ctx, p)
	if err != nil {
		return err
	}
	return s.call(ctx, http.MethodDelete, s.API+"/files/"+it.ID, nil, map[string]string{"If-Match": ifMatch}, nil)
}

// RemoveFolder trashes the folder and what is in it.
func (s *Store) RemoveFolder(ctx context.Context, p string) error {
	id, err := s.folderID(ctx, s.full(p), false)
	if err != nil {
		return err
	}
	return s.call(ctx, http.MethodDelete, s.API+"/folders/"+id+"?recursive=true", nil, nil, nil)
}

func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	it, _, err := s.lookup(ctx, from)
	if err != nil {
		return provider.Object{}, err
	}
	dir, name := path.Split(s.full(to))
	pid, err := s.folderID(ctx, strings.TrimSuffix(dir, "/"), true)
	if err != nil {
		return provider.Object{}, err
	}
	var moved item
	err = s.call(ctx, http.MethodPut, s.API+"/files/"+it.ID+"?fields="+fields,
		map[string]any{"name": name, "parent": map[string]string{"id": pid}}, nil, &moved)
	if err != nil {
		return provider.Object{}, err
	}
	return s.object(path.Dir("/"+strings.Trim(to, "/")), moved), nil
}

func (s *Store) Changes(context.Context, string) (provider.ChangeSet, string, error) {
	return provider.ChangeSet{}, "", provider.ErrUnsupported
}

// Account returns the signed-in user's login e-mail, or "" (display only).
func Account(ctx context.Context, hc *http.Client, api string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cmp.Or(strings.TrimRight(api, "/"), DefaultAPI)+"/users/me?fields=login", nil)
	if err != nil {
		return ""
	}
	resp, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var me struct {
		Login string `json:"login"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&me) != nil {
		return ""
	}
	return me.Login
}

// Space reports the user's used and total storage.
func (s *Store) Space(ctx context.Context) (provider.Space, error) {
	var u struct {
		Amount int64 `json:"space_amount"`
		Used   int64 `json:"space_used"`
	}
	if err := s.call(ctx, http.MethodGet, s.API+"/users/me?fields=space_amount,space_used", nil, nil, &u); err != nil {
		return provider.Space{}, err
	}
	if u.Used == 0 { // Box has said so with gigabytes there: count them
		if top, err := s.items(ctx, s.rootID); err == nil {
			for _, it := range top { // a folder's size counts all that is in it
				u.Used += it.Size
			}
		}
	}
	return provider.Space{Used: u.Used, Total: u.Amount}, nil
}

// MaxUpload is the largest file the user's Box plan accepts.
func (s *Store) MaxUpload(ctx context.Context) (int64, error) {
	var u struct {
		Max int64 `json:"max_upload_size"`
	}
	err := s.call(ctx, http.MethodGet, s.API+"/users/me?fields=max_upload_size", nil, nil, &u)
	return u.Max, err
}
