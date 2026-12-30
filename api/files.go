package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// File browser and drag-and-drop transfers:
//
//	GET  /api/v1/connections/{name}/browse?path=   one folder level
//	GET  /api/v1/connections/{name}/space          account quota (used/total)
//	GET  /api/v1/connections/{name}/size?path=     total size of a folder
//	GET  /api/v1/transfers                         latest transfers with progress
//	POST /api/v1/transfers                         start one (transfer.Request)
//	POST /api/v1/transfers/{id}/cancel             stop it

func (s *Server) browse(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	name, p := r.PathValue("name"), r.URL.Query().Get("path")
	a, ok, err := s.right(r, name)
	if err != nil {
		s.internal(w, err)
		return
	}
	if ok && p == "" {
		p = a.Root // a limited user starts in their folder
	}
	if !ok || !within(a.Root, p) {
		fail(w, http.StatusForbidden, errNoAccess.Error())
		return
	}
	entries, err := s.Conns.Browse(r.Context(), name, p)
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
	org, admin := pgstate.OrgOf(r.Context()), isAdmin(r)
	list := s.Transfers.List()
	mine := list[:0]
	for _, t := range list { // the caller's org; non-admins see only their own
		if t.Request.Org == org && (admin || t.By == actorOf(r)) {
			mine = append(mine, t)
		}
	}
	list = mine
	writeJSON(w, 200, map[string]any{"transfers": list})
}

// transferClashes lists the names a transfer would find taken, to ask about.
func (s *Server) transferClashes(w http.ResponseWriter, r *http.Request) {
	if !s.transfers(w) {
		return
	}
	var in transfer.Request
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	in.Org = pgstate.OrgOf(r.Context())
	if _, ok := s.allowed(w, r, in.DstConn, in.DstPath, pgstate.AccessRead); !ok {
		return
	}
	for _, it := range in.Items {
		if _, ok := s.allowed(w, r, in.SrcConn, it.Path, pgstate.AccessRead); !ok {
			return
		}
	}
	list, err := s.Transfers.Clashes(r.Context(), in)
	switch {
	case errors.Is(err, transfer.ErrBadRequest), errors.Is(err, connections.ErrNeedFolder):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusBadGateway, err.Error())
	default:
		writeJSON(w, 200, map[string]any{"names": list})
	}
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
	in.Org = pgstate.OrgOf(r.Context())
	a, ok := s.allowed(w, r, in.DstConn, in.DstPath, pgstate.AccessWrite)
	if !ok {
		return
	}
	in.HideSpace = a.Root != ""
	for _, it := range in.Items {
		if _, ok := s.allowed(w, r, in.SrcConn, it.Path, pgstate.AccessRead); !ok {
			return
		}
	}
	if in.Move && !s.mayRemove(w, r, in.SrcConn, in.Items, false) {
		return
	}
	if !s.fits(w, r, 1) {
		return
	}
	st, err := s.Transfers.Start(r.Context(), in, actorOf(r))
	switch {
	case errors.Is(err, transfer.ErrBusy):
		fail(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, transfer.ErrStopping):
		fail(w, http.StatusServiceUnavailable, err.Error())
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

// fits checks that the tenant may still move size bytes this month (fair use)
// and answers the request when not.
func (s *Server) fits(w http.ResponseWriter, r *http.Request, size int64) bool {
	a, err := s.DB.Allowance(r.Context())
	if err != nil {
		s.internal(w, err)
		return false
	}
	if a != nil && size > a.Left() {
		fail(w, http.StatusTooManyRequests, a.Err().Error())
		return false
	}
	return true
}

func (s *Server) cancelTransfer(w http.ResponseWriter, r *http.Request) {
	if !s.transfers(w) {
		return
	}
	t, ok := s.Transfers.Get(r.PathValue("id"))
	if !ok || t.Request.Org != pgstate.OrgOf(r.Context()) || (!isAdmin(r) && t.By != actorOf(r)) || !s.Transfers.Cancel(t.ID) {
		fail(w, http.StatusNotFound, "no such transfer")
		return
	}
	s.audit1(r, "transfer.cancel", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

// space reports a connection's quota. Users limited to a folder see only
// that folder's size, not the account's.
func (s *Server) space(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	name := r.PathValue("name")
	a, ok := s.allowed(w, r, name, "", pgstate.AccessRead)
	if !ok {
		return
	}
	if a.Root != "" {
		writeJSON(w, 200, map[string]any{"known": false})
		return
	}
	sp, known, err := s.Conns.Space(r.Context(), name)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusBadGateway, err.Error())
	default:
		writeJSON(w, 200, map[string]any{"known": known, "used": sp.Used, "total": sp.Total,
			"files": sp.Files, "trash": sp.Trash, "other": sp.Other})
	}
}

// limits tells what a connection accepts, to warn before an upload.
func (s *Server) limits(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	name := r.PathValue("name")
	a, ok, err := s.right(r, name)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !ok {
		fail(w, http.StatusForbidden, errNoAccess.Error())
		return
	}
	l, err := s.Conns.Limits(r.Context(), name)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusBadGateway, err.Error())
	default:
		if a.Root != "" { // only that folder is theirs to know about
			l.Free, l.FreeKnown = 0, false
		}
		writeJSON(w, 200, l)
	}
}

// sizes adds up every folder under a path at once, where the cloud allows it;
// known is false where each folder has to be asked for by itself.
func (s *Server) sizes(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	name, p := r.PathValue("name"), r.URL.Query().Get("path")
	a, ok, err := s.right(r, name)
	if err != nil {
		s.internal(w, err)
		return
	}
	if ok && p == "" {
		p = a.Root
	}
	if !ok || !within(a.Root, p) {
		fail(w, http.StatusForbidden, errNoAccess.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), sizeTimeout)
	defer cancel()
	sizes, known, err := s.Conns.FolderSizes(ctx, name, p)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusBadGateway, err.Error())
	default:
		writeJSON(w, 200, map[string]any{"known": known, "sizes": sizes})
	}
}

// sizeTimeout bounds one folder size walk; the answer is then partial.
var sizeTimeout = 45 * time.Second

func (s *Server) size(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	name, p := r.PathValue("name"), r.URL.Query().Get("path")
	a, ok, err := s.right(r, name)
	if err != nil {
		s.internal(w, err)
		return
	}
	if ok && p == "" {
		p = a.Root
	}
	if !ok || !within(a.Root, p) {
		fail(w, http.StatusForbidden, errNoAccess.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), sizeTimeout)
	defer cancel()
	sz, err := s.Conns.Size(ctx, name, p)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		fail(w, http.StatusBadGateway, err.Error())
	default:
		writeJSON(w, 200, map[string]any{"path": p, "bytes": sz.Bytes, "files": sz.Files, "partial": sz.Partial})
	}
}
