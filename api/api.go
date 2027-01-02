// Package api is the REST API used by the web panel and integrations.
//
//	GET    /api/v1/pairs                  list pairs with last status
//	POST   /api/v1/pairs                  create a pair
//	GET    /api/v1/pairs/{name}           one pair
//	PUT    /api/v1/pairs/{name}           replace its settings
//	DELETE /api/v1/pairs/{name}           delete it (records and cursors too)
//	POST   /api/v1/pairs/{name}/run       queue a run (?full=true for a full listing)
//	GET    /api/v1/pairs/{name}/runs      latest runs
//
// File browser and transfers: see files.go.
//
// Connections (see connections.go): GET/POST /api/v1/connections,
// DELETE /api/v1/connections/{name}, POST /api/v1/connections/{name}/check,
// POST /api/v1/connections/oauth/start ({name, provider} or {name, reconnect: true}).
//
// Live change events for the panel and mobile app: GET /api/v1/events (events.go).
//
//	GET    /healthz                       liveness (no auth)
//
// Users and sessions (see auth.go): /api/v1/auth/{login,logout,me,password,
// mfa/setup,mfa/verify}, /api/v1/users[/{id}[/reset-mfa]], /api/v1/audit.
//
// Callers are panel users (session cookie after password + TOTP, role-checked)
// or automation with "Authorization: Bearer <CLOUDSYNC_API_TOKEN>" (admin).
// The API stores and returns metadata only; cloud credentials stay in the
// workers' environment.
package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/jobs"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/schedule"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// Validator checks that a URI names a supported store (syntax only).
type Validator func(uri string) error

type Server struct {
	DB       *pgstate.DB
	Token    string    // optional automation token (acts as admin); "" = disabled
	Box      *auth.Box // seals TOTP secrets; required for user logins
	Validate Validator
	Panel    fs.FS // static web panel; nil = none
	// InsecureCookies drops the Secure flag (plain-HTTP local development only).
	InsecureCookies bool
	// Conns manages stored cloud connections; nil disables them.
	Conns *connections.Manager
	// Open opens pair URIs with this process's environment credentials, for
	// previews; nil disables previews.
	Open jobs.Opener
	// Transfers runs drag-and-drop copies from the file browser; nil disables them.
	Transfers *transfer.Manager
	// DisableSignup closes public self-service sign-up (CLOUDSYNC_DISABLE_SIGNUP).
	DisableSignup bool
	// TrustProxy takes the client address from the last X-Forwarded-For
	// entry, which the reverse proxy in front (Caddy) appends. Only set it
	// when the server is reachable through that proxy alone
	// (CLOUDSYNC_TRUST_PROXY=1).
	TrustProxy bool

	limiter limiter
	// PublicURL and SendReset make "forgot password" work; without them it is
	// refused.
	PublicURL string
	SendReset func(to, link, lang string) error
	// SendConfirm mails an invited newcomer the link that confirms the address.
	SendConfirm func(to, link, lang string) error
	// SendMoved tells the old address that the account has a new one.
	SendMoved func(old, email string) error
	hub       hub
}

// Pair is the JSON shape of a sync pair.
type Pair struct {
	Name          string `json:"name"`
	Source        string `json:"source"`
	Destination   string `json:"destination"`
	SrcEndpoint   string `json:"source_endpoint,omitempty"`
	DstEndpoint   string `json:"destination_endpoint,omitempty"`
	DeleteMissing bool   `json:"delete_missing"`
	MaxDelete     int    `json:"max_delete"`
	EverySeconds  int    `json:"every_seconds"`
	// Cron schedule instead of every_seconds, e.g. "CRON_TZ=Europe/Istanbul 0 2 * * *".
	Cron         string     `json:"cron,omitempty"`
	NextRunAt    *time.Time `json:"next_run_at,omitempty"` // read-only
	Enabled      bool       `json:"enabled"`
	LastSyncedAt *time.Time `json:"last_synced_at,omitempty"`
	LastStatus   string     `json:"last_status,omitempty"`
	LastError    string     `json:"last_error,omitempty"`
	// Stored connections by name; "" = the worker's environment credentials.
	SrcConnection string `json:"source_connection,omitempty"`
	DstConnection string `json:"destination_connection,omitempty"`
	Progress      *int   `json:"progress,omitempty"` // read-only: percent of the run going on
	// Only these files and folders of the source (paths below it) take part.
	Only []string `json:"only,omitempty"`
	// Mode: "mirror" (one way, default) or "bisync" (both ways, MVP-SPEC §4-5).
	Mode           string `json:"mode,omitempty"`
	ConflictPolicy string `json:"conflict_policy,omitempty"` // bisync: last_writer_wins (default), source_wins, target_wins, keep_both
	// Client-side encryption (MVP-SPEC §6): an encryption_key connection and
	// the side holding encrypted objects: "destination" (encrypt the backup)
	// or "source" (decrypt, e.g. to restore).
	EncryptionKey string `json:"encryption_key,omitempty"`
	EncryptedSide string `json:"encrypted_side,omitempty"`
	// Read-only, ignored on input: the latest run that moved data, and the
	// state of a run in progress ("queued" or "running").
	// Input only (customer app): folders picked in the file browser. With a
	// connection and no source/destination URI, the URI is built from them.
	SourceFolder      *string               `json:"source_folder,omitempty"`
	DestinationFolder *string               `json:"destination_folder,omitempty"`
	LastTransfer      *pgstate.LastTransfer `json:"last_transfer,omitempty"`
	Active            string                `json:"active,omitempty"`
}

func fromConfig(c pgstate.PairConfig, names map[int64]string) Pair {
	var src, dst string
	if c.SrcConn != nil {
		src = names[*c.SrcConn]
	}
	if c.DstConn != nil {
		dst = names[*c.DstConn]
	}
	var key, side string
	if c.CryptConn != nil {
		key, side = names[*c.CryptConn], map[string]string{"dst": "destination", "src": "source"}[c.CryptSide]
	}
	return Pair{SrcConnection: src, DstConnection: dst, Name: c.Name, Source: c.Src, Destination: c.Dst, SrcEndpoint: c.SrcEndpoint, DstEndpoint: c.DstEndpoint,
		DeleteMissing: c.Delete, MaxDelete: c.MaxDelete, EverySeconds: int(c.Interval / time.Second), Enabled: c.Enabled,
		LastSyncedAt: c.LastSynced, LastStatus: c.LastStatus, LastError: provider.Plain(c.LastError), Mode: c.Mode, ConflictPolicy: c.ConflictPolicy,
		EncryptionKey: key, EncryptedSide: side, Cron: c.Cron, NextRunAt: c.NextRun, Only: c.Only, Progress: c.Progress}
}

var validName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,99}$`)

func (s *Server) toConfig(ctx context.Context, p Pair) (pgstate.PairConfig, error) {
	var cronErr error
	if p.Cron != "" {
		_, cronErr = schedule.Parse(p.Cron)
	}
	switch {
	case !validName.MatchString(p.Name):
		return pgstate.PairConfig{}, errors.New("name: 1-100 letters, digits, space, '.', '_' or '-'")
	case p.Source == "" || p.Destination == "":
		return pgstate.PairConfig{}, errors.New("source and destination are required")
	case p.Source == p.Destination:
		return pgstate.PairConfig{}, errors.New("source and destination must differ")
	case p.EverySeconds != 0 && p.EverySeconds < int(schedule.MinGap/time.Second):
		return pgstate.PairConfig{}, errors.New("every_seconds: 0 (manual) or at least 300 (5 minutes)")
	case p.Cron != "" && p.EverySeconds != 0:
		return pgstate.PairConfig{}, errors.New("give every_seconds or cron, not both")
	case cronErr != nil:
		return pgstate.PairConfig{}, cronErr
	case p.MaxDelete < -1:
		return pgstate.PairConfig{}, errors.New("max_delete: -1 (no limit) or more")
	case p.Mode != "" && p.Mode != pgstate.ModeMirror && p.Mode != pgstate.ModeBisync:
		return pgstate.PairConfig{}, errors.New("mode: mirror or bisync")
	case !syncer.ValidPolicy(p.ConflictPolicy):
		return pgstate.PairConfig{}, errors.New("conflict_policy: last_writer_wins, source_wins, target_wins or keep_both")
	}
	if s.Validate != nil {
		for _, u := range []string{p.Source, p.Destination} {
			if err := s.Validate(u); err != nil {
				return pgstate.PairConfig{}, err
			}
		}
	}
	srcConn, err := s.connFor(ctx, p.SrcConnection, p.Source)
	if err != nil {
		return pgstate.PairConfig{}, err
	}
	dstConn, err := s.connFor(ctx, p.DstConnection, p.Destination)
	if err != nil {
		return pgstate.PairConfig{}, err
	}
	var cryptConn *int64
	cryptSide := map[string]string{"destination": "dst", "source": "src"}[p.EncryptedSide]
	switch {
	case p.EncryptionKey == "" && p.EncryptedSide == "":
	case p.EncryptionKey == "" || cryptSide == "":
		return pgstate.PairConfig{}, errors.New(`encryption: give encryption_key and encrypted_side ("destination" or "source")`)
	case p.Mode == pgstate.ModeBisync:
		return pgstate.PairConfig{}, errors.New("encryption is for one-way pairs")
	default:
		k, err := s.DB.ConnectionByName(ctx, p.EncryptionKey)
		if err != nil || k.Kind != connections.EncKey {
			return pgstate.PairConfig{}, fmt.Errorf("encryption_key: no encryption key named %q", p.EncryptionKey)
		}
		cryptConn = &k.ID
	}
	only := make([]string, 0, len(p.Only))
	for _, o := range p.Only {
		clean, ok := cleanRel(o)
		if !ok {
			return pgstate.PairConfig{}, fmt.Errorf("only: %q is not a path inside the folder", o)
		}
		only = append(only, clean)
	}
	if len(only) > 1000 {
		return pgstate.PairConfig{}, errors.New("only: at most 1000 files and folders")
	}
	return pgstate.PairConfig{Only: only, CryptConn: cryptConn, CryptSide: cryptSide, Name: p.Name, Src: p.Source, Dst: p.Destination, SrcEndpoint: p.SrcEndpoint,
		DstEndpoint: p.DstEndpoint, Delete: p.DeleteMissing, MaxDelete: p.MaxDelete,
		Interval: time.Duration(p.EverySeconds) * time.Second, Cron: strings.TrimSpace(p.Cron), Enabled: p.Enabled, SrcConn: srcConn, DstConn: dstConn,
		Mode: cmp.Or(p.Mode, pgstate.ModeMirror), ConflictPolicy: p.ConflictPolicy}, nil
}

// connFor resolves a connection name for uri ("" = none) and checks it fits.
func (s *Server) connFor(ctx context.Context, name, uri string) (*int64, error) {
	if name == "" {
		return nil, nil
	}
	c, err := s.DB.ConnectionByName(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("connection %q: %w", name, err)
	}
	if want := connections.Scheme(c.Kind) + "://"; !strings.HasPrefix(uri, want) {
		return nil, fmt.Errorf("connection %q can only be used with %s URIs", name, want)
	}
	return &c.ID, nil
}

// connNames maps connection ids to names for pair responses.
func (s *Server) connNames(ctx context.Context) (map[int64]string, error) {
	cs, err := s.DB.Connections(ctx)
	m := make(map[int64]string, len(cs))
	for _, c := range cs {
		m[c.ID] = c.Name
	}
	return m, err
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	said := provider.Plain(msg)
	if said != msg {
		log.Printf("cloud answer (%d): %s", code, msg)
	}
	writeJSON(w, code, map[string]string{"error": said})
}

// Handler returns the HTTP handler with all routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DB.Pool().Ping(r.Context()); err != nil {
			fail(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	api := http.NewServeMux()
	// public
	api.HandleFunc("POST /api/v1/auth/login", s.login)
	api.HandleFunc("POST /api/v1/auth/signup", s.signup)
	api.HandleFunc("POST /api/v1/auth/confirm-email", s.confirmEmail)
	api.Handle("GET /api/v1/invite", s.need(auth.Manage, s.getInvite))
	api.HandleFunc("POST /api/v1/auth/forgot", s.forgot)
	api.HandleFunc("POST /api/v1/auth/reset", s.resetPassword)
	api.HandleFunc("GET /api/v1/auth/providers", s.loginProviders)
	api.HandleFunc("POST /api/v1/auth/oauth/start", s.loginStart)
	api.HandleFunc("POST /api/v1/auth/oauth/finish", s.loginFinish)
	api.Handle("GET /api/v1/org", s.need(auth.Read, s.getOrg))
	api.Handle("PUT /api/v1/org", s.need(auth.Manage, s.putOrg))
	// password-authenticated session, MFA pending allowed
	api.Handle("GET /api/v1/auth/me", s.need(preMFA, s.me))
	api.Handle("POST /api/v1/auth/logout", s.need(preMFA, s.logout))
	api.Handle("POST /api/v1/auth/terms", s.need(auth.Read, s.acceptTerms))
	api.Handle("POST /api/v1/auth/mfa/setup", s.need(preMFA, s.mfaSetup))
	api.Handle("POST /api/v1/auth/mfa/verify", s.need(preMFA, s.mfaVerify))
	api.Handle("POST /api/v1/auth/mfa/disable", s.need(auth.Read, s.mfaDisable))
	// full sessions, by role
	api.Handle("POST /api/v1/auth/password", s.need(auth.Read, s.changePassword))
	api.Handle("PUT /api/v1/auth/mail", s.need(auth.Read, s.setMail))
	api.Handle("GET /api/v1/spaces", s.need(auth.Read, s.getSpaces))
	api.Handle("PUT /api/v1/spaces", s.need(auth.Read, s.putSpaces))
	api.Handle("DELETE /api/v1/auth/account", s.need(auth.Read, s.deleteAccount))
	api.Handle("GET /api/v1/pairs", s.need(auth.Read, s.list))
	api.Handle("POST /api/v1/pairs", s.need(auth.Operate, s.create))
	api.Handle("GET /api/v1/pairs/{name}", s.need(auth.Read, s.get))
	api.Handle("PUT /api/v1/pairs/{name}", s.need(auth.Operate, s.update))
	api.Handle("DELETE /api/v1/pairs/{name}", s.need(auth.Manage, s.remove))
	api.Handle("POST /api/v1/pairs/{name}/run", s.need(auth.Operate, s.run))
	api.Handle("GET /api/v1/pairs/{name}/runs", s.need(auth.Read, s.runs))
	api.Handle("GET /api/v1/pairs/{name}/history", s.need(auth.Read, s.history))
	api.Handle("POST /api/v1/pairs/{name}/preview", s.need(auth.Operate, s.preview))
	api.Handle("GET /api/v1/usage", s.need(auth.Manage, s.usage)) // names every sync of the account
	api.Handle("GET /api/v1/connections", s.need(auth.Read, s.listConns))
	api.Handle("POST /api/v1/connections", s.need(auth.Manage, s.createConn))
	api.Handle("DELETE /api/v1/connections/{name}", s.need(auth.Manage, s.deleteConn))
	api.Handle("POST /api/v1/connections/{name}/check", s.need(auth.Operate, s.checkConn))
	api.Handle("GET /api/v1/connections/{name}/browse", s.need(auth.Read, s.browse))
	api.Handle("POST /api/v1/connections/{name}/picker", s.need(auth.Operate, s.pickStart))
	api.Handle("GET /api/v1/connections/{name}/picker", s.need(auth.Read, s.pickState))
	api.Handle("POST /api/v1/files/delete", s.need(auth.Operate, s.deleteFiles))
	api.Handle("POST /api/v1/files/folder", s.need(auth.Operate, s.makeFolder))
	api.Handle("GET /api/v1/events", s.need(auth.Read, s.events))
	api.Handle("PUT /api/v1/connections/{name}/upload", s.need(auth.Operate, s.upload))
	api.Handle("GET /api/v1/connections/{name}/download", s.need(auth.Read, s.download))
	api.Handle("GET /api/v1/connections/{name}/thumb", s.need(auth.Read, s.thumb))
	api.Handle("GET /api/v1/connections/{name}/space", s.need(auth.Read, s.space))
	api.Handle("GET /api/v1/connections/{name}/size", s.need(auth.Read, s.size))
	api.Handle("GET /api/v1/connections/{name}/sizes", s.need(auth.Read, s.sizes))
	api.Handle("GET /api/v1/connections/{name}/limits", s.need(auth.Read, s.limits))
	api.Handle("GET /api/v1/search", s.need(auth.Read, s.search))
	api.Handle("GET /api/v1/duplicates", s.need(auth.Read, s.duplicates))
	api.Handle("GET /api/v1/photos", s.need(auth.Operate, s.photos))
	api.Handle("POST /api/v1/duplicates/delete", s.need(auth.Operate, s.deleteDuplicate))
	api.Handle("GET /api/v1/shares", s.need(auth.Read, s.listShares))
	api.Handle("POST /api/v1/shares", s.need(auth.Operate, s.createShare))
	api.Handle("DELETE /api/v1/shares/{id}", s.need(auth.Operate, s.closeShare))
	api.Handle("GET /api/v1/transfers", s.need(auth.Read, s.listTransfers))
	api.Handle("GET /api/v1/transfers/history", s.need(auth.Read, s.transferHistory))
	api.Handle("GET /api/v1/transfers/{id}/report", s.need(auth.Read, s.transferReport))
	api.Handle("PUT /api/v1/transfers/{id}/support", s.need(auth.Read, s.transferSupport))
	api.Handle("POST /api/v1/transfers", s.need(auth.Operate, s.startTransfer))
	api.Handle("POST /api/v1/transfers/clashes", s.need(auth.Operate, s.transferClashes))
	api.Handle("POST /api/v1/transfers/{id}/cancel", s.need(auth.Operate, s.cancelTransfer))
	api.Handle("POST /api/v1/connections/nextcloud/start", s.need(auth.Manage, s.nextcloudStart))
	api.Handle("POST /api/v1/connections/nextcloud/poll", s.need(auth.Manage, s.nextcloudPoll))
	api.Handle("POST /api/v1/connections/oauth/start", s.need(auth.Operate, s.oauthStart))
	api.HandleFunc("GET /api/v1/connections/oauth/callback", s.oauthCallback) // authenticated by its single-use state
	api.Handle("GET /api/v1/users", s.need(auth.Manage, s.listUsers))
	api.Handle("POST /api/v1/users", s.need(auth.Manage, s.createUser))
	api.Handle("PUT /api/v1/users/{id}", s.need(auth.Manage, s.updateUser))
	api.Handle("DELETE /api/v1/users/{id}", s.need(auth.Manage, s.deleteUser))
	api.Handle("POST /api/v1/users/{id}/reset-mfa", s.need(auth.Manage, s.resetMFA))
	api.Handle("GET /api/v1/users/{id}/access", s.need(auth.Manage, s.getAccess))
	api.Handle("PUT /api/v1/users/{id}/access", s.need(auth.Manage, s.putAccess))
	api.Handle("GET /api/v1/audit", s.need(auth.Manage, s.audit))
	// the site's own team, across accounts (site.go)
	api.Handle("GET /api/v1/site/users", s.site(pgstate.StaffOperator, s.siteUsers))
	api.Handle("GET /api/v1/site/transfers", s.site(pgstate.StaffOperator, s.siteTransfers))
	api.Handle("PUT /api/v1/site/users/{id}/blocked", s.site(pgstate.StaffOperator, s.siteBlock))
	api.Handle("POST /api/v1/site/users/{id}/reset-mfa", s.site(pgstate.StaffAdmin, s.siteResetMFA))
	api.Handle("PUT /api/v1/site/users/{id}/email", s.site(pgstate.StaffAdmin, s.siteEmail))
	api.Handle("POST /api/v1/site/users/{id}/send-reset", s.site(pgstate.StaffAdmin, s.siteSendReset))
	api.Handle("DELETE /api/v1/site/users/{id}", s.site(pgstate.StaffAdmin, s.siteDelete))
	api.Handle("PUT /api/v1/site/users/{id}/team", s.site(pgstate.StaffOwner, s.siteTeam))
	api.Handle("POST /api/v1/site/team", s.site(pgstate.StaffOwner, s.siteNewMember))
	api.Handle("GET /api/v1/site/log", s.site(pgstate.StaffOwner, s.siteLog))
	api.Handle("GET /api/v1/site/users/{id}/sign-ins", s.site(pgstate.StaffOperator, s.siteSignIns))
	api.Handle("GET /api/v1/site/users/{id}", s.site(pgstate.StaffOperator, s.siteCard))
	mux.Handle("/api/", limitBody(api))
	mux.HandleFunc("GET /s/{token}", s.openLink)
	if s.Panel != nil {
		mux.Handle("/", spa(s.Panel))
	}
	if s.TrustProxy {
		return forwardedFor(secureHeaders(mux))
	}
	return secureHeaders(mux)
}

func secureHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'")
		h.ServeHTTP(w, r)
	})
}

func limitBody(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/upload") {
			h.ServeHTTP(w, r) // file uploads stream to the cloud (any size)
			return
		}
		n := int64(64 << 10)
		// A copy names up to 1000 files.
		if r.Method == http.MethodPost && (r.URL.Path == "/api/v1/transfers" || r.URL.Path == "/api/v1/transfers/clashes") {
			n = 4 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, n)
		h.ServeHTTP(w, r)
	})
}

// spa serves the panel's files, the public pages built as "<path>.html" ("/"
// is home.html), and falls back to index.html for client routes.
func spa(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		page := cmp.Or(strings.TrimSuffix(p, "/"), "home") + ".html"
		if f, err := fs.Stat(files, page); err == nil && !f.IsDir() {
			r = r.Clone(r.Context())
			r.URL.Path = "/" + page
			fileServer.ServeHTTP(w, r)
			return
		}
		if _, err := fs.Stat(files, p); p != "" && err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}

// ownPair reports whether the caller may see c: their own, or as an admin all
// of the account's.
func ownPair(r *http.Request, c pgstate.PairConfig) bool {
	return isAdmin(r) || c.CreatedBy == actorOf(r)
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) (pgstate.PairConfig, bool) {
	c, err := s.DB.PairByName(r.Context(), r.PathValue("name"))
	if err == nil && !ownPair(r, c) {
		err = pgstate.ErrPairNotFound
	}
	if errors.Is(err, pgstate.ErrPairNotFound) {
		fail(w, http.StatusNotFound, "pair not found")
		return c, false
	}
	if err != nil {
		s.internal(w, err)
		return c, false
	}
	return c, true
}

func (s *Server) writePair(w http.ResponseWriter, r *http.Request, code int, c pgstate.PairConfig) {
	names, err := s.connNames(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, code, fromConfig(c, names))
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	fmt.Printf("api error: %v\n", err)
	fail(w, http.StatusInternalServerError, "internal error")
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	cs, err := s.DB.Pairs(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	names, err := s.connNames(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	last, err := s.DB.LastTransfers(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	active, err := jobs.Active(r.Context(), s.DB)
	if err != nil {
		s.internal(w, err)
		return
	}
	out := make([]Pair, 0, len(cs))
	for _, c := range cs {
		if !ownPair(r, c) {
			continue
		}
		p := fromConfig(c, names)
		if t, ok := last[c.ID]; ok {
			p.LastTransfer = &t
		}
		p.Active = active[c.ID]
		out = append(out, p)
	}
	writeJSON(w, 200, out)
}

func decode(w http.ResponseWriter, r *http.Request) (Pair, bool) {
	p := Pair{MaxDelete: -1, Enabled: true}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return p, false
	}
	p.LastTransfer, p.Active = nil, ""
	return p, true
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	p, ok := decode(w, r)
	if !ok {
		return
	}
	if !s.pairFolders(w, r, &p) {
		return
	}
	c, err := s.toConfig(r.Context(), p)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.DB.PairByName(r.Context(), p.Name); err == nil {
		fail(w, http.StatusConflict, "a pair with this name exists")
		return
	}
	c.CreatedBy = actorOf(r)
	s.audit1(r, "pair.create", p.Name)
	s.save(w, r, c, http.StatusCreated)
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	old, ok := s.pair(w, r)
	if !ok {
		return
	}
	p, ok := decode(w, r)
	if !ok {
		return
	}
	if p.Name == "" {
		p.Name = r.PathValue("name")
	}
	if p.Name != r.PathValue("name") {
		fail(w, http.StatusBadRequest, "renaming is not supported")
		return
	}
	if !s.pairFolders(w, r, &p) {
		return
	}
	if p.Only == nil { // a form that does not know the choice leaves it as it was
		p.Only = old.Only
	}
	c, err := s.toConfig(r.Context(), p)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit1(r, "pair.update", p.Name)
	if !slices.Equal(old.Only, c.Only) { // newly chosen files are not in the change feed
		if err := s.DB.DropCursors(r.Context(), old.ID); err != nil {
			s.internal(w, err)
			return
		}
	}
	s.save(w, r, c, http.StatusOK)
}

func (s *Server) save(w http.ResponseWriter, r *http.Request, c pgstate.PairConfig, code int) {
	id, err := s.DB.SavePair(r.Context(), c)
	if err != nil {
		s.internal(w, err)
		return
	}
	saved, err := s.DB.PairConfig(r.Context(), id)
	if err != nil {
		s.internal(w, err)
		return
	}
	s.writePair(w, r, code, saved)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	if c, ok := s.pair(w, r); ok {
		s.writePair(w, r, 200, c)
	}
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pair(w, r)
	if !ok {
		return
	}
	if err := s.DB.DeletePair(r.Context(), c.ID); err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "pair.delete", c.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) run(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pair(w, r)
	if !ok {
		return
	}
	args := jobs.SyncPairArgs{PairID: c.ID, Full: r.URL.Query().Get("full") == "true",
		AllowDeletes: r.URL.Query().Get("allow_deletes") == "true"}
	if p, _ := r.Context().Value(ctxKey{}).(*principal); args.AllowDeletes && (p == nil || !p.role.Can(auth.Manage)) {
		fail(w, http.StatusForbidden, "approving deletes needs the admin role")
		return
	}
	dup, err := jobs.Enqueue(r.Context(), s.DB, args)
	if err != nil {
		s.internal(w, err)
		return
	}
	action := "pair.run"
	if args.AllowDeletes {
		action = "pair.run.approve_deletes"
	}
	s.audit1(r, action, c.Name)
	writeJSON(w, http.StatusAccepted, map[string]bool{"queued": !dup, "already_queued": dup})
}

// preview plans the pair's next run without changing anything (dry run):
// what would be copied and deleted, and the estimated egress cost.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pair(w, r)
	if !ok {
		return
	}
	if s.Open == nil {
		fail(w, http.StatusNotImplemented, "previews are not enabled on this server")
		return
	}
	var openConn jobs.ConnOpener
	var key jobs.KeyFunc
	if s.Conns != nil {
		openConn, key = s.Conns.Open, s.Conns.Key
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	p, err := jobs.PreviewPair(ctx, s.DB, c.ID, s.Open, openConn, key)
	if err != nil {
		fail(w, http.StatusBadGateway, "preview failed: "+err.Error())
		return
	}
	writeJSON(w, 200, p)
}

// history returns the pair's finished runs (newest first, ?limit= up to 200).
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pair(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	h, err := s.DB.RunHistory(r.Context(), c.ID, limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, h)
}

func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	c, ok := s.pair(w, r)
	if !ok {
		return
	}
	runs, err := jobs.Runs(r.Context(), s.DB, c.ID, 20)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, runs)
}

// usage returns transferred volume for a UTC month: ?month=YYYY-MM, default the
// current month. "allowance" is this month's fair-use limit, null without one.
func (s *Server) usage(w http.ResponseWriter, r *http.Request) {
	month := time.Now()
	if m := r.URL.Query().Get("month"); m != "" {
		t, err := time.Parse("2006-01", m)
		if err != nil {
			fail(w, 400, "month must be YYYY-MM")
			return
		}
		month = t
	}
	total, pairs, err := s.DB.MonthlyUsage(r.Context(), month)
	if err != nil {
		s.internal(w, err)
		return
	}
	free, err := s.DB.Allowance(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"allowance": free, "month": pgstate.MonthStart(month).Format("2006-01"), "total": total, "pairs": pairs})
}

// Serve runs the server on addr until ctx ends.
func (s *Server) Serve(ctx context.Context, addr string) error {
	srv := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		s.hub.close() // event streams never end on their own
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
}

// forwardedFor replaces RemoteAddr with the address the proxy saw, so rate
// limits and the audit log see real clients instead of the proxy.
func forwardedFor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		xff := r.Header.Values("X-Forwarded-For")
		if len(xff) > 0 {
			last := xff[len(xff)-1]
			if i := strings.LastIndexByte(last, ','); i >= 0 {
				last = last[i+1:]
			}
			if ip := net.ParseIP(strings.TrimSpace(last)); ip != nil {
				r2 := *r
				r2.RemoteAddr = net.JoinHostPort(ip.String(), "0")
				r = &r2
			}
		}
		next.ServeHTTP(w, r)
	})
}
