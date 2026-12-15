package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Sizes for the file browser's hover tooltips:
//
//	GET /api/v1/connections/{name}/quota         account storage use {used, total}; 204 when not reported
//	GET /api/v1/connections/{name}/size?path=    files under a folder {bytes, files, complete}

func (s *Server) quota(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	name := r.PathValue("name")
	if _, ok, err := s.right(r, name); err != nil || !ok { // any access, even a limited folder
		if err != nil {
			s.internal(w, err)
		} else {
			fail(w, http.StatusForbidden, errNoAccess.Error())
		}
		return
	}
	q, err := s.Conns.Quota(r.Context(), name)
	switch {
	case errors.Is(err, connections.ErrNoQuota):
		w.WriteHeader(http.StatusNoContent)
	case s.openOK(w, err):
		writeJSON(w, 200, q)
	}
}

func (s *Server) folderSize(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	name, p := r.PathValue("name"), strings.Trim(r.URL.Query().Get("path"), "/")
	if _, ok := s.allowed(w, r, name, p, pgstate.AccessRead); !ok {
		return
	}
	n, err := s.Conns.Size(r.Context(), name, p)
	if s.openOK(w, err) {
		writeJSON(w, 200, n)
	}
}
