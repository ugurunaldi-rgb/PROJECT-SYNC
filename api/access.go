package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Per-user connection rights (admin panel):
//
//	GET /api/v1/users/{id}/access    the user's rights
//	PUT /api/v1/users/{id}/access    replace them: [{connection, level, root}]
//
// Admins (and the API token) reach every connection. Other users browse and
// transfer only with a right on the connection, inside its root folder.

var errNoAccess = errors.New("you have no access to this connection or folder")

// right returns the caller's access on connection name. ok is false if none.
func (s *Server) right(r *http.Request, name string) (pgstate.Access, bool, error) {
	p := who(r)
	if p == nil || p.role == auth.Admin || p.user == nil {
		return pgstate.Access{ConnName: name, Level: pgstate.AccessWrite}, true, nil
	}
	return s.DB.AccessFor(r.Context(), p.user.ID, name)
}

// within reports whether browser path p lies inside root.
func within(root, p string) bool {
	root, p = strings.Trim(root, "/"), strings.Trim(p, "/")
	return root == "" || p == root || strings.HasPrefix(p, root+"/")
}

// allowed checks that the caller may use path p of connection name at level
// ("read" or "write") and writes a 403 if not.
func (s *Server) allowed(w http.ResponseWriter, r *http.Request, name, p, level string) (pgstate.Access, bool) {
	a, ok, err := s.right(r, name)
	if err != nil {
		s.internal(w, err)
		return a, false
	}
	if level == pgstate.AccessWrite {
		if c, err := s.DB.ConnectionByName(r.Context(), name); err == nil && connections.ReadOnly(c.Kind) {
			fail(w, http.StatusForbidden, "this cloud can only be copied from")
			return a, false
		}
	}
	if !ok || !within(a.Root, p) || (level == pgstate.AccessWrite && a.Level != pgstate.AccessWrite) {
		fail(w, http.StatusForbidden, errNoAccess.Error())
		return a, false
	}
	return a, true
}

func isAdmin(r *http.Request) bool {
	p := who(r)
	return p != nil && (p.role == auth.Admin || p.user == nil)
}

func (s *Server) getAccess(w http.ResponseWriter, r *http.Request) {
	u, ok := s.targetUser(w, r)
	if !ok {
		return
	}
	list, err := s.DB.UserAccess(r.Context(), u.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"user_id": u.ID, "admin": u.Role == string(auth.Admin), "access": list})
}

func (s *Server) putAccess(w http.ResponseWriter, r *http.Request) {
	u, ok := s.targetUser(w, r)
	if !ok {
		return
	}
	var in []pgstate.Access
	if !decodeInto(w, r, &in) {
		return
	}
	seen := map[string]bool{}
	for i, a := range in {
		root, err := cleanRoot(a.Root)
		if err != nil || (a.Level != pgstate.AccessRead && a.Level != pgstate.AccessWrite) || seen[a.ConnName] {
			fail(w, http.StatusBadRequest, "each right needs a connection (once), level read or write, and a folder without '..'")
			return
		}
		seen[a.ConnName] = true
		in[i].Root = root
	}
	err := s.DB.SetUserAccess(r.Context(), u.ID, in)
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		s.internal(w, err)
		return
	}
	parts := make([]string, 0, len(in))
	for _, a := range in {
		parts = append(parts, a.ConnName+":"+a.Level+":/"+a.Root)
	}
	s.audit1(r, "user.access", u.Email+" "+strings.Join(parts, ", "))
	s.getAccess(w, r)
}

func cleanRoot(p string) (string, error) {
	p = strings.Trim(p, "/ ")
	if p == "" {
		return "", nil
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("bad folder")
		}
	}
	return p, nil
}

// pairFolders fills a pair's URIs from folders picked in the file browser,
// keeps customers off the server's own credentials, and for non-admins checks
// they may read the source and write the destination.
func (s *Server) pairFolders(w http.ResponseWriter, r *http.Request, p *Pair) bool {
	side := func(conn string, folder *string, uri *string, level string) bool {
		if conn == "" {
			// The server's own credentials and disks belong to the platform
			// operator (org 1); customers always use their own connections.
			if pgstate.OrgOf(r.Context()) != pgstate.DefaultOrg {
				fail(w, http.StatusForbidden, "choose one of your clouds for both sides")
				return false
			}
			return true
		}
		c, err := s.DB.ConnectionByName(r.Context(), conn)
		if err != nil {
			fail(w, http.StatusBadRequest, fmt.Sprintf("connection %q: %v", conn, err))
			return false
		}
		if connections.ReadOnly(c.Kind) { // what was picked does not stay
			fail(w, http.StatusForbidden, "this cloud cannot be part of a sync")
			return false
		}
		// A pair's endpoint decides where the server connects (and sends
		// tokens); a customer's service address is part of the connection.
		if (p.SrcEndpoint != "" || p.DstEndpoint != "") && pgstate.OrgOf(r.Context()) != pgstate.DefaultOrg {
			fail(w, http.StatusForbidden, "set the service address on the connection, not on the pair")
			return false
		}
		if folder != nil && *uri == "" {
			u, err := connections.URIFor(c.Kind, *folder)
			if err != nil {
				fail(w, http.StatusBadRequest, err.Error())
				return false
			}
			*uri = u
		}
		if isAdmin(r) {
			return true
		}
		f, ok := connections.FolderOf(c.Kind, *uri)
		if !ok {
			fail(w, http.StatusForbidden, errNoAccess.Error())
			return false
		}
		_, ok = s.allowed(w, r, conn, f, level)
		return ok
	}
	return side(p.SrcConnection, p.SourceFolder, &p.Source, pgstate.AccessRead) &&
		side(p.DstConnection, p.DestinationFolder, &p.Destination, pgstate.AccessWrite)
}
