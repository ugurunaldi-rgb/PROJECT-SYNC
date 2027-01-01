// Package boxfake is an in-memory Box Content API 2.0 server covering what
// the box adapter uses: API under /2.0, uploads under /api/2.0.
package boxfake

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type node struct {
	id, typ, name, parent string
	data                  []byte
	etag                  int
	mod                   time.Time
}

type session struct {
	folder, name, file string
	size, partSize     int64
	data               []byte
}

type Server struct {
	*httptest.Server
	PartSize int64

	mu       sync.Mutex
	nodes    map[string]*node
	sessions map[string]*session
	next     int
}

// New starts a fake with an empty root folder "0", closed when t ends.
func New(t interface{ Cleanup(func()) }) *Server {
	s := &Server{PartSize: 64 << 10, nodes: map[string]*node{"0": {id: "0", typ: "folder", name: "All Files"}}, sessions: map[string]*session{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *Server) id() string { s.next++; return strconv.Itoa(1000 + s.next) }

// size is what a folder holds, at any depth.
func (s *Server) size(id string) (total int) {
	for _, k := range s.children(id) {
		if k.typ == "file" {
			total += len(k.data)
		} else {
			total += s.size(k.id)
		}
	}
	return total
}

func (s *Server) view(n *node) map[string]any {
	v := map[string]any{"type": n.typ, "id": n.id, "name": n.name, "etag": strconv.Itoa(n.etag), "modified_at": n.mod.UTC().Format(time.RFC3339)}
	if n.typ == "file" {
		sum := sha1.Sum(n.data)
		v["size"], v["sha1"] = len(n.data), hex.EncodeToString(sum[:])
	} else if n.id != "0" { // the root's size is left out: nothing relies on it
		v["size"] = s.size(n.id)
	}
	return v
}

func fail(w http.ResponseWriter, code int, c string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"type": "error", "code": c, "message": c})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) child(parent, name string) *node {
	for _, n := range s.nodes {
		if n.parent == parent && n.name == name && n.id != "0" {
			return n
		}
	}
	return nil
}

func (s *Server) children(parent string) []*node {
	var out []*node
	for _, n := range s.nodes {
		if n.parent == parent && n.id != "0" {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

func (s *Server) remove(id string) {
	for _, c := range s.children(id) {
		s.remove(c.id)
	}
	delete(s.nodes, id)
}

// write stores data as a new file or a new version; ifMatch is checked.
func (s *Server) write(w http.ResponseWriter, folder, name, fileID, ifMatch string, data []byte) {
	var n *node
	if fileID != "" {
		if n = s.nodes[fileID]; n == nil || n.typ != "file" {
			fail(w, 404, "not_found")
			return
		}
	} else {
		if p := s.nodes[folder]; p == nil || p.typ != "folder" {
			fail(w, 404, "not_found")
			return
		}
		if s.child(folder, name) != nil {
			fail(w, 409, "item_name_in_use")
			return
		}
		n = &node{id: s.id(), typ: "file", name: name, parent: folder}
		s.nodes[n.id] = n
	}
	if ifMatch != "" && ifMatch != strconv.Itoa(n.etag) {
		fail(w, 412, "precondition_failed")
		return
	}
	n.data, n.mod = data, time.Now()
	n.etag++
	reply(w, 201, map[string]any{"total_count": 1, "entries": []any{s.view(n)}})
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		fail(w, 401, "unauthorized")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	seg := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	upload := seg[0] == "api"
	if upload {
		seg = seg[1:]
	}
	if len(seg) < 2 || seg[0] != "2.0" {
		fail(w, 404, "not_found")
		return
	}
	seg = seg[1:]
	var in map[string]any
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	str := func(m map[string]any, k string) string { v, _ := m[k].(string); return v }
	parentID := func() string { p, _ := in["parent"].(map[string]any); return str(p, "id") }
	key := r.Method + " " + seg[0]
	if len(seg) > 2 {
		key += " _ " + strings.Join(seg[2:], " ")
	} else if len(seg) == 2 && (seg[1] == "content" || seg[1] == "upload_sessions") {
		key += " " + seg[1]
	} else if len(seg) == 2 {
		key += " _"
	}
	switch {
	case !upload && key == "GET users _":
		// space_used stays 0, as Box has been seen to answer
		reply(w, 200, map[string]any{"login": "fake@box.test", "space_amount": 1 << 30, "space_used": 0})
	case !upload && key == "GET folders _ items":
		if f := s.nodes[seg[1]]; f == nil || f.typ != "folder" {
			fail(w, 404, "not_found")
			return
		}
		kids := s.children(seg[1])
		off, _ := strconv.Atoi(r.URL.Query().Get("marker"))
		limit := 2 // tiny pages exercise the marker loop
		end := min(off+limit, len(kids))
		var entries []any
		for _, n := range kids[off:end] {
			entries = append(entries, s.view(n))
		}
		next := ""
		if end < len(kids) {
			next = strconv.Itoa(end)
		}
		reply(w, 200, map[string]any{"entries": entries, "next_marker": next})
	case !upload && key == "POST folders":
		pid, name := parentID(), str(in, "name")
		if p := s.nodes[pid]; p == nil || p.typ != "folder" {
			fail(w, 404, "not_found")
			return
		}
		if s.child(pid, name) != nil {
			fail(w, 409, "item_name_in_use")
			return
		}
		n := &node{id: s.id(), typ: "folder", name: name, parent: pid, mod: time.Now()}
		s.nodes[n.id] = n
		reply(w, 201, s.view(n))
	case !upload && key == "GET files _ content":
		n := s.nodes[seg[1]]
		if n == nil || n.typ != "file" {
			fail(w, 404, "not_found")
			return
		}
		data := n.data
		if rg := strings.TrimPrefix(r.Header.Get("Range"), "bytes="); rg != "" {
			a, b, _ := strings.Cut(rg, "-")
			start, _ := strconv.Atoi(a)
			end := len(data) - 1
			if b != "" {
				end, _ = strconv.Atoi(b)
			}
			data = data[min(start, len(data)):min(end+1, len(data))]
			w.WriteHeader(http.StatusPartialContent)
		}
		_, _ = w.Write(data)
	case !upload && key == "DELETE files _":
		n := s.nodes[seg[1]]
		if n == nil || n.typ != "file" {
			fail(w, 404, "not_found")
			return
		}
		if im := r.Header.Get("If-Match"); im != "" && im != strconv.Itoa(n.etag) {
			fail(w, 412, "precondition_failed")
			return
		}
		delete(s.nodes, n.id)
		w.WriteHeader(204)
	case !upload && key == "PUT files _":
		n := s.nodes[seg[1]]
		if n == nil || n.typ != "file" {
			fail(w, 404, "not_found")
			return
		}
		pid, name := cmp(parentID(), n.parent), cmp(str(in, "name"), n.name)
		if c := s.child(pid, name); c != nil && c != n {
			fail(w, 409, "item_name_in_use")
			return
		}
		n.parent, n.name = pid, name
		n.etag++
		reply(w, 200, s.view(n))
	case upload && key == "POST files content", upload && key == "POST files _ content":
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			fail(w, 400, "bad_request")
			return
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		var attrs map[string]any
		var data []byte
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				fail(w, 400, "bad_request")
				return
			}
			b, _ := io.ReadAll(p)
			if p.FormName() == "attributes" {
				if data != nil {
					fail(w, 400, "attributes_after_file")
					return
				}
				_ = json.Unmarshal(b, &attrs)
			} else {
				data = b
			}
		}
		if data == nil {
			data = []byte{}
		}
		p, _ := attrs["parent"].(map[string]any)
		fileID := ""
		if len(seg) == 3 {
			fileID = seg[1]
		}
		s.write(w, str(p, "id"), str(attrs, "name"), fileID, r.Header.Get("If-Match"), data)
	case upload && (key == "POST files upload_sessions" || key == "POST files _ upload_sessions"):
		size, _ := in["file_size"].(float64)
		ss := &session{folder: str(in, "folder_id"), name: str(in, "file_name"), size: int64(size), partSize: s.PartSize}
		if len(seg) == 3 {
			ss.file = seg[1]
		}
		id := "s" + s.id()
		s.sessions[id] = ss
		reply(w, 201, map[string]any{"id": id, "part_size": ss.partSize, "total_parts": (ss.size + ss.partSize - 1) / ss.partSize})
	default:
		s.sessionCall(w, r, seg, upload)
	}
}

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// sessionCall handles /files/upload_sessions/{id} part uploads and commit.
func (s *Server) sessionCall(w http.ResponseWriter, r *http.Request, seg []string, upload bool) {
	if !upload || len(seg) < 3 || seg[0] != "files" || seg[1] != "upload_sessions" {
		fail(w, 404, "not_found")
		return
	}
	ss := s.sessions[seg[2]]
	if ss == nil {
		fail(w, 404, "session_not_found")
		return
	}
	digest := func(b []byte) bool {
		sum := sha1.Sum(b)
		return r.Header.Get("Digest") == "sha="+base64.StdEncoding.EncodeToString(sum[:])
	}
	switch {
	case r.Method == http.MethodGet && len(seg) == 4 && seg[3] == "parts":
		n, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		entries := []map[string]any{}
		if a := int64(n) * ss.partSize; a < int64(len(ss.data)) {
			b := ss.data[a:min(a+ss.partSize, int64(len(ss.data)))]
			sum := sha1.Sum(b)
			entries = append(entries, map[string]any{"part_id": strconv.FormatInt(a, 16), "offset": a, "size": len(b),
				"sha1": hex.EncodeToString(sum[:])})
		}
		reply(w, 200, map[string]any{"entries": entries})
	case r.Method == http.MethodPut && len(seg) == 3:
		b, _ := io.ReadAll(r.Body)
		var a, z, total int64
		if _, err := fmt.Sscanf(r.Header.Get("Content-Range"), "bytes %d-%d/%d", &a, &z, &total); err != nil ||
			a != int64(len(ss.data)) || z-a+1 != int64(len(b)) || total != ss.size || !digest(b) ||
			(int64(len(b)) != ss.partSize && z+1 != total) {
			fail(w, 416, "range_or_digest_mismatch")
			return
		}
		ss.data = append(ss.data, b...)
		sum := sha1.Sum(b)
		reply(w, 200, map[string]any{"part": map[string]any{"part_id": strconv.FormatInt(a, 16), "offset": a, "size": len(b),
			"sha1": hex.EncodeToString(sum[:])}})
	case r.Method == http.MethodPost && len(seg) == 4 && seg[3] == "commit":
		if int64(len(ss.data)) != ss.size || !digest(ss.data) {
			fail(w, 400, "digest_mismatch")
			return
		}
		delete(s.sessions, seg[2])
		s.write(w, ss.folder, ss.name, ss.file, r.Header.Get("If-Match"), bytes.Clone(ss.data))
	case r.Method == http.MethodDelete && len(seg) == 3:
		delete(s.sessions, seg[2])
		w.WriteHeader(204)
	default:
		fail(w, 404, "not_found")
	}
}
