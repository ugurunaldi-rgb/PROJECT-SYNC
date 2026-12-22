// Package dropboxfake is an in-memory Dropbox API v2 server covering what the
// dropbox adapter uses (one server serves both the API and content hosts).
package dropboxfake

import (
	"bytes"
	"crypto/sha256"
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
	"time"
)

type file struct {
	display, id, rev string
	data             []byte
	mod              time.Time
}

type change struct {
	seq  int
	meta map[string]any
	path string // lower
}

type Server struct {
	*httptest.Server
	mu       sync.Mutex
	files    map[string]*file // by lower-case path
	log      []change
	seq, ids int
	sessions map[string][]byte
}

// New starts a fake server closed when t ends.
func New(t interface{ Cleanup(func()) }) *Server {
	s := &Server{files: map[string]*file{}, sessions: map[string][]byte{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// ContentHash is Dropbox's content_hash of b.
func ContentHash(b []byte) string {
	var all []byte
	for len(b) > 0 || all == nil {
		n := min(len(b), 4<<20)
		h := sha256.Sum256(b[:n])
		all = append(all, h[:]...)
		b = b[n:]
		if len(b) == 0 {
			break
		}
	}
	h := sha256.Sum256(all)
	return hex.EncodeToString(h[:])
}

func (s *Server) fileMeta(f *file) map[string]any {
	name := f.display[strings.LastIndexByte(f.display, '/')+1:]
	return map[string]any{".tag": "file", "id": f.id, "name": name, "path_display": f.display, "path_lower": strings.ToLower(f.display),
		"rev": f.rev, "size": len(f.data), "server_modified": f.mod.UTC().Format(time.RFC3339), "content_hash": ContentHash(f.data)}
}

func folderMeta(display string) map[string]any {
	return map[string]any{".tag": "folder", "name": display[strings.LastIndexByte(display, '/')+1:], "path_display": display, "path_lower": strings.ToLower(display)}
}

func fail(w http.ResponseWriter, code int, summary string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error_summary": summary})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// folders returns the display paths of folders under dir (lower, "" = root).
func (s *Server) folders() map[string]string {
	out := map[string]string{}
	for _, f := range s.files {
		d := f.display
		for i := strings.LastIndexByte(d, '/'); i > 0; i = strings.LastIndexByte(d, '/') {
			d = d[:i]
			out[strings.ToLower(d)] = d
		}
	}
	return out
}

func under(p, dir string, recursive bool) bool {
	if !strings.HasPrefix(p, dir+"/") {
		return false
	}
	return recursive || !strings.Contains(p[len(dir)+1:], "/")
}

func (s *Server) record(lower string, m map[string]any) {
	s.seq++
	s.log = append(s.log, change{seq: s.seq, meta: m, path: lower})
}

func (s *Server) put(display string, data []byte, mode any) (*file, string) {
	lower := strings.ToLower(display)
	cur := s.files[lower]
	if m, ok := mode.(map[string]any); ok && m[".tag"] == "update" {
		if cur == nil || cur.rev != m["update"] {
			return nil, "path/conflict/file/"
		}
	}
	if _, isDir := s.folders()[lower]; isDir {
		return nil, "path/conflict/folder/"
	}
	s.ids++
	f := &file{display: display, data: data, mod: time.Now(), rev: fmt.Sprintf("%09x", s.ids)}
	if cur != nil {
		f.id = cur.id
	} else {
		f.id = fmt.Sprintf("id:%d", s.ids)
	}
	s.files[lower] = f
	s.record(lower, s.fileMeta(f))
	return f, ""
}

func (s *Server) listing(dir string, recursive bool) []map[string]any {
	var keys []string
	for k := range s.files {
		if under(k, dir, recursive) {
			keys = append(keys, k)
		}
	}
	folders := s.folders()
	for k := range folders {
		if under(k, dir, recursive) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		if f := s.files[k]; f != nil {
			out = append(out, s.fileMeta(f))
		} else {
			out = append(out, folderMeta(folders[k]))
		}
	}
	return out
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		fail(w, http.StatusUnauthorized, "invalid_access_token/")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var in map[string]any
	var body []byte
	if a := r.Header.Get("Dropbox-API-Arg"); a != "" {
		if err := json.Unmarshal([]byte(a), &in); err != nil {
			fail(w, http.StatusBadRequest, "bad arg")
			return
		}
		body, _ = io.ReadAll(r.Body)
	} else if r.ContentLength != 0 {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	str := func(k string) string { v, _ := in[k].(string); return v }
	path := strings.ToLower(str("path"))
	switch strings.TrimPrefix(r.URL.Path, "/2") {
	case "/users/get_current_account":
		reply(w, map[string]string{"email": "fake@dropbox.test"})
	case "/files/list_folder", "/files/list_folder/get_latest_cursor":
		rec, _ := in["recursive"].(bool)
		if path != "" {
			if _, ok := s.folders()[path]; !ok {
				if s.files[path] != nil {
					fail(w, http.StatusConflict, "path/not_folder/")
				} else {
					fail(w, http.StatusConflict, "path/not_found/")
				}
				return
			}
		}
		base := fmt.Sprintf("%s|%t|%d", path, rec, s.seq)
		if strings.HasSuffix(r.URL.Path, "get_latest_cursor") {
			reply(w, map[string]string{"cursor": "C|" + base})
			return
		}
		limit := 2000
		if l, ok := in["limit"].(float64); ok && l > 0 {
			limit = int(l)
		}
		s.page(w, s.listing(path, rec), 0, limit, base)
	case "/files/list_folder/continue":
		parts := strings.Split(str("cursor"), "|")
		if len(parts) < 4 {
			fail(w, http.StatusConflict, "reset/")
			return
		}
		dir, rec := parts[1], parts[2] == "true"
		seq, _ := strconv.Atoi(parts[3])
		if parts[0] == "L" && len(parts) == 6 {
			off, _ := strconv.Atoi(parts[4])
			limit, _ := strconv.Atoi(parts[5])
			s.page(w, s.listing(dir, rec), off, limit, strings.Join(parts[1:4], "|"))
			return
		}
		var out []map[string]any
		for _, c := range s.log {
			if c.seq > seq && (dir == "" && (rec || !strings.Contains(c.path[1:], "/")) || under(c.path, dir, rec)) {
				out = append(out, c.meta)
			}
		}
		reply(w, map[string]any{"entries": out, "cursor": fmt.Sprintf("C|%s|%t|%d", dir, rec, s.seq), "has_more": false})
	case "/files/search_v2":
		var out []any
		q, _ := in["query"].(string)
		for _, f := range s.files {
			m := s.fileMeta(f)
			if name, _ := m["name"].(string); strings.Contains(strings.ToLower(name), strings.ToLower(q)) {
				out = append(out, map[string]any{"metadata": map[string]any{".tag": "metadata", "metadata": m}})
			}
		}
		reply(w, map[string]any{"matches": out, "has_more": false, "cursor": "s"})
	case "/files/get_metadata":
		if f := s.files[path]; f != nil {
			reply(w, s.fileMeta(f))
		} else if d, ok := s.folders()[path]; ok {
			reply(w, folderMeta(d))
		} else {
			fail(w, http.StatusConflict, "path/not_found/")
		}
	case "/files/delete_v2":
		f := s.files[path]
		if f == nil {
			d, ok := s.folders()[path]
			if !ok {
				fail(w, http.StatusConflict, "path_lookup/not_found/")
				return
			}
			for k := range s.files {
				if under(k, path, true) {
					delete(s.files, k)
				}
			}
			m := map[string]any{".tag": "deleted", "name": d[strings.LastIndexByte(d, '/')+1:], "path_display": d, "path_lower": path}
			s.record(path, m)
			reply(w, map[string]any{"metadata": folderMeta(d)})
			return
		}
		if pr := str("parent_rev"); pr != "" && pr != f.rev {
			fail(w, http.StatusConflict, "path_lookup/conflict/")
			return
		}
		delete(s.files, path)
		m := s.fileMeta(f)
		s.record(path, map[string]any{".tag": "deleted", "name": m["name"], "path_display": f.display, "path_lower": path})
		reply(w, map[string]any{"metadata": m})
	case "/files/move_v2":
		from := strings.ToLower(str("from_path"))
		f := s.files[from]
		if f == nil {
			fail(w, http.StatusConflict, "from_lookup/not_found/")
			return
		}
		if s.files[strings.ToLower(str("to_path"))] != nil {
			fail(w, http.StatusConflict, "to/conflict/file/")
			return
		}
		delete(s.files, from)
		s.record(from, map[string]any{".tag": "deleted", "name": "", "path_display": f.display, "path_lower": from})
		nf, _ := s.put(str("to_path"), f.data, "overwrite")
		reply(w, map[string]any{"metadata": s.fileMeta(nf)})
	case "/files/download":
		f := s.files[path]
		if f == nil {
			fail(w, http.StatusConflict, "path/not_found/")
			return
		}
		mb, _ := json.Marshal(s.fileMeta(f))
		w.Header().Set("Dropbox-API-Result", string(mb))
		data := f.data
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
	case "/files/upload":
		f, conflict := s.put(str("path"), body, in["mode"])
		if conflict != "" {
			fail(w, http.StatusConflict, "path/"+conflict)
			return
		}
		reply(w, s.fileMeta(f))
	case "/files/upload_session/start":
		s.ids++
		id := fmt.Sprintf("sess%d", s.ids)
		s.sessions[id] = body
		reply(w, map[string]string{"session_id": id})
	case "/files/upload_session/append_v2", "/files/upload_session/finish":
		cur, _ := in["cursor"].(map[string]any)
		id, _ := cur["session_id"].(string)
		off, _ := cur["offset"].(float64)
		buf, ok := s.sessions[id]
		if !ok || int(off) != len(buf) {
			fail(w, http.StatusConflict, "lookup_failed/incorrect_offset/")
			return
		}
		buf = append(buf, body...)
		s.sessions[id] = buf
		if strings.HasSuffix(r.URL.Path, "append_v2") {
			reply(w, nil)
			return
		}
		delete(s.sessions, id)
		commit, _ := in["commit"].(map[string]any)
		p, _ := commit["path"].(string)
		f, conflict := s.put(p, bytes.Clone(buf), commit["mode"])
		if conflict != "" {
			fail(w, http.StatusConflict, "path/"+conflict)
			return
		}
		reply(w, s.fileMeta(f))
	default:
		fail(w, http.StatusNotFound, "unknown endpoint "+r.URL.Path)
	}
}

func (s *Server) page(w http.ResponseWriter, all []map[string]any, off, limit int, base string) {
	end := min(off+limit, len(all))
	more := end < len(all)
	cursor := "C|" + base
	if more {
		cursor = fmt.Sprintf("L|%s|%d|%d", base, end, limit)
	}
	reply(w, map[string]any{"entries": all[min(off, len(all)):end], "cursor": cursor, "has_more": more})
}
