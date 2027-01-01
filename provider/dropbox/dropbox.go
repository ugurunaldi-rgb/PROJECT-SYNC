// Package dropbox is the native adapter for Dropbox through the HTTP API v2:
// path-based addressing, rev as ETag (atomic update mode for If-Match) and
// list_folder cursors as the delta API.
package dropbox

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	DefaultAPI     = "https://api.dropboxapi.com/2"
	DefaultContent = "https://content.dropboxapi.com/2"
	singleLimit    = 150 << 20 // files/upload accepts at most 150 MB
	listLimit      = 2000
)

// HashContent is Dropbox's content_hash (SHA-256 over 4 MiB block hashes).
const HashContent provider.HashType = "dropbox"

// Store is a folder in one Dropbox account. The http.Client must add the
// bearer token (oauth2.Client or a static header transport).
type Store struct {
	hc                *http.Client
	API, Content      string
	prefix            string        // "" or "a/b"
	ChunkSize         int64         // upload session chunk for large or unknown-size bodies
	SimpleUploadLimit int64         // largest known-size body sent with one files/upload
	RetryPause        time.Duration // before a piece of a large upload is sent again
}

func New(hc *http.Client, prefix string) *Store {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Store{hc: hc, API: DefaultAPI, Content: DefaultContent, prefix: strings.Trim(prefix, "/"),
		ChunkSize: 8 << 20, SimpleUploadLimit: singleLimit, RetryPause: 2 * time.Second}
}

// Open serves dropbox://root/folder with the static token in DROPBOX_TOKEN
// (stored connections use the connections package instead).
func Open(host, path, endpoint string) (*Store, error) {
	if host != "root" && host != "" {
		return nil, fmt.Errorf("dropbox: URI host must be root, e.g. dropbox://root/folder")
	}
	tok := os.Getenv("DROPBOX_TOKEN")
	if tok == "" {
		return nil, errors.New("dropbox: set DROPBOX_TOKEN or use a stored Dropbox connection")
	}
	s := New(&http.Client{Transport: Bearer(tok, nil)}, path)
	s.SetEndpoint(endpoint)
	return s, nil
}

// SetEndpoint points both API hosts at one base URL (tests use a fake).
func (s *Store) SetEndpoint(base string) {
	if base != "" {
		base = strings.TrimRight(base, "/")
		s.API, s.Content = base, base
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
	return provider.Caps{Delta: true, Hashes: []provider.HashType{HashContent}, MaxObjectSize: 1<<41 - 1<<22,
		ServerSideCopy: true, ConditionalPut: true, ReportsModTime: true}
}

// ---- API plumbing ----

type meta struct {
	Tag         string    `json:".tag"`
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	PathDisplay string    `json:"path_display"`
	PathLower   string    `json:"path_lower"`
	Rev         string    `json:"rev"`
	Size        int64     `json:"size"`
	Modified    time.Time `json:"server_modified"`
	ContentHash string    `json:"content_hash"`
}

type apiError struct {
	Summary string `json:"error_summary"`
}

// full maps a store key to a Dropbox path ("" is the account root).
func (s *Store) full(p string) string {
	p = strings.Trim(p, "/")
	switch {
	case s.prefix == "" && p == "":
		return ""
	case s.prefix == "":
		return "/" + p
	case p == "":
		return "/" + s.prefix
	}
	return "/" + s.prefix + "/" + p
}

// rel maps a Dropbox path back to a store key.
func (s *Store) rel(display string) string {
	base := s.full("")
	if len(display) <= len(base) {
		return ""
	}
	return strings.TrimPrefix(display[len(base):], "/")
}

func (s *Store) object(m meta) provider.Object {
	o := provider.Object{ID: m.ID, Path: s.rel(m.PathDisplay), Size: m.Size, ModTime: m.Modified, ETag: m.Rev, IsDir: m.Tag == "folder"}
	if m.ContentHash != "" {
		o.Hashes = map[provider.HashType]string{HashContent: m.ContentHash}
	}
	return o
}

// argJSON encodes v for the Dropbox-API-Arg header, which must be ASCII.
func argJSON(v any) string {
	b, _ := json.Marshal(v)
	var sb strings.Builder
	for _, r := range string(b) {
		switch {
		case r < utf8.RuneSelf:
			sb.WriteRune(r)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(&sb, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		default:
			fmt.Fprintf(&sb, `\u%04x`, r)
		}
	}
	return sb.String()
}

func classify(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var e apiError
	_ = json.Unmarshal(body, &e)
	msg := e.Summary
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: dropbox: %s", provider.ErrAuthExpired, msg)
	case resp.StatusCode == http.StatusTooManyRequests:
		secs, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &provider.RateLimitedError{RetryAfter: time.Duration(max(secs, 1)) * time.Second}
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: dropbox %d: %s", provider.ErrRetryable, resp.StatusCode, msg)
	case resp.StatusCode == http.StatusConflict && strings.Contains(msg, "not_found"):
		return fmt.Errorf("%w: dropbox: %s", provider.ErrNotFound, msg)
	case resp.StatusCode == http.StatusConflict && (strings.Contains(msg, "conflict") || strings.Contains(msg, "rev")):
		return fmt.Errorf("%w: dropbox: %s", provider.ErrConflict, msg)
	case resp.StatusCode == http.StatusConflict && strings.Contains(msg, "reset"):
		return errReset
	case resp.StatusCode == http.StatusConflict && strings.Contains(msg, "too_many_write_operations"):
		return fmt.Errorf("%w: dropbox: %s", provider.ErrRetryable, msg)
	}
	return fmt.Errorf("%w: dropbox %d: %s", provider.ErrFatal, resp.StatusCode, msg)
}

var errReset = errors.New("dropbox: cursor reset")

// rpc calls an API endpoint with a JSON body and decodes the JSON result.
func (s *Store) rpc(ctx context.Context, endpoint string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.API+endpoint, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return classify(resp)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// content calls a content endpoint: arg in the header, r as the raw body.
func (s *Store) content(ctx context.Context, endpoint string, arg any, r io.Reader, size int64, hdr map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Content+endpoint, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Dropbox-API-Arg", argJSON(arg))
	if r != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
		if size >= 0 {
			req.ContentLength = size
		}
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		defer resp.Body.Close()
		return nil, classify(resp)
	}
	return resp, nil
}

func (s *Store) contentJSON(ctx context.Context, endpoint string, arg any, r io.Reader, size int64, out any) error {
	resp, err := s.content(ctx, endpoint, arg, r, size, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ---- Provider ----

type listResult struct {
	Entries []meta `json:"entries"`
	Cursor  string `json:"cursor"`
	HasMore bool   `json:"has_more"`
}

// Refuses names the system files Dropbox never stores.
func (s *Store) Refuses(name string) bool {
	switch strings.ToLower(name) {
	case "thumbs.db", "desktop.ini", ".ds_store", "icon\r", ".dropbox", ".dropbox.attr":
		return true
	}
	return false
}

// List walks the folder holding prefix recursively and keeps the files whose
// key starts with prefix. The cursor is Dropbox's own.
func (s *Store) List(ctx context.Context, prefix, cursor string) (provider.Page, error) {
	var res listResult
	var err error
	if cursor == "" {
		dir := ""
		if i := strings.LastIndexByte(prefix, '/'); i >= 0 {
			dir = prefix[:i]
		}
		err = s.rpc(ctx, "/files/list_folder", map[string]any{"path": s.full(dir), "recursive": true, "limit": listLimit}, &res)
		if errors.Is(err, provider.ErrNotFound) {
			return provider.Page{}, nil
		}
	} else {
		err = s.rpc(ctx, "/files/list_folder/continue", map[string]string{"cursor": cursor}, &res)
	}
	if err != nil {
		return provider.Page{}, err
	}
	var pg provider.Page
	for _, m := range res.Entries {
		if m.Tag != "file" {
			continue
		}
		if o := s.object(m); strings.HasPrefix(o.Path, prefix) && o.Path != "" {
			pg.Objects = append(pg.Objects, o)
		}
	}
	if res.HasMore {
		pg.NextCursor = res.Cursor
	}
	return pg, nil
}

// ListDir returns one level of dir: files and folders.
func (s *Store) ListDir(ctx context.Context, dir string) ([]provider.Object, error) {
	var out []provider.Object
	var res listResult
	err := s.rpc(ctx, "/files/list_folder", map[string]any{"path": s.full(dir), "limit": listLimit}, &res)
	for {
		if errors.Is(err, provider.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		for _, m := range res.Entries {
			if m.Tag == "file" || m.Tag == "folder" {
				out = append(out, s.object(m))
			}
		}
		if !res.HasMore {
			return out, nil
		}
		cur := res.Cursor
		res = listResult{}
		err = s.rpc(ctx, "/files/list_folder/continue", map[string]string{"cursor": cur}, &res)
	}
}

func (s *Store) Stat(ctx context.Context, p string) (provider.Object, error) {
	var m meta
	if err := s.rpc(ctx, "/files/get_metadata", map[string]string{"path": s.full(p)}, &m); err != nil {
		return provider.Object{}, err
	}
	if m.Tag != "file" {
		return provider.Object{}, fmt.Errorf("%w: %s is a folder", provider.ErrNotFound, p)
	}
	return s.object(m), nil
}

func (s *Store) Get(ctx context.Context, p string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	hdr := map[string]string{}
	if rng != nil && (rng.Offset > 0 || rng.Length > 0) {
		if rng.Length > 0 {
			hdr["Range"] = fmt.Sprintf("bytes=%d-%d", rng.Offset, rng.Offset+rng.Length-1)
		} else {
			hdr["Range"] = fmt.Sprintf("bytes=%d-", rng.Offset)
		}
	}
	resp, err := s.content(ctx, "/files/download", map[string]string{"path": s.full(p)}, nil, -1, hdr)
	if err != nil {
		return nil, provider.Object{}, err
	}
	if err := provider.CheckRange(resp, rng); err != nil {
		return nil, provider.Object{}, err
	}
	var m meta
	if err := json.Unmarshal([]byte(resp.Header.Get("Dropbox-API-Result")), &m); err != nil {
		resp.Body.Close()
		return nil, provider.Object{}, fmt.Errorf("dropbox: bad download metadata: %w", err)
	}
	return resp.Body, s.object(m), nil
}

func writeMode(ifMatch string) any {
	if ifMatch != "" {
		return map[string]string{".tag": "update", "update": ifMatch}
	}
	return "overwrite"
}

func (s *Store) commit(p, ifMatch string) map[string]any {
	return map[string]any{"path": s.full(p), "mode": writeMode(ifMatch), "autorename": false, "mute": true, "strict_conflict": ifMatch != ""}
}

// Put streams r to p. Known sizes up to SimpleUploadLimit go in one request;
// larger or unknown-size bodies use an upload session, holding one chunk in
// memory at a time (no staging copy, ADR-0002).
func (s *Store) Put(ctx context.Context, p string, r io.Reader, pm provider.PutMeta) (provider.Object, error) {
	var m meta
	if pm.Size >= 0 && pm.Size <= s.SimpleUploadLimit {
		err := s.contentJSON(ctx, "/files/upload", s.commit(p, pm.IfMatch), r, pm.Size, &m)
		return s.object(m), err
	}
	chunk, release := readahead.Grow(s.ChunkSize, pm.Size)
	defer release()
	buf := make([]byte, chunk)
	n, err := io.ReadFull(r, buf)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		err = s.contentJSON(ctx, "/files/upload", s.commit(p, pm.IfMatch), bytes.NewReader(buf[:n]), int64(n), &m)
		return s.object(m), err
	}
	if err != nil {
		return provider.Object{}, err
	}
	var start struct {
		SessionID string `json:"session_id"`
	}
	if err := s.contentJSON(ctx, "/files/upload_session/start", map[string]bool{"close": false}, bytes.NewReader(buf[:n]), int64(n), &start); err != nil {
		return provider.Object{}, err
	}
	offset := int64(n)
	for {
		n, err = io.ReadFull(r, buf)
		if n > 0 && err == nil {
			cur := map[string]any{"cursor": map[string]any{"session_id": start.SessionID, "offset": offset}, "close": false}
			err := provider.SendPiece(ctx, s.RetryPause, func(try int) error {
				err := s.contentJSON(ctx, "/files/upload_session/append_v2", cur, bytes.NewReader(buf[:n]), int64(n), nil)
				if try > 1 && err != nil && strings.Contains(err.Error(), "incorrect_offset") {
					return nil // it had arrived although the answer was lost
				}
				return err
			})
			if err != nil {
				return provider.Object{}, err
			}
			offset += int64(n)
			continue
		}
		if err != io.EOF && err != io.ErrUnexpectedEOF {
			return provider.Object{}, err
		}
		fin := map[string]any{"cursor": map[string]any{"session_id": start.SessionID, "offset": offset}, "commit": s.commit(p, pm.IfMatch)}
		// Only "slow down" leaves the session as it was: after another fault the
		// file may be there already.
		var done error
		err = provider.SendPiece(ctx, s.RetryPause, func(int) error {
			done = s.contentJSON(ctx, "/files/upload_session/finish", fin, bytes.NewReader(buf[:n]), int64(n), &m)
			var rl *provider.RateLimitedError
			if errors.As(done, &rl) {
				return done
			}
			return nil
		})
		err = cmp.Or(err, done)
		return s.object(m), err
	}
}

// MakeFolder implements provider.FolderMaker.
func (s *Store) MakeFolder(ctx context.Context, p string) error {
	return s.rpc(ctx, "/files/create_folder_v2", map[string]any{"path": s.full(p), "autorename": false}, nil)
}

func (s *Store) Delete(ctx context.Context, p, ifMatch string) error {
	in := map[string]string{"path": s.full(p)}
	if ifMatch != "" {
		in["parent_rev"] = ifMatch
	}
	return s.rpc(ctx, "/files/delete_v2", in, nil)
}

// RemoveFolder: the same call as for a file takes the folder's content along.
func (s *Store) RemoveFolder(ctx context.Context, p string) error { return s.Delete(ctx, p, "") }

func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	var res struct {
		Metadata meta `json:"metadata"`
	}
	err := s.rpc(ctx, "/files/move_v2", map[string]any{"from_path": s.full(from), "to_path": s.full(to), "autorename": false}, &res)
	if err != nil {
		return provider.Object{}, err
	}
	return s.object(res.Metadata), nil
}

func (s *Store) latest(ctx context.Context) (string, error) {
	var res struct {
		Cursor string `json:"cursor"`
	}
	err := s.rpc(ctx, "/files/list_folder/get_latest_cursor", map[string]any{"path": s.full(""), "recursive": true}, &res)
	return res.Cursor, err
}

// Changes returns what changed since token. An empty or expired token gives
// Reset and a fresh token taken now.
func (s *Store) Changes(ctx context.Context, token string) (provider.ChangeSet, string, error) {
	if token == "" {
		tok, err := s.latest(ctx)
		return provider.ChangeSet{Reset: true}, tok, err
	}
	var cs provider.ChangeSet
	for {
		var res listResult
		err := s.rpc(ctx, "/files/list_folder/continue", map[string]string{"cursor": token}, &res)
		if errors.Is(err, errReset) {
			tok, err := s.latest(ctx)
			return provider.ChangeSet{Reset: true}, tok, err
		}
		if err != nil {
			return provider.ChangeSet{}, "", err
		}
		for _, m := range res.Entries {
			o := s.object(m)
			if o.Path == "" {
				continue
			}
			switch m.Tag {
			case "file":
				cs.Changes = append(cs.Changes, provider.Change{Kind: provider.Upsert, Object: o})
			case "deleted":
				// Dropbox does not say whether a file or a folder went away;
				// IsDir makes the engine drop the key and everything below it.
				cs.Changes = append(cs.Changes, provider.Change{Kind: provider.Deleted, Object: provider.Object{Path: o.Path, IsDir: true}})
			}
		}
		token = res.Cursor
		if !res.HasMore {
			return cs, token, nil
		}
	}
}

// Account returns the signed-in user's e-mail, or "" (display only).
func Account(ctx context.Context, hc *http.Client, api string) string {
	if api == "" {
		api = DefaultAPI
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(api, "/")+"/users/get_current_account", nil)
	if err != nil {
		return ""
	}
	resp, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var a struct {
		Email string `json:"email"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&a) != nil {
		return ""
	}
	return a.Email
}

// Space reports the account's used and allocated storage.
func (s *Store) Space(ctx context.Context) (provider.Space, error) {
	var u struct {
		Used       int64 `json:"used"`
		Allocation struct {
			Allocated int64 `json:"allocated"`
		} `json:"allocation"`
	}
	if err := s.rpc(ctx, "/users/get_space_usage", nil, &u); err != nil {
		return provider.Space{}, err
	}
	return provider.Space{Used: u.Used, Total: u.Allocation.Allocated}, nil
}

// Search finds items by name (provider.Searcher).
func (s *Store) Search(ctx context.Context, dir, name string, limit int) ([]provider.Object, error) {
	var out []provider.Object
	var res struct {
		Matches []struct {
			Metadata struct {
				Metadata meta `json:"metadata"`
			} `json:"metadata"`
		} `json:"matches"`
		Cursor  string `json:"cursor"`
		HasMore bool   `json:"has_more"`
	}
	err := s.rpc(ctx, "/files/search_v2", map[string]any{"query": name,
		"options": map[string]any{"path": s.full(dir), "max_results": 100, "filename_only": true}}, &res)
	for page := 1; ; page++ {
		if err != nil {
			return nil, err
		}
		for _, x := range res.Matches {
			m := x.Metadata.Metadata
			if (m.Tag != "file" && m.Tag != "folder") || !provider.NameContains(m.Name, name) {
				continue
			}
			if out = append(out, s.object(m)); len(out) == limit {
				return out, nil
			}
		}
		if !res.HasMore || page == 5 {
			return out, nil
		}
		cur := res.Cursor
		res.Matches, res.HasMore = nil, false
		err = s.rpc(ctx, "/files/search/continue_v2", map[string]string{"cursor": cur}, &res)
	}
}
