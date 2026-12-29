// Package drivefake is a small in-memory Google Drive v3 API for tests:
// files.list with the parent/name/mimeType queries the adapter uses, media
// download with ranges, multipart and resumable uploads, patch (rename,
// re-parent, trash) and the changes feed.
package drivefake

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

const (
	RootID     = "MYDRIVEROOT"
	folderMime = "application/vnd.google-apps.folder"
)

type file struct {
	id, name, mime string
	parents        []string
	trashed        bool
	data           []byte
	version, seq   int64
	mod            time.Time
}

type Server struct {
	PageSize int
	Public   map[string]bool // files that anyone with the link may read

	mu      sync.Mutex
	files   map[string]*file
	seq     int64
	nextID  int
	uploads map[string]*session
	srv     *httptest.Server
}

type session struct {
	id   string // existing file id for updates
	meta file
	buf  []byte
}

// New starts the fake and returns it with a Drive service pointed at it.
func New(t testing.TB) (*Server, *drive.Service) {
	s := &Server{PageSize: 2, Public: map[string]bool{}, files: map[string]*file{RootID: {id: RootID, name: "My Drive", mime: folderMime}},
		uploads: map[string]*session{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	svc, err := drive.NewService(t.Context(), option.WithHTTPClient(s.srv.Client()), option.WithEndpoint(s.srv.URL+"/drive/v3/"))
	if err != nil {
		t.Fatal(err)
	}
	return s, svc
}

// Endpoint is the Drive API base URL of the fake (for option.WithEndpoint).
func (s *Server) Endpoint() string { return s.srv.URL + "/drive/v3/" }

// AddGoogleDoc adds a Google-native document (no byte content) under parent.
// Its export body is "export of NAME as MIME vVERSION".
func (s *Server) AddGoogleDoc(parent, name string) string {
	return s.AddNative(parent, name, "application/vnd.google-apps.document")
}

// AddNative adds a Google-native file of the given mime type and returns its id.
func (s *Server) AddNative(parent, name, mime string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.create(file{name: name, mime: mime, parents: []string{s.resolve(parent)}}).id
}

// Touch bumps a file's version, as an edit in the Docs editor would.
func (s *Server) Touch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.touch(s.files[id])
}

func (s *Server) resolve(id string) string {
	if id == "root" {
		return RootID
	}
	return id
}

func (s *Server) touch(f *file) {
	s.seq++
	f.seq, f.version, f.mod = s.seq, f.version+1, time.Now().UTC()
}

func (s *Server) create(m file) *file {
	s.nextID++
	f := m
	f.id = fmt.Sprintf("F%d", s.nextID)
	if f.mime == "" {
		f.mime = "application/octet-stream"
	}
	s.files[f.id] = &f
	s.touch(&f)
	return &f
}

func (s *Server) json(f *file) map[string]any {
	m := map[string]any{"webViewLink": "https://drive.example/" + f.id, "id": f.id, "name": f.name, "mimeType": f.mime, "parents": f.parents, "trashed": f.trashed,
		"version": strconv.FormatInt(f.version, 10), "modifiedTime": f.mod.Format(time.RFC3339Nano)}
	if f.mime != folderMime && !strings.HasPrefix(f.mime, "application/vnd.google-apps.") {
		sum := md5.Sum(f.data)
		m["size"] = strconv.Itoa(len(f.data))
		m["md5Checksum"] = hex.EncodeToString(sum[:])
	}
	return m
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]any{"error": map[string]any{"code": code, "message": msg}})
}

var (
	reParent = regexp.MustCompile(`'((?:[^'\\]|\\.)*)' in parents`)
	reName   = regexp.MustCompile(`name = '((?:[^'\\]|\\.)*)'`)
	reMime   = regexp.MustCompile(`mimeType (!?=) '([^']*)'`)
)

var reContains = regexp.MustCompile(`name contains '((?:[^'\\]|\\.)*)'`)

func containsAll(name string, words [][]string) bool {
	for _, w := range words {
		// As Drive does: only the beginning of a word of the name matches.
		if !strings.Contains(" "+strings.ToLower(name), " "+strings.ToLower(unq(w[1]))) {
			return false
		}
	}
	return true
}

func unq(s string) string { return strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(s) }

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, q := r.URL.Path, r.URL.Query()
	switch {
	case p == "/drive/v3/changes/startPageToken":
		reply(w, 200, map[string]any{"startPageToken": strconv.FormatInt(s.seq, 10)})
	case p == "/drive/v3/changes":
		s.changes(w, r)
	case p == "/drive/v3/files" && r.Method == http.MethodGet:
		s.list(w, r)
	case p == "/drive/v3/files" && r.Method == http.MethodPost:
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		reply(w, 200, s.json(s.create(s.meta(m, file{}))))
	case strings.HasPrefix(p, "/drive/v3/files/") && strings.HasSuffix(p, "/export"):
		f := s.files[strings.TrimSuffix(strings.TrimPrefix(p, "/drive/v3/files/"), "/export")]
		if f == nil || !strings.HasPrefix(f.mime, "application/vnd.google-apps.") {
			fail(w, 404, "File not found")
			return
		}
		w.Header().Set("Content-Type", q.Get("mimeType"))
		fmt.Fprintf(w, "export of %s as %s v%d", f.name, q.Get("mimeType"), f.version)
	case strings.HasPrefix(p, "/drive/v3/files/") && strings.Contains(p, "/permissions"):
		id, perm, _ := strings.Cut(strings.TrimPrefix(p, "/drive/v3/files/"), "/permissions")
		switch {
		case s.files[id] == nil, r.Method == http.MethodDelete && (perm != "/anyoneWithLink" || !s.Public[id]):
			fail(w, 404, "not found")
		case r.Method == http.MethodDelete:
			delete(s.Public, id)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost:
			s.Public[id] = true
			reply(w, 200, map[string]any{"id": "anyoneWithLink"})
		default:
			perms := []any{map[string]any{"id": "1", "type": "user"}}
			if s.Public[id] {
				perms = append(perms, map[string]any{"id": "anyoneWithLink", "type": "anyone"})
			}
			reply(w, 200, map[string]any{"permissions": perms})
		}
	case strings.HasPrefix(p, "/drive/v3/files/"):
		f := s.files[s.resolve(strings.TrimPrefix(p, "/drive/v3/files/"))]
		if f == nil {
			fail(w, 404, "File not found")
			return
		}
		switch r.Method {
		case http.MethodGet:
			if q.Get("alt") == "media" && strings.HasPrefix(f.mime, "application/vnd.google-apps.") {
				fail(w, 403, "Only files with binary content can be downloaded. Use Export with Docs Editors files.")
				return
			}
			if q.Get("alt") == "media" {
				http.ServeContent(w, r, f.name, f.mod, bytes.NewReader(f.data))
				return
			}
			reply(w, 200, s.json(f))
		case http.MethodPatch:
			var m map[string]any
			_ = json.NewDecoder(r.Body).Decode(&m)
			*f = s.meta(m, *f)
			s.reparent(f, q)
			s.touch(f)
			reply(w, 200, s.json(f))
		default:
			fail(w, 405, "method")
		}
	case strings.HasPrefix(p, "/upload/drive/v3/files"):
		s.upload(w, r, strings.TrimPrefix(strings.TrimPrefix(p, "/upload/drive/v3/files"), "/"))
	case strings.HasPrefix(p, "/session/"):
		s.chunk(w, r, strings.TrimPrefix(p, "/session/"))
	default:
		fail(w, 404, "no route "+p)
	}
}

func (s *Server) meta(m map[string]any, f file) file {
	if v, ok := m["name"].(string); ok {
		f.name = v
	}
	if v, ok := m["mimeType"].(string); ok {
		f.mime = v
	}
	if v, ok := m["trashed"].(bool); ok {
		f.trashed = v
	}
	if v, ok := m["parents"].([]any); ok {
		f.parents = nil
		for _, p := range v {
			f.parents = append(f.parents, s.resolve(p.(string)))
		}
	}
	return f
}

func (s *Server) reparent(f *file, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	if rm := get("removeParents"); rm != "" {
		var keep []string
		for _, p := range f.parents {
			if !strings.Contains(","+rm+",", ","+p+",") {
				keep = append(keep, p)
			}
		}
		f.parents = keep
	}
	if add := get("addParents"); add != "" {
		f.parents = append(f.parents, s.resolve(add))
	}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	var out []*file
	for _, f := range s.files {
		if f.id == RootID || strings.Contains(q, "trashed = false") && f.trashed {
			continue
		}
		if m := reParent.FindStringSubmatch(q); m != nil && (len(f.parents) == 0 || f.parents[0] != s.resolve(unq(m[1]))) {
			continue
		}
		if m := reName.FindStringSubmatch(q); m != nil && f.name != unq(m[1]) {
			continue
		}
		if !containsAll(f.name, reContains.FindAllStringSubmatch(q, -1)) {
			continue
		}
		if m := reMime.FindStringSubmatch(q); m != nil && (f.mime == m[2]) != (m[1] == "=") {
			continue
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	skip, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
	end := min(skip+s.PageSize, len(out))
	vals := []any{}
	for _, f := range out[min(skip, end):end] {
		vals = append(vals, s.json(f))
	}
	res := map[string]any{"files": vals}
	if end < len(out) {
		res["nextPageToken"] = strconv.Itoa(end)
	}
	reply(w, 200, res)
}

func (s *Server) commit(id string, meta file, data []byte) *file {
	if id == "" {
		f := s.create(meta)
		f.data = data
		return f
	}
	f := s.files[id]
	f.data = data
	s.touch(f)
	return f
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, id string) {
	if id != "" && s.files[id] == nil {
		fail(w, 404, "File not found")
		return
	}
	switch r.URL.Query().Get("uploadType") {
	case "multipart":
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])
		var m map[string]any
		part, err := mr.NextPart()
		if err != nil {
			fail(w, 400, "multipart")
			return
		}
		_ = json.NewDecoder(part).Decode(&m)
		part, err = mr.NextPart()
		if err != nil {
			fail(w, 400, "multipart media")
			return
		}
		data, _ := io.ReadAll(part)
		base := file{}
		if id != "" {
			base = *s.files[id]
		}
		f := s.commit(id, s.meta(m, base), data)
		if id != "" {
			*f = s.meta(m, *f)
		}
		reply(w, 200, s.json(f))
	case "resumable":
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		s.nextID++
		sid := strconv.Itoa(s.nextID)
		s.uploads[sid] = &session{id: id, meta: s.meta(m, file{})}
		w.Header().Set("Location", "http://"+r.Host+"/session/"+sid)
		w.WriteHeader(200)
	default:
		fail(w, 400, "uploadType")
	}
}

func (s *Server) chunk(w http.ResponseWriter, r *http.Request, sid string) {
	u := s.uploads[sid]
	if u == nil {
		fail(w, 404, "session")
		return
	}
	body, _ := io.ReadAll(r.Body)
	cr := r.Header.Get("Content-Range") // "bytes a-b/total" or "bytes a-b/*" or "bytes */total"
	var total int64 = -1
	if i := strings.LastIndexByte(cr, '/'); i >= 0 && cr[i+1:] != "*" {
		total, _ = strconv.ParseInt(cr[i+1:], 10, 64)
	}
	u.buf = append(u.buf, body...)
	if total < 0 || int64(len(u.buf)) < total {
		if len(u.buf) > 0 {
			w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", len(u.buf)-1))
		}
		// The client sends X-GUploader-No-308, asking for 200 + override header.
		w.Header().Set("X-Http-Status-Code-Override", "308")
		w.WriteHeader(200)
		return
	}
	delete(s.uploads, sid)
	reply(w, 200, s.json(s.commit(u.id, u.meta, u.buf)))
}

func (s *Server) changes(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("pageToken")
	since, err := strconv.ParseInt(tok, 10, 64)
	if err != nil {
		fail(w, 400, "invalid pageToken")
		return
	}
	var ch []*file
	for _, f := range s.files {
		if f.seq > since && f.id != RootID {
			ch = append(ch, f)
		}
	}
	sort.Slice(ch, func(i, j int) bool { return ch[i].seq < ch[j].seq })
	vals := []any{}
	for _, f := range ch {
		vals = append(vals, map[string]any{"fileId": f.id, "removed": false, "file": s.json(f)})
	}
	reply(w, 200, map[string]any{"changes": vals, "newStartPageToken": strconv.FormatInt(s.seq, 10)})
}
