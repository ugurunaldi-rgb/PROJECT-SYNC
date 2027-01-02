package api

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/record"
	"github.com/ugurunaldi-rgb/project-sync/report"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// The record of what was moved:
//
//	GET /api/v1/transfers/history?q=NAME&before=TIME   the caller's own, newest first
//
// It is personal: colleagues do not see each other's, not even an account's
// admin. The site's own team has its own view (site.go).

// historyPage is how many entries one answer holds.
const historyPage = 50

func (s *Server) transferHistory(w http.ResponseWriter, r *http.Request) {
	s.writeRecord(w, r, pgstate.LogQuery{Org: pgstate.OrgOf(r.Context()), By: actorOf(r), Q: r.URL.Query().Get("q")}, nil)
}

// GET /api/v1/transfers/{id}/report?lang=&offset= is the PDF about one of the
// caller's own finished transfers; offset is their time zone in minutes from UTC.
func (s *Server) transferReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list, err := record.List(r.Context(), s.DB, pgstate.LogQuery{Org: pgstate.OrgOf(r.Context()), By: actorOf(r), Ref: id})
	if err != nil {
		s.internal(w, err)
		return
	}
	// Ref also matches the start of a number and the names of clouds
	i := slices.IndexFunc(list, func(e record.Entry) bool { return e.ID == id })
	if i < 0 {
		fail(w, http.StatusNotFound, "no such transfer")
		return
	}
	if list[i].Finished == nil {
		fail(w, http.StatusConflict, "the transfer is still running")
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	var b bytes.Buffer
	if err := report.PDF(&b, list[i], r.URL.Query().Get("lang"), max(-14*60, min(offset, 14*60))); err != nil {
		s.internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", attachment("flingsync-"+id[:min(8, len(id))]+".pdf"))
	w.Write(b.Bytes())
}

// supportFor is how long "share with support" lasts.
const supportFor = 72 * time.Hour

// PUT /api/v1/transfers/{id}/support {share} lets the site's team see the
// names in one of the caller's own transfers for a while, or takes it back.
func (s *Server) transferSupport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Share bool `json:"share"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	var until *time.Time
	action := "support.stop"
	if in.Share {
		t := time.Now().Add(supportFor).UTC()
		until, action = &t, "support.share"
	}
	id := r.PathValue("id")
	found, err := s.DB.ShareTransfer(r.Context(), pgstate.OrgOf(r.Context()), actorOf(r), id, until)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !found {
		fail(w, http.StatusNotFound, "no such transfer")
		return
	}
	if err := s.DB.Audit(r.Context(), actorOf(r), action, id, clientIP(r)); err != nil {
		log.Printf("audit: %v", err)
	}
	writeJSON(w, 200, map[string]any{"shared_until": until})
}

// writeRecord answers with the entries q selects, narrowed by the request's
// before; view, when given, changes each one first. "more" tells that older
// ones follow.
func (s *Server) writeRecord(w http.ResponseWriter, r *http.Request, q pgstate.LogQuery, view func(record.Entry) record.Entry) {
	if v := r.URL.Query().Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			fail(w, http.StatusBadRequest, "before must be a time")
			return
		}
		q.Before = t
	}
	if v := r.URL.Query().Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			fail(w, http.StatusBadRequest, "from must be a time")
			return
		}
		q.From = t
	}
	q.Limit = historyPage + 1
	list, err := record.List(r.Context(), s.DB, q)
	if err != nil {
		s.internal(w, err)
		return
	}
	more := len(list) > historyPage
	if more {
		list = list[:historyPage]
	}
	if view != nil {
		for i := range list {
			list[i] = view(list[i])
		}
	}
	writeJSON(w, 200, map[string]any{"transfers": list, "more": more})
}

// recordOwn puts an upload or a download of the caller on the record.
func (s *Server) recordOwn(r *http.Request, kind string, req transfer.Request, started time.Time, bytes, files int64, whole bool) {
	now := time.Now().UTC()
	req.Org = pgstate.OrgOf(r.Context())
	st := transfer.Status{ID: transfer.NewID(), Request: req, By: actorOf(r), State: transfer.Done, Files: files, FilesDone: files,
		Bytes: bytes, BytesDone: bytes, Started: started.UTC(), Finished: &now}
	if !whole {
		st.State = transfer.Canceled
	}
	if err := record.Add(context.WithoutCancel(r.Context()), s.DB, "", kind, st); err != nil {
		log.Printf("record %s: %v", kind, err)
	}
}
