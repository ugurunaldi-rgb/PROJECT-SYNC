package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

const (
	cookieName = "cs_session"
	sessionTTL = 12 * time.Hour
	// csrfHeader must accompany cookie-authenticated writes; browsers cannot
	// add custom headers cross-site without a CORS preflight we never allow.
	csrfHeader = "X-CloudSync"
	maxFails   = 5
	failWindow = 15 * time.Minute
)

// preMFA marks routes reachable after the password step, before TOTP.
const preMFA auth.Action = -1

type principal struct {
	actor     string
	role      auth.Role
	user      *pgstate.User // nil for the API token
	tokenHash string        // session token hash
	mfaOK     bool
}

type ctxKey struct{}

func who(r *http.Request) *principal { p, _ := r.Context().Value(ctxKey{}).(*principal); return p }

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) audit1(r *http.Request, action, target string) {
	actor := "anonymous"
	if p := who(r); p != nil {
		actor = p.actor
	}
	if err := s.DB.Audit(r.Context(), actor, action, target, clientIP(r)); err != nil {
		log.Printf("audit: %v", err)
	}
}

// need authenticates the caller and checks that its role allows action.
func (s *Server) need(action auth.Action, h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.authenticate(w, r)
		if !ok {
			return
		}
		if action != preMFA {
			if !p.mfaOK {
				fail(w, http.StatusUnauthorized, "mfa required")
				return
			}
			if !p.role.Can(action) {
				fail(w, http.StatusForbidden, "your role does not allow this")
				return
			}
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, p)
		org := pgstate.DefaultOrg // API token: the operator's own org
		if p.user != nil {
			org = p.user.OrgID
		}
		r = r.WithContext(pgstate.WithOrg(ctx, org))
		topic := changeTopic(r)
		if topic == "" {
			h(w, r)
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		h(sw, r)
		if sw.code < 300 {
			s.announce(r.Context(), topic)
		}
	})
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (*principal, bool) {
	if got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		if s.Token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) == 1 {
			return &principal{actor: "api-token", role: auth.Admin, mfaOK: true}, true
		}
		// Mobile apps send their session token as a bearer token (no cookie,
		// so no CSRF header either).
		if got != "" {
			hash := auth.HashToken(got)
			sess, u, err := s.DB.Session(r.Context(), hash)
			if err == nil {
				return &principal{actor: u.Email, role: auth.Role(u.Role), user: &u, tokenHash: hash, mfaOK: sess.MFAOK}, true
			}
			if !errors.Is(err, pgstate.ErrUserNotFound) {
				s.internal(w, err)
				return nil, false
			}
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="cloudsync"`)
		fail(w, http.StatusUnauthorized, "invalid token")
		return nil, false
	}
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		fail(w, http.StatusUnauthorized, "login required")
		return nil, false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get(csrfHeader) != "1" {
		fail(w, http.StatusForbidden, "missing "+csrfHeader+" header")
		return nil, false
	}
	hash := auth.HashToken(c.Value)
	sess, u, err := s.DB.Session(r.Context(), hash)
	if err != nil {
		if !errors.Is(err, pgstate.ErrUserNotFound) {
			s.internal(w, err)
			return nil, false
		}
		s.clearCookie(w)
		fail(w, http.StatusUnauthorized, "session expired")
		return nil, false
	}
	return &principal{actor: u.Email, role: auth.Role(u.Role), user: &u, tokenHash: hash, mfaOK: sess.MFAOK}, true
}

func (s *Server) setCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: !s.InsecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds())})
}

func (s *Server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: !s.InsecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

// limiter counts recent failures per key (email, IP, user) in memory.
type limiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func (l *limiter) blocked(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-failWindow)
	for _, k := range keys {
		var keep []time.Time
		for _, t := range l.fails[k] {
			if t.After(cut) {
				keep = append(keep, t)
			}
		}
		if l.fails == nil {
			l.fails = map[string][]time.Time{}
		}
		l.fails[k] = keep
		limit := maxFails
		if strings.HasPrefix(k, "ip:") { // shared NAT addresses get more room
			limit = maxFails * 4
		}
		if len(keep) >= limit {
			return true
		}
	}
	return false
}

func (l *limiter) fail(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	for _, k := range keys {
		l.fails[k] = append(l.fails[k], time.Now())
	}
}

func (l *limiter) reset(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		delete(l.fails, k)
	}
}

func decodeInto(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

type meResponse struct {
	Email       string `json:"email"`
	Role        string `json:"role"`
	MFAEnrolled bool   `json:"mfa_enrolled"`
	MFAOK       bool   `json:"mfa_ok"`
	// NoPassword: signs in with Google or Microsoft and has set no password.
	NoPassword bool `json:"no_password,omitempty"`
	// MailTell: which endings of a transfer are mailed to this user.
	MailTell string `json:"mail_tell,omitempty"`
	TermsDue bool   `json:"terms_due,omitempty"`
	// Staff is the rank in the site's own team, see site.go.
	Staff string       `json:"staff,omitempty"`
	Org   *pgstate.Org `json:"org,omitempty"`
	// SessionToken is returned instead of a cookie to the mobile apps
	// (request header X-CloudSync-Client: app); they send it as a bearer token.
	SessionToken string `json:"session_token,omitempty"`
}

func meOf(u pgstate.User, org pgstate.Org, mfaOK bool) meResponse {
	return meResponse{Email: u.Email, Role: u.Role, MFAEnrolled: u.MFAEnrolled, MFAOK: mfaOK, NoPassword: u.PasswordHash == "", Org: &org, Staff: u.Staff, MailTell: u.MailTell, TermsDue: u.TermsDue}
}

// appClient reports a request from the mobile apps.
func appClient(r *http.Request) bool { return r.Header.Get("X-CloudSync-Client") == "app" }

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Link     string `json:"link"` // the app's held sign-in, see linkPending
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if s.Box == nil {
		fail(w, http.StatusServiceUnavailable, "user logins are not configured on this server")
		return
	}
	email := pgstate.NormalizeEmail(in.Email)
	keys := []string{"email:" + email, "ip:" + clientIP(r)}
	if s.limiter.blocked(keys...) {
		fail(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}
	u, err := s.DB.UserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, pgstate.ErrUserNotFound) {
		s.internal(w, err)
		return
	}
	right := auth.CheckPassword(u.PasswordHash, in.Password)
	if right && u.Blocked { // only those who know the password learn this
		fail(w, http.StatusForbidden, loginErrors["blocked"])
		return
	}
	if !right || u.Disabled {
		s.limiter.fail(keys...)
		if u.ID != 0 {
			_ = s.DB.Audit(pgstate.WithOrg(r.Context(), u.OrgID), email, "login.fail", "", clientIP(r))
		}
		fail(w, http.StatusUnauthorized, "wrong email or password")
		return
	}
	s.limiter.reset(keys[0])
	if err := s.linkPending(w, r, u, in.Link); err != nil {
		s.internal(w, err)
		return
	}
	s.startSession(w, r, u, "login.password")
}

// startSession signs u in and answers with who they are.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u pgstate.User, event string) {
	resp, err := s.openSession(w, r, u, event)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, resp)
}

// openSession creates u's session and sets its cookie. MFA is asked when the
// user enrolled it or their account requires it; otherwise the session is
// complete at once.
func (s *Server) openSession(w http.ResponseWriter, r *http.Request, u pgstate.User, event string) (meResponse, error) {
	ctx := pgstate.WithOrg(r.Context(), u.OrgID)
	org, err := s.DB.Org(ctx, u.OrgID)
	if err != nil {
		return meResponse{}, err
	}
	token, hash := auth.NewToken()
	if err := s.DB.CreateSession(ctx, hash, u.ID, sessionTTL); err != nil {
		return meResponse{}, err
	}
	mfaOK := !u.MFAEnrolled && !org.RequireMFA
	if mfaOK {
		if err := s.DB.MarkSessionMFA(ctx, hash); err != nil {
			return meResponse{}, err
		}
	}
	resp := meOf(u, org, mfaOK)
	if appClient(r) {
		resp.SessionToken = token
	} else {
		s.setCookie(w, token)
	}
	_ = s.DB.Audit(ctx, u.Email, event, "", clientIP(r))
	return resp, nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		writeJSON(w, 200, meResponse{Email: p.actor, Role: string(p.role), MFAEnrolled: true, MFAOK: true})
		return
	}
	org, err := s.DB.Org(r.Context(), p.user.OrgID)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, meOf(*p.user, org, p.mfaOK))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if p := who(r); p.tokenHash != "" {
		if err := s.DB.DeleteSession(r.Context(), p.tokenHash); err != nil {
			s.internal(w, err)
			return
		}
	}
	if !appClient(r) {
		s.clearCookie(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) mfaSetup(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil || p.user.MFAEnrolled {
		fail(w, http.StatusConflict, "mfa is already set up; an admin can reset it")
		return
	}
	secret, ok := s.openPending(p.user.TOTPPending, time.Now())
	if !ok {
		secret = auth.NewTOTPSecret()
		sealed := s.Box.Seal(secret + "|" + strconv.FormatInt(time.Now().Unix(), 10))
		if err := s.DB.SetTOTPPending(r.Context(), p.user.ID, sealed); err != nil {
			s.internal(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]string{"secret": secret, "uri": auth.TOTPURI(totpIssuer(r), p.user.Email, secret)})
}

// pendingTTL is how long setup keeps offering the same secret, so that
// reloading the page does not invalidate a QR code already scanned.
const pendingTTL = time.Hour

// openPending returns the secret of an unfinished setup if it is still fresh.
// The sealed value is "secret|unix time".
func (s *Server) openPending(sealed string, now time.Time) (string, bool) {
	if sealed == "" {
		return "", false
	}
	plain, err := s.Box.Open(sealed)
	if err != nil {
		return "", false
	}
	secret, at, _ := strings.Cut(plain, "|")
	sec, err := strconv.ParseInt(at, 10, 64)
	return secret, err == nil && now.Sub(time.Unix(sec, 0)) < pendingTTL
}

// totpIssuer names this installation, so entries for two servers with the same
// email can be told apart in the authenticator app. The port is left out: a
// colon would end the issuer part of the label.
func totpIssuer(r *http.Request) string {
	host := (&url.URL{Host: r.Host}).Hostname()
	if host == "" || strings.Contains(host, ":") {
		return "FlingSync"
	}
	return "FlingSync (" + host + ")"
}

func (s *Server) mfaVerify(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		fail(w, http.StatusBadRequest, "not a user session")
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	key := "mfa:" + strconv.FormatInt(p.user.ID, 10)
	if s.limiter.blocked(key) {
		fail(w, http.StatusTooManyRequests, "too many failed codes, try again later")
		return
	}
	u := p.user
	sealed, enrolling := u.TOTPSealed, false
	if sealed == "" {
		sealed, enrolling = u.TOTPPending, true
	}
	if sealed == "" {
		fail(w, http.StatusConflict, "start mfa setup first")
		return
	}
	secret, err := s.Box.Open(sealed)
	if err != nil {
		s.internal(w, err)
		return
	}
	last := u.TOTPLastStep
	if enrolling {
		secret, _, _ = strings.Cut(secret, "|") // see openPending
		last = 0
	}
	step, ok := auth.VerifyTOTP(secret, in.Code, time.Now(), last)
	if ok && enrolling {
		err = s.DB.EnrollTOTP(r.Context(), u.ID, step, sealed, s.Box.Seal(secret))
	} else if ok {
		ok, err = s.DB.UseTOTPStep(r.Context(), u.ID, step)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if !ok {
		s.limiter.fail(key)
		_ = s.DB.Audit(r.Context(), u.Email, "login.mfa_fail", "", clientIP(r))
		fail(w, http.StatusUnauthorized, "invalid code")
		return
	}
	s.limiter.reset(key)
	if err := s.DB.MarkSessionMFA(r.Context(), p.tokenHash); err != nil {
		s.internal(w, err)
		return
	}
	action := "login.mfa"
	if enrolling {
		action = "mfa.enroll"
	}
	_ = s.DB.Audit(r.Context(), u.Email, action, "", clientIP(r))
	org, err := s.DB.Org(r.Context(), u.OrgID)
	if err != nil {
		s.internal(w, err)
		return
	}
	u.MFAEnrolled = true
	writeJSON(w, 200, meOf(*u, org, true))
}

// mfaDisable turns two-step verification off for who chose to have it: a current
// code proves the phone is at hand. Accounts that require it keep it.
func (s *Server) mfaDisable(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil || !p.user.MFAEnrolled {
		fail(w, http.StatusConflict, "two-step verification is not on")
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	u := p.user
	org, err := s.DB.Org(r.Context(), u.OrgID)
	if err != nil {
		s.internal(w, err)
		return
	}
	if org.RequireMFA {
		fail(w, http.StatusConflict, "your account requires two-step verification")
		return
	}
	key := "mfa:" + strconv.FormatInt(u.ID, 10)
	if s.limiter.blocked(key) {
		fail(w, http.StatusTooManyRequests, "too many failed codes, try again later")
		return
	}
	secret, err := s.Box.Open(u.TOTPSealed)
	if err != nil {
		s.internal(w, err)
		return
	}
	step, ok := auth.VerifyTOTP(secret, in.Code, time.Now(), u.TOTPLastStep)
	if ok {
		ok, err = s.DB.UseTOTPStep(r.Context(), u.ID, step)
	}
	if err == nil && ok {
		err = s.DB.DisableTOTP(r.Context(), u.ID)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if !ok { // not 401: the session is fine, only the code is not
		s.limiter.fail(key)
		_ = s.DB.Audit(r.Context(), u.Email, "login.mfa_fail", "", clientIP(r))
		fail(w, http.StatusBadRequest, "invalid code")
		return
	}
	s.limiter.reset(key)
	_ = s.DB.Audit(r.Context(), u.Email, "mfa.disable", "", clientIP(r))
	u.MFAEnrolled = false
	writeJSON(w, 200, meOf(*u, org, true))
}

// acceptTerms records that the person read and accepted the terms: for the
// account (cloud ""), or for one cloud before it is connected.
func (s *Server) acceptTerms(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		fail(w, http.StatusBadRequest, "not a user session")
		return
	}
	var in struct {
		Cloud   string `json:"cloud"`
		Version string `json:"version"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if in.Version == "" || len(in.Version) > 20 || len(in.Cloud) > 100 {
		fail(w, http.StatusBadRequest, "give the version of the terms")
		return
	}
	if err := s.DB.Accept(r.Context(), p.user.ID, in.Cloud, in.Version); err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "terms.accept", in.Cloud)
	if in.Cloud == "" {
		p.user.TermsDue = false
	}
	org, err := s.DB.Org(r.Context(), p.user.OrgID)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, meOf(*p.user, org, true))
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		fail(w, http.StatusBadRequest, "not a user session")
		return
	}
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	// Users who sign in with Google or Microsoft set their first password here.
	if p.user.PasswordHash != "" && !auth.CheckPassword(p.user.PasswordHash, in.Current) {
		fail(w, http.StatusUnauthorized, "current password is wrong")
		return
	}
	hash, err := auth.HashPassword(in.New)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.DB.SetPassword(r.Context(), p.user.ID, hash); err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "user.password", p.user.Email)
	w.WriteHeader(http.StatusNoContent)
}

// deleteAccount deletes the caller's own user (and the whole account when
// they are its last user), confirmed with their password, or with their email
// address when they have none.
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		fail(w, http.StatusBadRequest, "not a user session")
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if p.user.PasswordHash == "" {
		if pgstate.NormalizeEmail(in.Password) != p.user.Email {
			fail(w, http.StatusUnauthorized, "type your email address to confirm")
			return
		}
	} else if !auth.CheckPassword(p.user.PasswordHash, in.Password) {
		fail(w, http.StatusUnauthorized, "password is wrong")
		return
	}
	orgDeleted, err := s.dropUser(r.Context(), p.user.ID)
	switch {
	case errors.Is(err, pgstate.ErrLastAdmin):
		fail(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		s.internal(w, err)
		return
	}
	if !orgDeleted {
		s.audit1(r, "user.delete_self", p.user.Email)
		s.announce(r.Context(), "users")
	}
	if !appClient(r) {
		s.clearCookie(w)
	}
	writeJSON(w, 200, map[string]bool{"account_deleted": orgDeleted})
}

// ---- user management (admin) ----

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	us, err := s.DB.Users(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, us)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	email := pgstate.NormalizeEmail(in.Email)
	if !strings.Contains(email, "@") || len(email) > 254 {
		fail(w, http.StatusBadRequest, "invalid email")
		return
	}
	role, err := auth.ParseRole(in.Role)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.DB.UserByEmail(r.Context(), email); err == nil {
		fail(w, http.StatusConflict, "a user with this email exists")
		return
	}
	u, err := s.DB.CreateUser(r.Context(), email, hash, string(role))
	if err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "user.create", email+" ("+string(role)+")")
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) targetUser(w http.ResponseWriter, r *http.Request) (pgstate.User, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid user id")
		return pgstate.User{}, false
	}
	u, err := s.DB.UserByID(r.Context(), id)
	if err == nil && u.OrgID != pgstate.OrgOf(r.Context()) {
		err = pgstate.ErrUserNotFound // another customer's user
	}
	if errors.Is(err, pgstate.ErrUserNotFound) {
		fail(w, http.StatusNotFound, "user not found")
		return u, false
	}
	if err != nil {
		s.internal(w, err)
		return u, false
	}
	return u, true
}

// lastAdminGuard refuses changes that would leave no enabled admin.
func (s *Server) lastAdminGuard(w http.ResponseWriter, r *http.Request, u pgstate.User, stillAdmin bool) bool {
	if u.Role != string(auth.Admin) || u.Disabled || stillAdmin {
		return true
	}
	n, err := s.DB.CountAdmins(r.Context())
	if err != nil {
		s.internal(w, err)
		return false
	}
	if n <= 1 {
		fail(w, http.StatusConflict, "this is the last admin")
		return false
	}
	return true
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.targetUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Role     string `json:"role"`
		Disabled bool   `json:"disabled"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	role, err := auth.ParseRole(in.Role)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if p := who(r); p.user != nil && p.user.ID == u.ID && (in.Disabled || role != auth.Admin) {
		fail(w, http.StatusConflict, "you cannot demote or disable yourself")
		return
	}
	if !s.lastAdminGuard(w, r, u, role == auth.Admin && !in.Disabled) {
		return
	}
	if err := s.DB.UpdateUser(r.Context(), u.ID, string(role), in.Disabled); err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "user.update", u.Email+" role="+string(role)+" disabled="+strconv.FormatBool(in.Disabled))
	u, _ = s.DB.UserByID(r.Context(), u.ID)
	writeJSON(w, 200, u)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.targetUser(w, r)
	if !ok {
		return
	}
	if p := who(r); p.user != nil && p.user.ID == u.ID {
		fail(w, http.StatusConflict, "you cannot delete yourself")
		return
	}
	if !s.lastAdminGuard(w, r, u, false) {
		return
	}
	if err := s.DB.DeleteUser(r.Context(), u.ID); err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "user.delete", u.Email)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resetMFA(w http.ResponseWriter, r *http.Request) {
	u, ok := s.targetUser(w, r)
	if !ok {
		return
	}
	if err := s.DB.ResetTOTP(r.Context(), u.ID); err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "user.reset_mfa", u.Email)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	entries, err := s.DB.AuditLog(r.Context(), 200)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, entries)
}

func (s *Server) setMail(w http.ResponseWriter, r *http.Request) {
	p := who(r)
	if p.user == nil {
		fail(w, http.StatusBadRequest, "not a user session")
		return
	}
	var in struct {
		Tell string `json:"tell"`
		Lang string `json:"lang"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	switch in.Tell {
	case "all", "stopped", "finished", "daily", "never":
	default:
		fail(w, http.StatusBadRequest, "tell must be all, stopped, finished, daily or never")
		return
	}
	if err := s.DB.SetMailTell(r.Context(), p.user.ID, in.Tell, in.Lang[:min(len(in.Lang), 2)]); err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
