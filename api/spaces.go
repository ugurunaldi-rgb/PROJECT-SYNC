package api

import (
	"encoding/json"
	"net/http"
)

// getSpaces gives the spaces this user has joined from several clouds, or null
// if none was ever saved.
func (s *Server) getSpaces(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		fail(w, http.StatusBadRequest, "not a user session")
		return
	}
	saved, err := s.DB.Spaces(r.Context(), p.user.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	var out [][]string
	if saved != "" {
		if err := json.Unmarshal([]byte(saved), &out); err != nil {
			s.internal(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"spaces": out})
}

func (s *Server) putSpaces(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		fail(w, http.StatusBadRequest, "not a user session")
		return
	}
	var in struct {
		Spaces [][]string `json:"spaces"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	ok := len(in.Spaces) <= 20
	for _, space := range in.Spaces {
		ok = ok && len(space) <= 50
		for _, name := range space {
			ok = ok && len(name) <= 100
		}
	}
	if !ok {
		fail(w, http.StatusBadRequest, "spaces: at most 20, of at most 50 clouds")
		return
	}
	if in.Spaces == nil {
		in.Spaces = [][]string{}
	}
	b, err := json.Marshal(in.Spaces)
	if err == nil {
		err = s.DB.SetSpaces(r.Context(), p.user.ID, string(b))
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
