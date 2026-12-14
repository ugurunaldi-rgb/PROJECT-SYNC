package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// File browser and drag-and-drop transfers:
//
//	GET  /api/v1/connections/{name}/browse?path=   one folder level
//	GET  /api/v1/transfers                         latest transfers with progress
//	POST /api/v1/transfers                         start one (transfer.Request)
//	POST /api/v1/transfers/{id}/cancel             stop it

func (s *Server) browse(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	p := r.URL.Query().Get("path")
	entries, err := s.Conns.Browse(r.Context(), r.PathValue("name"), p)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusBadGateway, err.Error())
	default:
		writeJSON(w, 200, map[string]any{"path": p, "entries": entries})
	}
}

func (s *Server) transfers(w http.ResponseWriter) bool {
	if s.Transfers == nil {
		fail(w, http.StatusServiceUnavailable, "transfers are disabled (stored connections are off)")
		return false
	}
	return true
}

func (s *Server) listTransfers(w http.ResponseWriter, r *http.Request) {
	if !s.transfers(w) {
		return
	}
	writeJSON(w, 200, map[string]any{"transfers": s.Transfers.List()})
}

func (s *Server) startTransfer(w http.ResponseWriter, r *http.Request) {
	if !s.transfers(w) {
		return
	}
	var in transfer.Request
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	st, err := s.Transfers.Start(r.Context(), in, actorOf(r))
	switch {
	case errors.Is(err, transfer.ErrBadRequest), errors.Is(err, connections.ErrNeedFolder):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusBadGateway, err.Error())
	default:
		s.audit1(r, "transfer.start", in.SrcConn+" -> "+in.DstConn+":/"+in.DstPath)
		writeJSON(w, http.StatusAccepted, st)
	}
}

func (s *Server) cancelTransfer(w http.ResponseWriter, r *http.Request) {
	if !s.transfers(w) {
		return
	}
	if !s.Transfers.Cancel(r.PathValue("id")) {
		fail(w, http.StatusNotFound, "no such transfer")
		return
	}
	s.audit1(r, "transfer.cancel", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}
