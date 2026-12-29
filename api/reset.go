package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

const resetSent = "forgot:"

// forgot mails a link that sets a new password. It answers the same whether or
// not the address has a user, and does the work after answering, so neither
// the reply nor its timing tells who is registered.
func (s *Server) forgot(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Lang  string `json:"lang"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if s.SendReset == nil || s.PublicURL == "" {
		fail(w, http.StatusServiceUnavailable, "this server cannot send mail")
		return
	}
	key := resetSent + clientIP(r)
	if s.limiter.blocked(key) {
		fail(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}
	s.limiter.fail(key) // counts requests
	email := pgstate.NormalizeEmail(in.Email)
	go func() {
		ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
		defer stop()
		u, err := s.DB.UserByEmail(ctx, email)
		if err != nil || u.Disabled {
			return
		}
		token, hash := auth.NewToken()
		if ok, err := s.DB.NewReset(ctx, u.ID, hash); err != nil || !ok {
			return
		}
		// After "#", the token stays out of server and proxy logs.
		if err := s.SendReset(u.Email, s.PublicURL+"/login#reset="+token, in.Lang); err != nil {
			slog.Error("password reset mail", "error", err)
		}
	}()
	w.WriteHeader(http.StatusAccepted)
}

// resetPassword sets the password the holder of a mailed link chose and ends
// every sign-in of that user. Two-factor sign-in stays as it was.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := s.DB.TakeReset(r.Context(), auth.HashToken(in.Token))
	if err != nil {
		fail(w, http.StatusBadRequest, "this link is no longer valid; ask for a new one")
		return
	}
	if err := s.DB.SetPassword(r.Context(), id, hash); err != nil {
		s.internal(w, err)
		return
	}
	if u, err := s.DB.UserByID(r.Context(), id); err == nil { // tries with the forgotten one no longer lock them out
		s.limiter.reset("email:" + u.Email)
	}
	if err := s.DB.DeleteSessions(r.Context(), id); err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
