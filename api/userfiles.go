package api

import (
	"encoding/json"
	"errors"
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
// recycle bin unless the person asked to delete for good, and no sync may carry
// the removal to another folder.
func (s *Server) mayRemove(w http.ResponseWriter, r *http.Request, name string, items []transfer.Item, forever bool) bool {
	for _, it := range items {
		if _, ok := s.allowed(w, r, name, it.Path, pgstate.AccessWrite); !ok {
			return false
		}
	}
	c, err := s.DB.ConnectionByName(r.Context(), name)
	if !s.openOK(w, err) {
		return false
	}
	if c.Kind == connections.GPhotosOAuth {
		fail(w, http.StatusBadRequest, "Google does not let other apps delete photos")
		return false
	}
	if !forever && !connections.Trashes(c.Kind) {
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

// deleteFiles puts files, and folders with what is in them, in the cloud's
// recycle bin. Where there is none it removes them only if told "forever".
func (s *Server) deleteFiles(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct {
		Connection string   `json:"connection"`
		Paths      []string `json:"paths"`
		Folders    []string `json:"folders"`
		Forever    bool     `json:"forever"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Paths)+len(in.Folders) == 0 || len(in.Paths)+len(in.Folders) > 100 {
		fail(w, http.StatusBadRequest, "give a connection and 1 to 100 files or folders")
		return
	}
	var items []transfer.Item
	for _, p := range in.Paths {
		items = append(items, transfer.Item{Path: p})
	}
	for i, p := range in.Folders {
		// never the whole cloud, and no ".." on the way
		clean, ok := cleanRel(strings.Trim(p, "/"))
		if !ok || clean == "." {
			fail(w, http.StatusBadRequest, "invalid folder")
			return
		}
		in.Folders[i] = clean
		items = append(items, transfer.Item{Path: clean, Dir: true})
	}
	if !s.mayRemove(w, r, in.Connection, items, in.Forever) {
		return
	}
	type gone struct {
		name, action string
		remove       func() error
	}
	var list []gone // all are found before any is removed
	for _, p := range in.Paths {
		if _, ok := s.allowed(w, r, in.Connection, p, pgstate.AccessWrite); !ok {
			return
		}
		pr, rel, err := s.Conns.OpenAt(r.Context(), in.Connection, p)
		if !s.openOK(w, err) {
			return
		}
		o, err := pr.Stat(r.Context(), rel)
		if err == nil && o.IsDir {
			fail(w, http.StatusNotFound, "file not found")
			return
		}
		// what is already gone is what was asked for
		missing := errors.Is(err, provider.ErrNotFound)
		if !missing && !s.openOK(w, err) {
			return
		}
		connections.ShowNative(pr)
		list = append(list, gone{p, "file.delete", func() error {
			if missing {
				return provider.ErrNotFound
			}
			return pr.Delete(r.Context(), rel, "")
		}})
	}
	for _, p := range in.Folders {
		a, ok, err := s.right(r, in.Connection)
		if err != nil {
			s.internal(w, err)
			return
		}
		pr, rel, err := s.Conns.OpenAt(r.Context(), in.Connection, p)
		if !s.openOK(w, err) {
			return
		}
		fr, bin := pr.(provider.FolderRemover)
		// not the folder a person is limited to, and not a cloud's own top
		if !bin && !in.Forever || strings.Trim(rel, "/") == "" || ok && strings.Trim(a.Root, "/") == p {
			fail(w, http.StatusBadRequest, "this folder cannot be deleted")
			return
		}
		list = append(list, gone{p, "folder.delete", func() error {
			if bin {
				return fr.RemoveFolder(r.Context(), rel)
			}
			return provider.Erase(r.Context(), pr, rel)
		}})
	}
	deleted := 0
	for _, g := range list {
		if err := g.remove(); errors.Is(err, provider.ErrNotFound) {
			deleted++
			continue
		} else if err != nil {
			fail(w, http.StatusBadGateway, "deleted "+strconv.Itoa(deleted)+" of "+strconv.Itoa(len(list))+": "+err.Error())
			return
		}
		deleted++
		s.audit1(r, g.action, in.Connection+":/"+g.name)
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": deleted})
}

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
