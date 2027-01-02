package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Our own links, for what a cloud cannot give a link to: GET /s/{token}
// streams the file (a folder as a zip) through this server. Only the hash of
// the token is stored, as "own:<hash>".

const ownPrefix = "own:"

func ownID(token string) string {
	h := sha256.Sum256([]byte(token))
	return ownPrefix + hex.EncodeToString(h[:])
}

type ownLinker struct{ base string }

func (l ownLinker) CreateLink(_ context.Context, _ string, _ bool, until time.Time) (provider.Link, error) {
	token := rand.Text()
	return provider.Link{URL: l.base + "/s/" + token, ID: ownID(token), Expires: until}, nil
}

// CloseLink has nothing to close in a cloud: forgetting the link closes it.
func (ownLinker) CloseLink(context.Context, string) error { return nil }

// ownLink checks that the item is there and returns our linker for it.
func (s *Server) ownLink(r *http.Request, conn, p string, dir bool) (provider.Linker, error) {
	ctx := r.Context()
	src, key, err := s.Conns.OpenAt(ctx, conn, p)
	if err != nil {
		return nil, err
	}
	if dir {
		prefix := ""
		if key != "" {
			prefix = key + "/"
		}
		page, err := src.List(ctx, prefix, "")
		if err != nil {
			return nil, err
		}
		if len(page.Objects) == 0 && page.NextCursor == "" {
			return nil, provider.ErrNotFound
		}
	} else {
		rc, _, err := src.Get(ctx, key, nil)
		if err != nil {
			return nil, err
		}
		rc.Close()
	}
	base := s.PublicURL
	if base == "" {
		scheme := "http://"
		if r.TLS != nil || s.TrustProxy {
			scheme = "https://"
		}
		base = scheme + r.Host
	}
	return ownLinker{base}, nil
}

// closeLink closes x where it is open; ours are open only here.
func (s *Server) closeLink(ctx context.Context, x pgstate.Share) error {
	if strings.HasPrefix(x.LinkID, ownPrefix) {
		return nil
	}
	l, _, err := s.Conns.Linker(ctx, x.ConnName, x.Path)
	if err != nil {
		return err
	}
	if err := l.CloseLink(ctx, x.LinkID); err != nil && !errors.Is(err, provider.ErrNotFound) {
		return err
	}
	return nil
}

// quiet keeps what went wrong from a stranger: a cloud's error text names
// paths and addresses, the allowance error the owner's usage. It is logged.
type quiet struct {
	http.ResponseWriter
	failed bool
}

func (q *quiet) WriteHeader(code int) {
	q.failed = code >= 400 && code != http.StatusNotFound
	q.ResponseWriter.WriteHeader(code)
}

func (q *quiet) Write(b []byte) (int, error) {
	if !q.failed {
		return q.ResponseWriter.Write(b)
	}
	log.Printf("open link: %s", bytes.TrimSpace(b))
	_, err := io.WriteString(q.ResponseWriter, `{"error":"this link can't be opened right now"}`+"\n")
	return len(b), err
}

// openLink serves one of our links to whoever has it.
func (s *Server) openLink(w http.ResponseWriter, r *http.Request) {
	w = &quiet{ResponseWriter: w}
	if !s.conns(w) {
		return
	}
	x, err := s.DB.LiveShare(r.Context(), ownID(r.PathValue("token")))
	if errors.Is(err, pgstate.ErrShareNotFound) {
		fail(w, http.StatusNotFound, "this link is closed or has ended")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if r.Method == http.MethodHead { // do not read the file to throw it away
		return
	}
	r = r.WithContext(pgstate.WithOrg(r.Context(), x.Org))
	src, key, err := s.Conns.OpenAt(r.Context(), x.ConnName, x.Path)
	if err == nil {
		connections.ShowNative(src)
	}
	if !s.openOK(w, err) {
		return
	}
	s.send(w, r, src, key, x.ConnName, x.Path)
}
