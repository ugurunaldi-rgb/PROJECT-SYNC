package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Self-service accounts (public website):
//
//	POST /api/v1/auth/signup   {email, password, account_type: personal|company, company}
//	GET  /api/v1/org           the caller's account
//	PUT  /api/v1/org           {name, require_mfa} (admins)
//
// Sign-up creates an org (a company or a personal account) whose first user
// is its admin, and signs them in. Set Server.DisableSignup to turn it off.

func validEmail(email string) bool {
	at := strings.IndexByte(email, '@')
	return at >= 1 && strings.Contains(email[at:], ".") && len(email) <= 254
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	if s.DisableSignup || s.Box == nil {
		fail(w, http.StatusForbidden, "sign-up is closed")
		return
	}
	var in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		AccountType string `json:"account_type"`
		Company     string `json:"company"`
		Invite      string `json:"invite"`
		Lang        string `json:"lang"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	ip := "ip:" + clientIP(r)
	if s.limiter.blocked("signup:" + ip) {
		fail(w, http.StatusTooManyRequests, "too many sign-ups from this address, try again later")
		return
	}
	email := pgstate.NormalizeEmail(in.Email)
	if !validEmail(email) {
		fail(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	if utf8.RuneCountInString(in.Password) < 12 {
		fail(w, http.StatusBadRequest, "password must be at least 12 characters")
		return
	}
	kind, name := pgstate.OrgPersonal, email
	if in.AccountType == pgstate.OrgCompany {
		kind, name = pgstate.OrgCompany, strings.TrimSpace(in.Company)
		if name == "" || utf8.RuneCountInString(name) > 100 {
			fail(w, http.StatusBadRequest, "company name is required (at most 100 characters)")
			return
		}
	} else if in.AccountType != "" && in.AccountType != pgstate.OrgPersonal {
		fail(w, http.StatusBadRequest, "account_type: personal or company")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		s.internal(w, err)
		return
	}
	s.limiter.fail("signup:" + ip) // counts sign-ups per address, failed or not
	_, u, err := s.DB.SignUp(r.Context(), name, kind, email, hash)
	if errors.Is(err, pgstate.ErrEmailTaken) {
		fail(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	s.invited(r, u, in.Invite, in.Lang)
	s.startSession(w, r, u, "signup")
}

func (s *Server) getOrg(w http.ResponseWriter, r *http.Request) {
	o, err := s.DB.Org(r.Context(), pgstate.OrgOf(r.Context()))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, o)
}

func (s *Server) putOrg(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string `json:"name"`
		RequireMFA bool   `json:"require_mfa"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		fail(w, http.StatusBadRequest, "name: 1-100 characters")
		return
	}
	if err := s.DB.SetOrg(r.Context(), pgstate.OrgOf(r.Context()), in.Name, in.RequireMFA); err != nil {
		s.internal(w, err)
		return
	}
	s.audit1(r, "org.update", in.Name)
	s.getOrg(w, r)
}
