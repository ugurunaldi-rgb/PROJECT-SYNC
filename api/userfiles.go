package api

import (
	"encoding/json"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// mayRemove reports whether these items may leave a connection, and answers the
// request when not: the person needs the write right, the service needs a
// recycle bin, and no sync may carry the removal to another folder.
func (s *Server) mayRemove(w http.ResponseWriter, r *http.Request, name string, items []transfer.Item) bool {
	for _, it := range items {
		if _, ok := s.allowed(w, r, name, it.Path, pgstate.AccessWrite); !ok {
			return false
		}
	}
	c, err := s.DB.ConnectionByName(r.Context(), name)
	if !s.openOK(w, err) {
		return false
	}
	if !connections.Trashes(c.Kind) {
		fail(w, http.StatusBadRequest, "this cloud has no recycle bin, so nothing is removed from it")
		return false
	}
	for _, it := range items {
		synced, err := s.syncsDeletions(r.Context(), place{name, strings.Trim(it.Path, "/")}, it.Dir)
		if err != nil {
			s.internal(w, err)
			return false
		}
		if synced {
			fail(w, http.StatusConflict, "a sync carries deletions from this folder to another, so nothing was removed")
			return false
		}
	}
	return true
}

// deleteFiles puts files (not folders) in the cloud's recycle bin.
func (s *Server) deleteFiles(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct {
		Connection string   `json:"connection"`
		Paths      []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Paths) == 0 || len(in.Paths) > 100 {
		fail(w, http.StatusBadRequest, "give a connection and 1 to 100 files")
		return
	}
	items := make([]transfer.Item, len(in.Paths))
	for i, p := range in.Paths {
		items[i].Path = p
	}
	if !s.mayRemove(w, r, in.Connection, items) {
		return
	}
	files := make([]opened, len(in.Paths)) // all are found before any is removed
	for i, p := range in.Paths {
		o, ok := s.openFile(w, r, place{in.Connection, p}, pgstate.AccessWrite)
		if !ok {
			return
		}
		files[i] = o
	}
	deleted := 0
	for i, o := range files {
		if err := o.pr.Delete(r.Context(), o.rel, ""); err != nil {
			fail(w, http.StatusBadGateway, "deleted "+strconv.Itoa(deleted)+" of "+strconv.Itoa(len(files))+": "+err.Error())
			return
		}
		deleted++
		s.audit1(r, "file.delete", in.Connection+":/"+in.Paths[i])
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": deleted})
}

// makeFolder makes one empty folder.
func (s *Server) makeFolder(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct {
		Connection string `json:"connection"`
		Path       string `json:"path"` // the folder it is made in
		Name       string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	name, ok := cleanRel(strings.TrimSpace(in.Name))
	if !ok || strings.Contains(name, "/") {
		fail(w, http.StatusBadRequest, "invalid folder name")
		return
	}
	full := strings.Trim(path.Join(in.Path, name), "/")
	if _, ok := s.allowed(w, r, in.Connection, full, pgstate.AccessWrite); !ok {
		return
	}
	pr, rel, err := s.Conns.OpenAt(r.Context(), in.Connection, full)
	if !s.openOK(w, err) {
		return
	}
	mk, ok := pr.(provider.FolderMaker)
	if !ok {
		fail(w, http.StatusBadRequest, "folders cannot be made in this cloud; they appear when a file is put in them")
		return
	}
	if !s.openOK(w, mk.MakeFolder(r.Context(), rel)) {
		return
	}
	s.audit1(r, "folder.create", in.Connection+":/"+full)
	writeJSON(w, http.StatusCreated, map[string]string{"path": full})
}
