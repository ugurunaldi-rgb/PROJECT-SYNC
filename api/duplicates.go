package api

// The duplicate finder: GET /api/v1/duplicates lists files that are copies of
// each other; POST /api/v1/duplicates/delete removes one, after proving that
// the copy to be kept holds the same bytes.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

const (
	duplicateFiles  = 50_000 // read per cloud
	duplicateGroups = 200    // answered
	photoBatch      = 1000   // the most one transfer takes
	// compareLimit is the largest file read through to prove a copy.
	compareLimit = 2 << 30
)

// allFiles reads the files of every cloud the caller may see. more and failed
// name the clouds read in part or not at all.
// allFiles lists every cloud the person may see, or only the named ones.
func (s *Server) allFiles(w http.ResponseWriter, r *http.Request, only ...string) (files []connections.File, more, failed []string, ok bool) {
	cs, err := s.DB.Connections(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	more, failed = []string{}, []string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, searchAtOnce)
	for _, c := range cs {
		if !connections.Browsable(c.Kind) || (len(only) > 0 && !slices.Contains(only, c.Name)) {
			continue
		}
		a, may, err := s.right(r, c.Name)
		if err != nil {
			s.internal(w, err)
			wg.Wait()
			return nil, nil, nil, false
		}
		if !may {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
			defer cancel()
			fs, cut, err := s.Conns.Files(ctx, c.Name, a.Root, duplicateFiles)
			mu.Lock()
			defer mu.Unlock()
			for _, f := range fs {
				if within(a.Root, f.Path) {
					files = append(files, f)
				}
			}
			if err != nil {
				failed = append(failed, c.Name)
			} else if cut {
				more = append(more, c.Name)
			}
		})
	}
	wg.Wait()
	return files, more, failed, true
}

func (s *Server) duplicates(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	files, more, failed, ok := s.allFiles(w, r)
	if !ok {
		return
	}
	groups := connections.Duplicates(files)
	writeJSON(w, 200, map[string]any{"groups": groups[:min(len(groups), duplicateGroups)], "total": len(groups), "more": more, "failed": failed})
}

// photos lists what gathering the photos into one folder would copy.
func (s *Server) photos(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	to, folder := r.URL.Query().Get("to"), strings.Trim(r.URL.Query().Get("folder"), "/")
	if _, ok := s.allowed(w, r, to, folder, pgstate.AccessWrite); !ok {
		return
	}
	var only []string
	if from := r.URL.Query().Get("from"); from != "" {
		only = []string{from, to} // the target too, to skip what is already there
	}
	files, more, failed, ok := s.allFiles(w, r, only...)
	if !ok {
		return
	}
	sources, already := connections.Gather(files, to, folder, photoBatch)
	if sources == nil {
		sources = []connections.Source{}
	}
	writeJSON(w, 200, map[string]any{"sources": sources, "already": already, "more": more, "failed": failed})
}

type place struct {
	Connection string `json:"connection"`
	Path       string `json:"path"`
}

type opened struct {
	pr  provider.Provider
	rel string
	obj provider.Object
}

func (s *Server) openFile(w http.ResponseWriter, r *http.Request, p place, level string) (o opened, ok bool) {
	if _, ok := s.allowed(w, r, p.Connection, p.Path, level); !ok {
		return o, false
	}
	var err error
	if o.pr, o.rel, err = s.Conns.OpenAt(r.Context(), p.Connection, p.Path); !s.openOK(w, err) {
		return o, false
	}
	o.obj, err = o.pr.Stat(r.Context(), o.rel)
	if errors.Is(err, provider.ErrNotFound) || err == nil && o.obj.IsDir {
		fail(w, http.StatusNotFound, "file not found")
		return o, false
	}
	if !s.openOK(w, err) {
		return o, false
	}
	return o, true
}

func (o opened) sum(ctx context.Context) ([]byte, error) {
	rc, _, err := o.pr.Get(ctx, o.rel, nil)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	h := sha256.New()
	_, err = io.Copy(h, rc)
	return h.Sum(nil), err
}

func (s *Server) deleteDuplicate(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct {
		Keep   place `json:"keep"`
		Remove place `json:"remove"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if in.Keep == in.Remove {
		fail(w, http.StatusBadRequest, "these two are the same file")
		return
	}
	keep, ok := s.openFile(w, r, in.Keep, pgstate.AccessRead)
	if !ok {
		return
	}
	remove, ok := s.openFile(w, r, in.Remove, pgstate.AccessWrite)
	if !ok {
		return
	}
	// The same account connected twice shows one file in two places: deleting
	// one would delete both.
	if in.Keep.Connection != in.Remove.Connection && keep.obj.ETag == remove.obj.ETag && keep.obj.ModTime.Equal(remove.obj.ModTime) {
		fail(w, http.StatusConflict, "these look like one file seen through two connections, so nothing was deleted")
		return
	}
	synced, err := s.syncsDeletions(r.Context(), in.Remove, false)
	if err != nil {
		s.internal(w, err)
		return
	}
	if synced { // the deletion could be carried over to the kept copy
		fail(w, http.StatusConflict, "a sync carries deletions from this folder to another, so nothing was deleted")
		return
	}
	differ := func() { fail(w, http.StatusConflict, "the two files are not the same, so nothing was deleted") }
	if keep.obj.Size != remove.obj.Size {
		differ()
		return
	}
	if !provider.SameContent(keep.obj, remove.obj) {
		if remove.obj.Size > compareLimit {
			fail(w, http.StatusConflict, "this file is too big to check, so nothing was deleted")
			return
		}
		a, err := keep.sum(r.Context())
		if !s.openOK(w, err) {
			return
		}
		b, err := remove.sum(r.Context())
		if !s.openOK(w, err) {
			return
		}
		if !bytes.Equal(a, b) {
			differ()
			return
		}
	}
	if err := remove.pr.Delete(r.Context(), remove.rel, remove.obj.ETag); err != nil {
		if errors.Is(err, provider.ErrConflict) {
			fail(w, http.StatusConflict, "the file changed, so nothing was deleted")
			return
		}
		s.openOK(w, err)
		return
	}
	s.audit1(r, "delete", in.Remove.Connection+":/"+in.Remove.Path)
	writeJSON(w, 200, map[string]any{})
}

// syncsDeletions reports whether deleting at p could make a sync delete
// elsewhere: p lies in a side of a two-way sync, or in the source of one that
// mirrors deletions. Paused syncs count, they can be switched on again.
// dir: p is a folder, so a synced folder inside it counts too.
func (s *Server) syncsDeletions(ctx context.Context, p place, dir bool) (bool, error) {
	c, err := s.DB.ConnectionByName(ctx, p.Connection)
	if err != nil {
		return false, err
	}
	pairs, err := s.DB.Pairs(ctx)
	if err != nil {
		return false, err
	}
	in := func(conn *int64, uri string) bool {
		if conn == nil || *conn != c.ID {
			return false
		}
		folder, ok := connections.FolderOf(c.Kind, uri)
		return !ok || within(folder, p.Path) || dir && within(p.Path, folder) // an address we cannot read: assume it is inside
	}
	for _, x := range pairs {
		both := x.Mode == pgstate.ModeBisync
		if (both || x.Delete) && (in(x.SrcConn, x.Src) || both && in(x.DstConn, x.Dst)) {
			return true, nil
		}
	}
	return false, nil
}
