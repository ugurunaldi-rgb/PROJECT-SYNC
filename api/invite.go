package api

import (
	"log/slog"
	"net/http"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// invited notes who invited the newcomer u and mails the confirming link. A
// sign-up never fails because of it.
func (s *Server) invited(r *http.Request, u pgstate.User, code, lang string) {
	if code == "" {
		return
	}
	if err := s.DB.SetInviter(r.Context(), u.OrgID, code); err != nil {
		slog.Error("invitation", "error", err)
		return
	}
	if s.SendConfirm == nil || s.PublicURL == "" {
		return
	}
	token, hash := auth.NewToken()
	if err := s.DB.NewConfirm(r.Context(), u.ID, hash); err != nil {
		slog.Error("invitation", "error", err)
		return
	}
	go func() {
		// After "#", the token stays out of server and proxy logs.
		if err := s.SendConfirm(u.Email, s.PublicURL+"/login#confirm="+token, lang); err != nil {
			slog.Error("confirm mail", "error", err)
		}
	}()
}

func (s *Server) confirmEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	ok, err := s.DB.ConfirmEmail(r.Context(), auth.HashToken(in.Token))
	if err != nil {
		s.internal(w, err)
		return
	}
	if !ok {
		fail(w, http.StatusBadRequest, "this link is no longer valid")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getInvite(w http.ResponseWriter, r *http.Request) {
	v, err := s.DB.Invites(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, v)
}
