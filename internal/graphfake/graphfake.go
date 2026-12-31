// Package graphfake is a small in-memory Microsoft Graph drive (OneDrive) for
// tests: path addressing, children paging, content redirects, upload sessions,
// conditional requests, move and the delta feed.
package graphfake

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const Token = "test-token"

type node struct {
	id, name, parent string
	dir, deleted     bool
	data             []byte
	ver, seq         int64
	mod              time.Time
}

type Server struct {
	URL      string          // drive URL, e.g. http://127.0.0.1:1234/v1.0/me/drive
	PageSize int             // children page size (small by default to exercise paging)
	Links    map[string]bool // items with an open "anyone" link

	mu      sync.Mutex
	nodes   map[string]*node
	seq     int64
	nextID  int
	uploads map[string]*upload
	srv     *httptest.Server
}

type upload struct {
	path []string
	buf  []byte
}

func New(t testing.TB) *Server {
	s := &Server{PageSize: 2, Links: map[string]bool{}, nodes: map[string]*node{"root": {id: "root", dir: true}}, uploads: map[string]*upload{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL + "/v1.0/me/drive"
	return s
}

// ---- tree helpers (caller holds mu) ----

func (s *Server) child(parent, name string) *node {
	for _, n := range s.nodes {
		if n.parent == parent && n.name == name && !n.deleted {
			return n
		}
	}
	return nil
}

func (s *Server) lookup(parts []string) *node {
	n := s.nodes["root"]
	for _, p := range parts {
		if n = s.child(n.id, p); n == nil {
			return nil
		}
	}
	return n
}

func (s *Server) touch(n *node) {
	s.seq++
	n.seq, n.mod = s.seq, time.Now().UTC()
	n.ver++
}

func (s *Server) newNode(parent, name string, dir bool) *node {
	s.nextID++
	n := &node{id: fmt.Sprintf("ID%d", s.nextID), name: name, parent: parent, dir: dir}
	s.nodes[n.id] = n
	s.touch(n)
	return n
}

func (s *Server) mkdirs(parts []string) *node {
	n := s.nodes["root"]
	for _, p := range parts {
		c := s.child(n.id, p)
		if c == nil {
			c = s.newNode(n.id, p, true)
		}
		n = c
	}
	return n
}

func (s *Server) remove(n *node) {
	n.deleted = true
	s.touch(n)
	for _, c := range s.nodes {
		if c.parent == n.id && !c.deleted {
			s.remove(c)
		}
	}
}

func (s *Server) pathOf(n *node) string {
	var parts []string
	for n.parent != "" {
		parts = append([]string{n.name}, parts...)
		n = s.nodes[n.parent]
	}
	return strings.Join(parts, "/")
}

func etag(n *node) string { return fmt.Sprintf(`"{%s},%d"`, n.id, n.ver) }

func (s *Server) json(n *node) map[string]any {
	m := map[string]any{"id": n.id, "name": n.name, "eTag": etag(n),
		"lastModifiedDateTime": n.mod.Format(time.RFC3339Nano)}
	if n.id == "root" {
		m["root"] = map[string]any{}
	} else {
		dir := s.pathOf(s.nodes[n.parent])
		pp := "/drive/root:"
		if dir != "" {
			pp += "/" + dir
		}
		m["parentReference"] = map[string]any{"id": n.parent, "path": pp}
	}
	switch {
	case n.deleted:
		m["deleted"] = map[string]any{}
		delete(m, "parentReference") // Graph often omits it for deleted items
	case n.dir:
		m["folder"] = map[string]any{}
	default:
		sum := sha1.Sum(n.data)
		m["size"] = len(n.data)
		m["file"] = map[string]any{"hashes": map[string]any{"sha1Hash": strings.ToUpper(hex.EncodeToString(sum[:]))}}
	}
	return m
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, c string) {
	reply(w, code, map[string]any{"error": map[string]any{"code": c}})
}

// ---- HTTP ----

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/dl/"): // pre-authenticated download URL
		s.download(w, r, strings.TrimPrefix(p, "/dl/"))
		return
	case strings.HasPrefix(p, "/upload/"):
		s.uploadChunk(w, r, strings.TrimPrefix(p, "/upload/"))
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Token {
		fail(w, http.StatusUnauthorized, "InvalidAuthenticationToken")
		return
	}
	p = strings.TrimPrefix(p, "/v1.0/me/drive")
	switch {
	case p == "/root":
		reply(w, 200, s.json(s.nodes["root"]))
	case p == "/root/children":
		s.children(w, r, s.nodes["root"])
	case p == "/root/delta":
		s.delta(w, r)
	case strings.HasPrefix(p, "/root/search(q='"):
		s.search(w, strings.TrimSuffix(strings.TrimPrefix(p, "/root/search(q='"), "')"))
	case strings.HasPrefix(p, "/items/") && strings.HasSuffix(p, "/createLink"):
		n := s.nodes[strings.TrimSuffix(strings.TrimPrefix(p, "/items/"), "/createLink")]
		if n == nil || n.deleted {
			fail(w, 404, "itemNotFound")
			return
		}
		s.Links[n.id] = true
		reply(w, 201, map[string]any{"id": "perm1", "link": map[string]any{"webUrl": "https://1drv.example/" + n.id}})
	case strings.HasPrefix(p, "/items/") && strings.HasSuffix(p, "/permissions/perm1") && r.Method == http.MethodDelete:
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/items/"), "/permissions/perm1")
		if !s.Links[id] {
			fail(w, 404, "itemNotFound")
			return
		}
		delete(s.Links, id)
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(p, "/items/") && !strings.Contains(p[len("/items/"):], "/"):
		n := s.nodes[p[len("/items/"):]]
		if n == nil || n.deleted {
			fail(w, 404, "itemNotFound")
			return
		}
		reply(w, 200, s.json(n))
	case strings.HasPrefix(p, "/items/") && strings.HasSuffix(p, "/children"):
		n := s.nodes[strings.TrimSuffix(strings.TrimPrefix(p, "/items/"), "/children")]
		if n == nil || n.deleted {
			fail(w, 404, "itemNotFound")
			return
		}
		s.children(w, r, n)
	case strings.HasPrefix(p, "/root:/"):
		rest := strings.TrimPrefix(p, "/root:/")
		i := strings.Index(rest, ":")
		if i < 0 {
			fail(w, 400, "invalidRequest")
			return
		}
		s.byPath(w, r, strings.Split(rest[:i], "/"), rest[i+1:])
	default:
		fail(w, 404, "notFound")
	}
}

// search answers like Graph: matches anywhere in the drive, some for other
// reasons than their name, and without the items' paths.
func (s *Server) search(w http.ResponseWriter, q string) {
	q = strings.ToLower(strings.ReplaceAll(q, "''", "'"))
	vals := []any{}
	for _, n := range s.nodes {
		if n.id == "root" || n.deleted || !strings.Contains(strings.ToLower(n.name), q) && !strings.Contains(string(n.data), q) {
			continue
		}
		m := s.json(n)
		delete(m, "parentReference")
		vals = append(vals, m)
	}
	reply(w, 200, map[string]any{"value": vals})
}

func (s *Server) children(w http.ResponseWriter, r *http.Request, n *node) {
	if r.Method == http.MethodPost {
		var in struct {
			Name     string `json:"name"`
			Behavior string `json:"@microsoft.graph.conflictBehavior"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if s.child(n.id, in.Name) != nil {
			fail(w, http.StatusConflict, "nameAlreadyExists")
			return
		}
		reply(w, 201, s.json(s.newNode(n.id, in.Name, true)))
		return
	}
	var kids []*node
	for _, c := range s.nodes {
		if c.parent == n.id && !c.deleted {
			kids = append(kids, c)
		}
	}
	sort.Slice(kids, func(i, j int) bool { return kids[i].name < kids[j].name })
	skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
	end := min(skip+s.PageSize, len(kids))
	var vals []any
	for _, c := range kids[min(skip, end):end] {
		vals = append(vals, s.json(c))
	}
	out := map[string]any{"value": vals}
	if end < len(kids) {
		q := r.URL.Query()
		q.Set("skip", strconv.Itoa(end))
		out["@odata.nextLink"] = "http://" + r.Host + r.URL.Path + "?" + q.Encode()
	}
	reply(w, 200, out)
}

func (s *Server) byPath(w http.ResponseWriter, r *http.Request, parts []string, suffix string) {
	n := s.lookup(parts)
	if m := r.Header.Get("If-Match"); m != "" && (n == nil || etag(n) != m) {
		fail(w, http.StatusPreconditionFailed, "preconditionFailed")
		return
	}
	switch {
	case suffix == "/content" && r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		code := 200
		if n == nil {
			n, code = s.newNode(s.mkdirs(parts[:len(parts)-1]).id, parts[len(parts)-1], false), 201
		}
		n.data = body
		s.touch(n)
		reply(w, code, s.json(n))
		return
	case suffix == "/createUploadSession" && r.Method == http.MethodPost:
		s.nextID++
		id := strconv.Itoa(s.nextID)
		s.uploads[id] = &upload{path: parts}
		reply(w, 200, map[string]any{"uploadUrl": "http://" + r.Host + "/upload/" + id})
		return
	}
	if n == nil || n.dir && suffix == "/content" {
		fail(w, 404, "itemNotFound")
		return
	}
	switch {
	case suffix == "/children":
		s.children(w, r, n)
	case suffix == "/content" && r.Method == http.MethodGet:
		http.Redirect(w, r, fmt.Sprintf("http://%s/dl/%s", r.Host, n.id), http.StatusFound)
	case suffix == "" && r.Method == http.MethodGet:
		reply(w, 200, s.json(n))
	case suffix == "" && r.Method == http.MethodDelete:
		s.remove(n)
		w.WriteHeader(http.StatusNoContent)
	case suffix == "" && r.Method == http.MethodPatch:
		var in struct {
			Name   string `json:"name"`
			Parent struct {
				ID string `json:"id"`
			} `json:"parentReference"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if p := s.nodes[in.Parent.ID]; p == nil || !p.dir || p.deleted {
			fail(w, 400, "invalidRequest")
			return
		}
		if old := s.child(in.Parent.ID, in.Name); old != nil && old != n {
			s.remove(old)
		}
		n.parent, n.name = in.Parent.ID, in.Name
		s.touch(n)
		reply(w, 200, s.json(n))
	default:
		fail(w, http.StatusMethodNotAllowed, "notSupported")
	}
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, id string) {
	n := s.nodes[id]
	if n == nil || n.deleted {
		fail(w, 404, "itemNotFound")
		return
	}
	http.ServeContent(w, r, n.name, n.mod, bytes.NewReader(n.data))
}

func (s *Server) uploadChunk(w http.ResponseWriter, r *http.Request, id string) {
	u := s.uploads[id]
	if u == nil {
		fail(w, 404, "itemNotFound")
		return
	}
	if r.Method == http.MethodDelete {
		delete(s.uploads, id)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodGet {
		reply(w, 200, map[string]any{"nextExpectedRanges": []string{fmt.Sprintf("%d-", len(u.buf))}})
		return
	}
	if r.Header.Get("Authorization") != "" {
		fail(w, 401, "unauthenticated") // upload URLs must be called without auth
		return
	}
	var start, end, total int64
	if _, err := fmt.Sscanf(r.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total); err != nil ||
		start != int64(len(u.buf)) {
		fail(w, 416, "invalidRange")
		return
	}
	body, _ := io.ReadAll(r.Body)
	if int64(len(body)) != end-start+1 || (end+1 < total && len(body)%(320<<10) != 0) {
		fail(w, 400, "invalidChunk")
		return
	}
	u.buf = append(u.buf, body...)
	if int64(len(u.buf)) < total {
		reply(w, 202, map[string]any{"nextExpectedRanges": []string{fmt.Sprintf("%d-", len(u.buf))}})
		return
	}
	delete(s.uploads, id)
	n := s.lookup(u.path)
	if n == nil {
		n = s.newNode(s.mkdirs(u.path[:len(u.path)-1]).id, u.path[len(u.path)-1], false)
	}
	n.data = u.buf
	s.touch(n)
	reply(w, 201, s.json(n))
}

// delta: token "gone" answers 410 (resync required); otherwise returns every
// item changed after the token's sequence number, two per page.
func (s *Server) delta(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("token")
	if tok == "gone" {
		fail(w, http.StatusGone, "resyncRequired")
		return
	}
	if tok == "latest" {
		reply(w, 200, map[string]any{"value": []any{}, "@odata.deltaLink": fmt.Sprintf("http://%s%s?token=%d", r.Host, r.URL.Path, s.seq)})
		return
	}
	since, _ := strconv.ParseInt(tok, 10, 64)
	var changed []*node
	for _, n := range s.nodes {
		if n.seq > since && (since > 0 || !n.deleted) {
			changed = append(changed, n)
		}
	}
	sort.Slice(changed, func(i, j int) bool { return changed[i].seq < changed[j].seq })
	skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
	end := min(skip+2, len(changed))
	var vals []any
	for _, n := range changed[min(skip, end):end] {
		vals = append(vals, s.json(n))
	}
	out := map[string]any{"value": vals}
	base := "http://" + r.Host + r.URL.Path
	if end < len(changed) {
		out["@odata.nextLink"] = fmt.Sprintf("%s?token=%d&skip=%d", base, since, end)
	} else {
		out["@odata.deltaLink"] = fmt.Sprintf("%s?token=%d", base, s.seq)
	}
	reply(w, 200, out)
}
