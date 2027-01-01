package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Finding files and sharing them:
//
//	GET    /api/v1/search?q=      files and folders by name, in every cloud the caller may see
//	GET    /api/v1/shares         open links
//	POST   /api/v1/shares         make a link {connection, path, dir, days}
//	DELETE /api/v1/shares/{id}    close one now

const (
	searchLimit  = 30 // results per cloud
	searchAtOnce = 6
)

// searchTimeout bounds the search in one cloud, searchTotal the whole
// answer: the page must hear back even when a cloud never does.
var (
	searchTimeout = 20 * time.Second
	searchTotal   = 30 * time.Second
)

type found struct {
	Connection string `json:"connection"`
	connections.Entry
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	q := strings.Join(strings.Fields(r.URL.Query().Get("q")), " ")
	if n := utf8.RuneCountInString(q); n < 2 || n > 100 {
		fail(w, http.StatusBadRequest, "type at least 2 characters")
		return
	}
	cs, err := s.DB.Connections(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	out := struct {
		Results []found  `json:"results"`
		More    []string `json:"more"`              // clouds that may hold further matches
		Failed  []string `json:"failed"`            // clouds that could not be searched
		Slow    []string `json:"slow"`              // clouds that did not finish in time
		Similar bool     `json:"similar,omitempty"` // no name had the words: these are close
	}{Results: []found{}, More: []string{}, Failed: []string{}, Slow: []string{}}
	total, stop := context.WithTimeout(r.Context(), searchTotal)
	defer stop()
	only := r.URL.Query().Get("c") // one cloud; "" = all of them
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, searchAtOnce)
	type target struct{ conn, root string }
	var targets []target
	for _, c := range cs {
		if !connections.Browsable(c.Kind) || (only != "" && c.Name != only) {
			continue
		}
		a, ok, err := s.right(r, c.Name)
		if err != nil {
			s.internal(w, err)
			return
		}
		if ok {
			targets = append(targets, target{c.Name, a.Root})
		}
	}
	look := func(c target, search func(context.Context, string, string, string, int) ([]connections.Entry, bool, error)) {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(total, searchTimeout)
			defer cancel()
			type answer struct {
				es   []connections.Entry
				more bool
				err  error
			}
			done := make(chan answer, 1) // buffered: a late answer is dropped
			go func() {
				select {
				case slots <- struct{}{}:
				case <-ctx.Done():
					done <- answer{err: ctx.Err()}
					return
				}
				defer func() { <-slots }()
				es, more, err := search(ctx, c.conn, c.root, q, searchLimit)
				done <- answer{es, more, err}
			}()
			var a answer
			select {
			case a = <-done:
			case <-ctx.Done():
				select { // a moment to hand over what it has
				case a = <-done:
				case <-time.After(time.Second):
					a.err = ctx.Err()
				}
			}
			es, more, err := a.es, a.more, a.err
			late := ctx.Err() == context.DeadlineExceeded
			mu.Lock()
			defer mu.Unlock()
			for _, e := range es {
				if within(c.root, e.Path) {
					out.Results = append(out.Results, found{c.conn, e})
				}
			}
			if late {
				out.Slow = append(out.Slow, c.conn)
			} else if err != nil {
				out.Failed = append(out.Failed, c.conn)
			} else if more {
				out.More = append(out.More, c.conn)
			}
		})
	}
	for _, c := range targets {
		look(c, s.Conns.Search)
	}
	wg.Wait()
	if len(out.Results) == 0 {
		out.More, out.Similar = []string{}, true // what failed or was slow stays said
		for _, c := range targets {
			look(c, s.Conns.SearchSimilar)
		}
		wg.Wait()
		out.Similar = len(out.Results) > 0
	}
	// The closest names first: those that start with the words typed.
	fq := provider.FoldName(q)
	sort.SliceStable(out.Results, func(i, j int) bool {
		a, b := provider.FoldName(out.Results[i].Name), provider.FoldName(out.Results[j].Name)
		if x, y := strings.HasPrefix(a, fq), strings.HasPrefix(b, fq); x != y {
			return x
		}
		if a != b {
			return a < b
		}
		return out.Results[i].Connection < out.Results[j].Connection
	})
	sort.Strings(out.More)
	sort.Strings(out.Failed)
	out.Failed, out.Slow = slices.Compact(out.Failed), sortedSet(out.Slow)
	writeJSON(w, 200, out)
}

func sortedSet(l []string) []string {
	slices.Sort(l)
	return slices.Compact(l)
}

func (s *Server) listShares(w http.ResponseWriter, r *http.Request) {
	list, err := s.DB.Shares(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	mine := []pgstate.Share{}
	for _, x := range list { // non-admins see only their own
		if isAdmin(r) || x.By == actorOf(r) {
			mine = append(mine, x)
		}
	}
	writeJSON(w, 200, map[string]any{"shares": mine})
}

func (s *Server) createShare(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct {
		Connection string `json:"connection"`
		Path       string `json:"path"`
		Dir        bool   `json:"dir"`
		Days       int    `json:"days"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	in.Path = strings.Trim(in.Path, "/")
	if in.Path == "" || in.Days < 1 || in.Days > 30 {
		fail(w, http.StatusBadRequest, "choose a file or folder and 1 to 30 days")
		return
	}
	// A link opens the file to anyone: more than looking at it.
	if _, ok := s.allowed(w, r, in.Connection, in.Path, pgstate.AccessWrite); !ok {
		return
	}
	ctx := r.Context()
	c, err := s.DB.ConnectionByName(ctx, in.Connection)
	var l provider.Linker
	var rel string
	if err == nil {
		l, rel, err = s.Conns.Linker(ctx, in.Connection, in.Path)
		if errors.Is(err, connections.ErrNotShareable) {
			l, err = s.ownLink(r, in.Connection, in.Path, in.Dir)
		}
	}
	if err != nil {
		s.shareError(w, err)
		return
	}
	// One link per item: sharing it again replaces the old one and its end.
	old, had, err := s.DB.ShareAt(ctx, c.ID, in.Path)
	if err != nil {
		s.internal(w, err)
		return
	}
	if had {
		if err := s.closeLink(ctx, old); err != nil {
			s.shareError(w, err)
			return
		}
		if err := s.DB.DeleteShare(ctx, old); err != nil {
			s.internal(w, err)
			return
		}
	}
	until := time.Now().Add(time.Duration(in.Days) * 24 * time.Hour).Truncate(time.Second)
	link, err := l.CreateLink(ctx, rel, in.Dir, until)
	// Files yes, folders no (S3): ours then.
	if errors.Is(err, provider.ErrUnsupported) || errors.Is(err, connections.ErrNeedFolder) {
		if l, err = s.ownLink(r, in.Connection, in.Path, in.Dir); err == nil {
			link, err = l.CreateLink(ctx, rel, in.Dir, until)
		}
	}
	if err != nil {
		s.shareError(w, err)
		return
	}
	out := map[string]any{"url": link.URL, "closable": link.ID != ""}
	switch {
	case link.ID != "":
		id, err := s.DB.SaveShare(ctx, pgstate.Share{ConnID: c.ID, Path: in.Path, LinkID: link.ID, By: actorOf(r), Expires: until})
		if err != nil { // never leave a link open that nobody will close
			_ = l.CloseLink(context.WithoutCancel(ctx), link.ID)
			s.internal(w, err)
			return
		}
		out["id"], out["expires_at"] = id, until
	case !link.Expires.IsZero():
		out["expires_at"] = link.Expires.UTC().Truncate(time.Second)
	}
	s.audit1(r, "share.create", in.Connection+":/"+in.Path)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) shareError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound), errors.Is(err, provider.ErrNotFound):
		fail(w, http.StatusNotFound, "the file or folder is no longer there")
	case errors.Is(err, connections.ErrNotShareable):
		fail(w, http.StatusBadRequest, connections.ErrNotShareable.Error())
	case errors.Is(err, connections.ErrNeedFolder), errors.Is(err, provider.ErrUnsupported):
		fail(w, http.StatusBadRequest, "this cloud can share files, not folders")
	default:
		fail(w, http.StatusBadGateway, err.Error())
	}
}

func (s *Server) closeShare(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var x pgstate.Share
	if err == nil {
		x, err = s.DB.ShareByID(r.Context(), id)
	}
	if err != nil || !isAdmin(r) && x.By != actorOf(r) {
		fail(w, http.StatusNotFound, pgstate.ErrShareNotFound.Error())
		return
	}
	if err := s.endShare(r.Context(), x); err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	s.audit1(r, "share.close", x.ConnName+":/"+x.Path)
	w.WriteHeader(http.StatusNoContent)
}

// endShare closes a link in its cloud, then forgets it.
func (s *Server) endShare(ctx context.Context, x pgstate.Share) error {
	if err := s.closeLink(ctx, x); err != nil {
		return err
	}
	return s.DB.DeleteShare(ctx, x)
}

// closeAll closes the open links of connection connID (0 = all of the
// tenant's) before it is deleted. A cloud that no longer answers does not
// block the deletion; only database errors are returned.
func (s *Server) closeAll(ctx context.Context, connID int64) error {
	list, err := s.DB.Shares(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, x := range list {
		if connID == 0 || x.ConnID == connID {
			_ = s.endShare(ctx, x)
		}
	}
	return nil
}

// CloseEnded closes the links whose time is over. A failed one is tried
// again after a while (the cloud may be down, or need a new sign-in).
func (s *Server) CloseEnded(ctx context.Context) {
	list, err := s.DB.ClaimEndedShares(ctx, 15*time.Minute)
	if err != nil {
		return
	}
	for _, x := range list {
		octx, cancel := context.WithTimeout(pgstate.WithOrg(ctx, x.Org), time.Minute)
		_ = s.endShare(octx, x)
		cancel()
	}
}

// KeepShares runs CloseEnded every minute until ctx ends.
func (s *Server) KeepShares(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		s.CloseEnded(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
