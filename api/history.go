package api

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/record"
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
	s.writeRecord(w, r, pgstate.LogQuery{Org: pgstate.OrgOf(r.Context()), By: actorOf(r)})
}

// writeRecord answers with the entries q selects, narrowed by the request's
// q and before. "more" tells that older ones follow.
func (s *Server) writeRecord(w http.ResponseWriter, r *http.Request, q pgstate.LogQuery) {
	if v := r.URL.Query().Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			fail(w, http.StatusBadRequest, "before must be a time")
			return
		}
		q.Before = t
	}
	q.Q, q.Limit = r.URL.Query().Get("q"), historyPage+1
	list, err := record.List(r.Context(), s.DB, q)
	if err != nil {
		s.internal(w, err)
		return
	}
	more := len(list) > historyPage
	if more {
		list = list[:historyPage]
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
