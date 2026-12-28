package api

import (
	"errors"
	"net/http"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Google Photos is picked in Google's own page:
//
//	POST /api/v1/connections/{name}/picker   start a pick; answers its address
//	GET  /api/v1/connections/{name}/picker   has the person finished?
//
// What was picked is then browsed and copied like a folder.

func (s *Server) pickStart(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.allowed(w, r, name, "", pgstate.AccessRead); !ok {
		return
	}
	// A running copy reads the pick it started with.
	busy, err := s.DB.Copying(r.Context(), name)
	if err != nil {
		s.internal(w, err)
		return
	}
	if busy {
		fail(w, http.StatusConflict, "a copy from this cloud is still running; pick again when it has finished")
		return
	}
	u, err := s.Conns.PickPhotos(r.Context(), name)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, "not a Google Photos connection")
	case err != nil:
		s.internal(w, err)
	default:
		writeJSON(w, 200, map[string]string{"url": u})
	}
}

func (s *Server) pickState(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.allowed(w, r, name, "", pgstate.AccessRead); !ok {
		return
	}
	picked, err := s.Conns.PhotosPicked(r.Context(), name)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, "not a Google Photos connection")
	case err != nil:
		s.internal(w, err)
	default:
		writeJSON(w, 200, map[string]bool{"picked": picked})
	}
}
