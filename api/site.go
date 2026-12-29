package api

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/record"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// The site panel: what the site's own team sees and does across all accounts.
// Who belongs to the team is users.staff; the role inside an account does not
// count. Two-step verification is required, and everything is logged.
//
//	GET    /api/v1/site/users?q=&before=ID&team=1    operator
//	GET    /api/v1/site/transfers?q=&user=&before=   operator  who moved how much; names only if shared
//	GET    /api/v1/site/users/{id}                   operator  one user's card
//	PUT    /api/v1/site/users/{id}/blocked  {blocked}                operator
//	POST   /api/v1/site/users/{id}/reset-mfa                         admin
//	DELETE /api/v1/site/users/{id}                                   admin
//	PUT    /api/v1/site/users/{id}/team     {role}                   owner
//	POST   /api/v1/site/team                {email, password, role}  owner
//	GET    /api/v1/site/log                                          owner
//
// The first owner is appointed on the server: cloudsync user staff EMAIL owner.

// staffRank orders the ranks: each may do what the ones below it may.
var staffRank = map[string]int{pgstate.StaffOperator: 1, pgstate.StaffAdmin: 2, pgstate.StaffOwner: 3}

// siteUsersPage is how many users one answer holds.
const siteUsersPage = 50

// site lets in the team from rank on.
func (s *Server) site(rank string, h http.HandlerFunc) http.Handler {
	return s.need(auth.Read, func(w http.ResponseWriter, r *http.Request) {
		u := who(r).user
		switch {
		case u == nil || staffRank[u.Staff] == 0:
			fail(w, http.StatusForbidden, "this page is for the team of this site")
		case !u.MFAEnrolled:
			fail(w, http.StatusForbidden, "turn on two-step verification to use this page")
		case staffRank[u.Staff] < staffRank[rank]:
			fail(w, http.StatusForbidden, "your role does not allow this")
		default:
			h(w, r)
		}
	})
}

// siteAudit notes what the team did, with the member's name, in the site's log.
func (s *Server) siteAudit(r *http.Request, action, target string) {
	if err := s.DB.Audit(pgstate.WithOrg(r.Context(), pgstate.DefaultOrg), actorOf(r), "site."+action, target, clientIP(r)); err != nil {
		log.Printf("audit: %v", err)
	}
}

// tellAccount notes in u's own account what the team did to u, without a name.
func (s *Server) tellAccount(r *http.Request, action string, u pgstate.User) {
	if err := s.DB.Audit(pgstate.WithOrg(r.Context(), u.OrgID), "FlingSync", action, u.Email, ""); err != nil {
		log.Printf("audit: %v", err)
	}
}

func (s *Server) siteUsers(w http.ResponseWriter, r *http.Request) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	list, err := s.DB.SiteUsers(r.Context(), strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q"))), r.URL.Query().Get("team") == "1", before, siteUsersPage+1)
	if err != nil {
		s.internal(w, err)
		return
	}
	total, err := s.DB.CountUsers(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	more := len(list) > siteUsersPage
	if more {
		list = list[:siteUsersPage]
	}
	writeJSON(w, 200, map[string]any{"users": list, "more": more, "total": total})
}

func (s *Server) siteTransfers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	user := pgstate.NormalizeEmail(q.Get("user"))
	if q.Get("before") == "" { // once per search, not for every page
		s.siteAudit(r, "records", strings.TrimSpace(user+" "+q.Get("q")))
	}
	s.writeRecord(w, r, pgstate.LogQuery{By: user, Ref: strings.TrimSpace(q.Get("q"))}, teamView)
}

// teamView is an entry as the team sees it: number, counts, clouds and times,
// no names, unless its owner shared it. It lists what is let through, so that
// a new field stays hidden until it is added here.
func teamView(e record.Entry) record.Entry {
	if e.Shared != nil {
		return e
	}
	return record.Entry{Kind: e.Kind, Status: transfer.Status{ID: e.ID, By: e.By, State: e.State, Files: e.Files, FilesDone: e.FilesDone,
		Skipped: e.Skipped, Bytes: e.Bytes, BytesDone: e.BytesDone, Started: e.Started, Finished: e.Finished,
		Request: transfer.Request{Items: []transfer.Item{}, Move: e.Request.Move,
			SrcConn: e.Request.SrcConn, DstConn: e.Request.DstConn}}}
}

// cardTransfers is how many of a user's transfers their card holds.
const cardTransfers = 20

// siteCard is everything the team may know about one user.
func (s *Server) siteCard(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid user id")
		return
	}
	u, err := s.DB.UserByID(r.Context(), id)
	if errors.Is(err, pgstate.ErrUserNotFound) {
		fail(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	clouds, err := s.DB.Clouds(r.Context(), u.OrgID)
	if err != nil {
		s.internal(w, err)
		return
	}
	month, total, err := s.DB.MovedBytes(r.Context(), u.OrgID, pgstate.MonthStart(time.Now()))
	if err != nil {
		s.internal(w, err)
		return
	}
	list, err := record.List(r.Context(), s.DB, pgstate.LogQuery{Org: u.OrgID, By: u.Email, Limit: cardTransfers})
	if err != nil {
		s.internal(w, err)
		return
	}
	for i := range list {
		list[i] = teamView(list[i])
	}
	s.siteAudit(r, "card", u.Email)
	writeJSON(w, 200, map[string]any{"clouds": clouds, "month_bytes": month, "total_bytes": total, "transfers": list})
}

func (s *Server) siteLog(w http.ResponseWriter, r *http.Request) {
	list, err := s.DB.SiteLog(r.Context(), 200)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"entries": list})
}

// siteTarget returns the user a request is about. Members of the team are the
// owner's business, and nobody changes the owner here.
func (s *Server) siteTarget(w http.ResponseWriter, r *http.Request) (pgstate.User, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid user id")
		return pgstate.User{}, false
	}
	u, err := s.DB.UserByID(r.Context(), id)
	owner := who(r).user.Staff == pgstate.StaffOwner
	switch {
	case errors.Is(err, pgstate.ErrUserNotFound):
		fail(w, http.StatusNotFound, "user not found")
	case err != nil:
		s.internal(w, err)
	case u.Staff != "" && !owner:
		fail(w, http.StatusForbidden, "only the owner can change members of the team")
	case u.Staff == pgstate.StaffOwner:
		fail(w, http.StatusConflict, "the owner cannot be changed here")
	default:
		return u, true
	}
	return u, false
}

func (s *Server) siteBlock(w http.ResponseWriter, r *http.Request) {
	u, ok := s.siteTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Blocked bool `json:"blocked"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if err := s.DB.SetBlocked(r.Context(), u.ID, in.Blocked); err != nil {
		s.internal(w, err)
		return
	}
	action := "unblock"
	if in.Blocked {
		action = "block"
		s.stopTransfers(u)
	}
	s.siteAudit(r, action, u.Email)
	s.tellAccount(r, "user."+action, u)
	writeJSON(w, 200, map[string]any{"id": u.ID, "blocked": in.Blocked})
}

// stopTransfers ends the copies u has running.
func (s *Server) stopTransfers(u pgstate.User) {
	if s.Transfers == nil {
		return
	}
	for _, t := range s.Transfers.List() {
		if t.Finished == nil && t.By == u.Email && t.Request.Org == u.OrgID {
			s.Transfers.Cancel(t.ID)
		}
	}
}

func (s *Server) siteResetMFA(w http.ResponseWriter, r *http.Request) {
	u, ok := s.siteTarget(w, r)
	if !ok {
		return
	}
	if err := s.DB.ResetTOTP(r.Context(), u.ID); err != nil {
		s.internal(w, err)
		return
	}
	s.siteAudit(r, "reset_mfa", u.Email)
	s.tellAccount(r, "user.reset_mfa", u)
	w.WriteHeader(http.StatusNoContent)
}

// siteEmail changes the address a user signs in with, when they ask for it.
func (s *Server) siteEmail(w http.ResponseWriter, r *http.Request) {
	u, ok := s.siteTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	email := pgstate.NormalizeEmail(in.Email)
	if !validEmail(email) {
		fail(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	switch other, err := s.DB.UserByEmail(r.Context(), email); {
	case err == nil && other.ID != u.ID:
		fail(w, http.StatusConflict, "an account with this email exists")
		return
	case err != nil && !errors.Is(err, pgstate.ErrUserNotFound):
		s.internal(w, err)
		return
	}
	s.stopTransfers(u) // they are filed under the old address
	old := u.Email
	err := s.DB.ChangeEmail(r.Context(), u, email)
	switch {
	case errors.Is(err, pgstate.ErrEmailTaken):
		fail(w, http.StatusConflict, "an account with this email exists")
		return
	case err != nil:
		s.internal(w, err)
		return
	}
	s.siteAudit(r, "email", u.Email+" -> "+email)
	// The old address hears of it: whoever holds the new one can set the
	// password, so a change nobody asked for must not go unnoticed.
	if s.SendMoved != nil {
		if err := s.SendMoved(old, email); err != nil {
			slog.Error("email change notice", "error", err)
		}
	}
	u.Email = email
	s.tellAccount(r, "user.email", u)
	w.WriteHeader(http.StatusNoContent)
}

// siteSendReset mails a user the link to choose a new password; the team does
// not set passwords itself. (With a change of email it could still take an
// account over: both are logged, and the old address is told.)
func (s *Server) siteSendReset(w http.ResponseWriter, r *http.Request) {
	u, ok := s.siteTarget(w, r)
	if !ok {
		return
	}
	if s.SendReset == nil || s.PublicURL == "" {
		fail(w, http.StatusServiceUnavailable, "this server cannot send mail")
		return
	}
	token, hash := auth.NewToken()
	fresh, err := s.DB.NewReset(r.Context(), u.ID, hash)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !fresh {
		fail(w, http.StatusTooManyRequests, "a link was sent a moment ago")
		return
	}
	if err := s.SendReset(u.Email, s.PublicURL+"/login#reset="+token, ""); err != nil {
		s.internal(w, err)
		return
	}
	s.siteAudit(r, "send_reset", u.Email)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) siteDelete(w http.ResponseWriter, r *http.Request) {
	u, ok := s.siteTarget(w, r)
	if !ok {
		return
	}
	s.stopTransfers(u)
	orgDeleted, err := s.dropUser(pgstate.WithOrg(r.Context(), u.OrgID), u.ID)
	switch {
	case errors.Is(err, pgstate.ErrLastAdmin):
		fail(w, http.StatusConflict, "this is the last admin of an account that has other users")
		return
	case err != nil:
		s.internal(w, err)
		return
	}
	s.siteAudit(r, "delete", u.Email)
	if !orgDeleted {
		s.tellAccount(r, "user.delete", u)
	}
	writeJSON(w, 200, map[string]bool{"account_deleted": orgDeleted})
}

// dropUser deletes a user, and the whole account with its last one. ctx is
// scoped to that account.
func (s *Server) dropUser(ctx context.Context, id int64) (orgDeleted bool, err error) {
	alone, err := s.DB.LastUser(ctx, id)
	if err == nil && alone && s.Conns != nil { // the clouds go too: nobody could close their links
		err = s.closeAll(ctx, 0)
	}
	if err != nil {
		return false, err
	}
	return s.DB.DeleteAccount(ctx, id)
}

// teamRole checks a rank the owner may give.
func teamRole(w http.ResponseWriter, rank string, none bool) bool {
	if rank == pgstate.StaffOperator || rank == pgstate.StaffAdmin || none && rank == "" {
		return true
	}
	fail(w, http.StatusBadRequest, "role: admin or operator")
	return false
}

func (s *Server) siteTeam(w http.ResponseWriter, r *http.Request) {
	u, ok := s.siteTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !decodeInto(w, r, &in) || !teamRole(w, in.Role, true) {
		return
	}
	if err := s.DB.SetStaff(r.Context(), u.ID, in.Role); err != nil {
		s.internal(w, err)
		return
	}
	s.siteAudit(r, "team", u.Email+" role="+in.Role)
	writeJSON(w, 200, map[string]any{"id": u.ID, "staff": in.Role})
}

// siteNewMember opens an account for a new member of the team. The owner
// hands over the password, so the address needs no proof: with an existing
// account nobody knows who registered it.
func (s *Server) siteNewMember(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !decodeInto(w, r, &in) || !teamRole(w, in.Role, false) {
		return
	}
	email := pgstate.NormalizeEmail(in.Email)
	if !validEmail(email) {
		fail(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	_, u, err := s.DB.SignUp(r.Context(), email, pgstate.OrgPersonal, email, hash)
	if errors.Is(err, pgstate.ErrEmailTaken) {
		fail(w, http.StatusConflict, err.Error())
		return
	}
	if err == nil {
		err = s.DB.SetStaff(r.Context(), u.ID, in.Role)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	s.siteAudit(r, "team", email+" role="+in.Role)
	writeJSON(w, http.StatusCreated, map[string]any{"id": u.ID, "email": email, "staff": in.Role})
}

// siteSignIns lists when a user signed in, or failed to, and from where.
func (s *Server) siteSignIns(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid user id")
		return
	}
	u, err := s.DB.UserByID(r.Context(), id)
	if errors.Is(err, pgstate.ErrUserNotFound) {
		fail(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	list, err := s.DB.SignIns(r.Context(), u.OrgID, u.Email, 50)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"entries": list})
}
