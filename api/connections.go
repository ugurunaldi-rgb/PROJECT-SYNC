package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Connection is the public view of a stored connection: never its secret.
type Connection struct {
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	Meta      map[string]string `json:"meta"`
	CreatedBy string            `json:"created_by,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	UsedBy    []string          `json:"used_by"`
	// Health: "" (unknown), "ok", "reauth" (sign in again) or "error".
	Health      string     `json:"health,omitempty"`
	HealthError string     `json:"health_error,omitempty"`
	HealthAt    *time.Time `json:"health_at,omitempty"`
	// The caller's right: "read" or "write" (admins: write), and the folder
	// they are limited to ("" = whole connection).
	Access string `json:"access,omitempty"`
	Root   string `json:"root,omitempty"`
	// Trash: deleted files can be got back, so deleting, moving and new
	// folders are offered.
	Trash bool `json:"trash,omitempty"`
}

func view(c pgstate.Connection, usedBy []string) Connection {
	if usedBy == nil {
		usedBy = []string{}
	}
	return Connection{Name: c.Name, Kind: c.Kind, Meta: c.Meta, CreatedBy: c.CreatedBy,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, UsedBy: usedBy,
		Health: c.Health, HealthError: provider.Plain(c.HealthError), HealthAt: c.HealthAt}
}

func (s *Server) conns(w http.ResponseWriter) bool {
	if s.Conns == nil {
		fail(w, http.StatusServiceUnavailable, "stored connections are disabled")
		return false
	}
	return true
}

func (s *Server) listConns(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	cs, err := s.DB.Connections(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	pairs, err := s.DB.Pairs(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	used := map[int64][]string{}
	for _, p := range pairs {
		for _, id := range []*int64{p.SrcConn, p.DstConn} {
			if id != nil {
				used[*id] = append(used[*id], p.Name)
			}
		}
	}
	out := make([]Connection, 0, len(cs))
	admin := isAdmin(r)
	var rights map[int64]pgstate.Access
	if !admin {
		list, err := s.DB.UserAccess(r.Context(), who(r).user.ID)
		if err != nil {
			s.internal(w, err)
			return
		}
		rights = map[int64]pgstate.Access{}
		for _, a := range list {
			rights[a.ConnID] = a
		}
	}
	for _, c := range cs {
		v := view(c, used[c.ID])
		v.Access = pgstate.AccessWrite
		v.Trash = connections.Trashes(c.Kind)
		if !admin {
			a, ok := rights[c.ID]
			if !ok {
				continue // users see only connections an admin gave them
			}
			v.Access, v.Root, v.UsedBy = a.Level, a.Root, []string{}
		}
		if connections.ReadOnly(c.Kind) {
			v.Access = pgstate.AccessRead
		}
		out = append(out, v)
	}
	writeJSON(w, 200, map[string]any{"connections": out, "microsoft_sign_in": s.Conns.OAuthEnabled(),
		"google_sign_in": s.Conns.GoogleEnabled(), "dropbox_sign_in": s.Conns.DropboxEnabled(), "box_sign_in": s.Conns.BoxEnabled(),
		"yandex_sign_in": s.Conns.YandexEnabled()})
}

type connInput struct {
	Name   string             `json:"name"`
	Kind   string             `json:"kind"`
	Meta   map[string]string  `json:"meta"`
	Secret connections.Secret `json:"secret"`
}

func (s *Server) createConn(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in connInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON") // the body holds secrets: do not echo the parser error
		return
	}
	if !validName.MatchString(in.Name) {
		fail(w, http.StatusBadRequest, "name: 1-100 letters, digits, space, '.', '_' or '-'")
		return
	}
	ci := connections.Input{Name: in.Name, Kind: in.Kind, Meta: in.Meta, Secret: in.Secret}
	if err := connections.Validate(ci); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	c, err := s.Conns.Create(r.Context(), ci, actorOf(r))
	switch {
	case errors.Is(err, pgstate.ErrConnExists):
		fail(w, http.StatusConflict, err.Error())
		return
	case errors.Is(err, connections.ErrConnect):
		fail(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		s.internal(w, err)
		return
	}
	s.audit1(r, "connection.create", c.Name)
	writeJSON(w, http.StatusCreated, view(c, nil))
}

// connectFailed answers a sign-in's error.
func (s *Server) connectFailed(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgstate.ErrConnExists):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, connections.ErrConnect):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		s.internal(w, err)
	}
}

// nextcloudStart: {name, address} -> {url to open, handle to poll with}.
func (s *Server) nextcloudStart(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct{ Name, Address string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !validName.MatchString(in.Name) || in.Address == "" {
		fail(w, http.StatusBadRequest, "name and address are required")
		return
	}
	login, handle, err := s.Conns.StartNextcloud(r.Context(), in.Name, in.Address, actorOf(r))
	if err != nil {
		s.connectFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": login, "handle": handle})
}

// nextcloudPoll: {handle} -> {done}, saving the connection when signed in.
func (s *Server) nextcloudPoll(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct{ Handle string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Handle == "" {
		fail(w, http.StatusBadRequest, "handle is required")
		return
	}
	c, done, err := s.Conns.PollNextcloud(r.Context(), in.Handle, actorOf(r))
	if err != nil {
		s.connectFailed(w, err)
		return
	}
	if done {
		s.audit1(r, "connection.create", c.Name)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"done": done})
}

func (s *Server) deleteConn(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	c, err := s.DB.ConnectionByName(r.Context(), r.PathValue("name"))
	if errors.Is(err, pgstate.ErrConnNotFound) {
		fail(w, http.StatusNotFound, err.Error())
		return
	}
	if err == nil {
		var used bool
		if used, err = s.DB.ConnectionInUse(r.Context(), c.ID); used {
			err = pgstate.ErrConnInUse
		}
	}
	if err == nil { // afterwards nobody could close its links
		err = s.closeAll(r.Context(), c.ID)
	}
	if err == nil {
		err = s.DB.DeleteConnection(r.Context(), c.ID)
		if err == nil { // the stored tokens are gone either way
			if rerr := s.Conns.Revoke(r.Context(), c); rerr != nil {
				slog.Warn("revoke sign-in", "connection", c.ID, "err", rerr)
			}
		}
	}
	switch {
	case errors.Is(err, pgstate.ErrConnInUse):
		fail(w, http.StatusConflict, "connection is used by a pair; change or delete the pair first")
	case err != nil:
		s.internal(w, err)
	default:
		s.audit1(r, "connection.delete", c.Name)
		w.WriteHeader(http.StatusNoContent)
	}
}

// checkConn verifies a signed-in connection now and returns it with its health.
func (s *Server) checkConn(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	_, ok, err := s.right(r, r.PathValue("name"))
	if err != nil {
		s.internal(w, err)
		return
	}
	if !ok {
		fail(w, http.StatusForbidden, errNoAccess.Error())
		return
	}
	c, err := s.Conns.Check(r.Context(), r.PathValue("name"))
	switch {
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, connections.ErrNotCheckable):
		fail(w, http.StatusBadRequest, err.Error())
	case err != nil:
		fail(w, http.StatusServiceUnavailable, err.Error())
	default:
		s.audit1(r, "connection.check", c.Name)
		writeJSON(w, 200, view(c, nil))
	}
}

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	var in struct {
		Name      string `json:"name"`
		Provider  string `json:"provider"`  // "microsoft" (default), "google", "dropbox" or "box"
		Reconnect bool   `json:"reconnect"` // sign in again for an existing connection
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !validName.MatchString(in.Name) {
		fail(w, http.StatusBadRequest, "name: 1-100 letters, digits, space, '.', '_' or '-'")
		return
	}
	if in.Reconnect {
		if _, ok := s.allowed(w, r, in.Name, "", pgstate.AccessWrite); !ok && !isAdmin(r) {
			return
		}
		u, err := s.Conns.StartReconnect(r.Context(), in.Name, actorOf(r))
		switch {
		case errors.Is(err, pgstate.ErrConnNotFound):
			fail(w, http.StatusNotFound, err.Error())
		case err != nil:
			fail(w, http.StatusBadRequest, err.Error())
		default:
			s.audit1(r, "connection.reconnect_start", in.Name)
			writeJSON(w, 200, map[string]string{"url": u})
		}
		return
	}
	kind := connections.OneDriveOAuth
	switch in.Provider {
	case "", "microsoft":
		if !s.Conns.OAuthEnabled() {
			fail(w, http.StatusServiceUnavailable, "Microsoft sign-in is not configured on the server")
			return
		}
	case "google":
		if !s.Conns.GoogleEnabled() {
			fail(w, http.StatusServiceUnavailable, "Google sign-in is not configured on the server")
			return
		}
		kind = connections.GDriveOAuth
	case "google_photos":
		if !s.Conns.GoogleEnabled() {
			fail(w, http.StatusServiceUnavailable, "Google sign-in is not configured on the server")
			return
		}
		kind = connections.GPhotosOAuth
	case "dropbox":
		if !s.Conns.DropboxEnabled() {
			fail(w, http.StatusServiceUnavailable, "Dropbox sign-in is not configured on the server")
			return
		}
		kind = connections.DropboxOAuth
	case "yandex":
		if !s.Conns.YandexEnabled() {
			fail(w, http.StatusServiceUnavailable, "Yandex sign-in is not configured on the server")
			return
		}
		kind = "yandex"
	case "box":
		if !s.Conns.BoxEnabled() {
			fail(w, http.StatusServiceUnavailable, "Box sign-in is not configured on the server")
			return
		}
		kind = connections.BoxOAuth
	default:
		fail(w, http.StatusBadRequest, `provider: "microsoft", "google", "google_photos", "dropbox", "box" or "yandex"`)
		return
	}
	u, err := s.Conns.StartSignIn(r.Context(), kind, in.Name, actorOf(r))
	switch {
	case errors.Is(err, pgstate.ErrConnExists):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit1(r, "connection.oauth_start", in.Name)
		writeJSON(w, 200, map[string]string{"url": u})
	}
}

// oauthCallback is where Microsoft or Google sends the browser back. The session cookie
// is SameSite=Strict and does not arrive on this cross-site redirect; the
// single-use, expiring state (bound to the admin who started) authenticates it.
func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	back := func(param, value string) {
		http.Redirect(w, r, "/app?tab=clouds&"+param+"="+url.QueryEscape(value), http.StatusSeeOther)
	}
	if s.Conns == nil {
		back("conn_error", "stored connections are disabled")
		return
	}
	q := r.URL.Query()
	if connections.IsLoginState(q.Get("state")) {
		s.loginCallback(w, r)
		return
	}
	if e := q.Get("error"); e != "" {
		if st := q.Get("state"); st != "" {
			s.Conns.CancelOAuth(r.Context(), st)
		}
		back("conn_error", "sign-in declined: "+e)
		return
	}
	c, actor, err := s.Conns.FinishOAuth(r.Context(), q.Get("state"), q.Get("code"))
	if err != nil {
		back("conn_error", err.Error())
		return
	}
	ctx := pgstate.WithOrg(r.Context(), c.OrgID)
	_ = s.DB.Audit(ctx, actor, "connection.create", c.Name, clientIP(r))
	// A non-admin who connects their own cloud may use it right away.
	if u, err := s.DB.UserByEmail(ctx, actor); err == nil && u.OrgID == c.OrgID && u.Role != string(auth.Admin) {
		_ = s.DB.GrantAccess(ctx, u.ID, c.ID, pgstate.AccessWrite)
	}
	s.announce(ctx, "connections") // e.g. signed in on a phone's browser: the app updates
	back("connected", c.Name)
}

func actorOf(r *http.Request) string {
	if p := who(r); p != nil {
		return p.actor
	}
	return ""
}
