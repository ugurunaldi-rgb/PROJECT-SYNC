package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Sign-in and sign-up with a Google or Microsoft account:
//
//	GET  /api/v1/auth/providers     {google: bool, microsoft: bool}
//	POST /api/v1/auth/oauth/start   {provider, account_type, company} -> {url}
//	POST /api/v1/auth/oauth/finish  {state, code, browser}            (the mobile app)
//
// The provider sends the browser back to the address shared with cloud
// connections (oauthCallback), which hands sign-ins to loginCallback. The
// first sign-in creates an account, or opens the one that has its email address.
//
// Sign-up does not verify addresses, so whoever registered one with a password
// may not be its owner, and could be waiting for the owner to add their clouds.
// An account is therefore linked at once only when both sides are sure whose
// address it is (canLink). Otherwise its password must be entered one time
// (linkPending). Two-factor authentication is asked either way.
//
// The mobile app cannot read the cookies of the phone's browser, and Google
// refuses sign-ins inside an app. So the app gets the browser's secret itself
// (start), the callback sends the provider's answer on to the app's own address,
// and the app finishes. Another app that catches the answer lacks the secret.

const oauthCookie = "cs_oauth"
const linkCookie = "cs_link" // a sign-in waiting for the account's password
const loginPath = "/api/v1/auth/login"
const callbackPath = "/api/v1/connections/oauth/callback"
const appLoginURL = "flingsync://login" // scheme: mobile/app.config.ts

// loginErrors has the words for the mobile app. The website gets only the code
// and has its own, translated (web/src/Login.tsx).
var loginErrors = map[string]string{
	"failed":   "The sign-in did not complete. Please try again.",
	"exists":   "You already have an account with this email. Enter its password once to link it; after that this button signs you in directly.",
	"work":     "Microsoft work and school accounts can't be used to sign in yet. Create an account with your email, then connect your work OneDrive.",
	"closed":   "Sign-up is closed.",
	"busy":     "Too many sign-ups from this address. Try again later.",
	"disabled": "This user is disabled. Ask your admin.",
	"blocked":  "This account is blocked. Write to info@flingsync.com.",
}

func (s *Server) loginProviders(w http.ResponseWriter, _ *http.Request) {
	on := func(p string) bool { return s.Box != nil && s.Conns != nil && s.Conns.LoginEnabled(p) }
	writeJSON(w, 200, map[string]bool{"google": on(connections.LoginGoogle), "microsoft": on(connections.LoginMicrosoft)})
}

func (s *Server) loginStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider    string `json:"provider"`
		AccountType string `json:"account_type"`
		Company     string `json:"company"`
		Invite      string `json:"invite"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if s.Box == nil || s.Conns == nil || !s.Conns.LoginEnabled(in.Provider) {
		fail(w, http.StatusServiceUnavailable, "this sign-in is not configured on the server")
		return
	}
	in.Company = strings.TrimSpace(in.Company)
	if in.AccountType == pgstate.OrgCompany && (in.Company == "" || utf8.RuneCountInString(in.Company) > 100) {
		fail(w, http.StatusBadRequest, "company name is required (at most 100 characters)")
		return
	}
	key := "ip:oauth:" + clientIP(r) // "ip:" keys allow more, for shared addresses
	if s.limiter.blocked(key) {
		fail(w, http.StatusTooManyRequests, "too many sign-ins from this address, try again later")
		return
	}
	s.limiter.fail(key)
	browser, _ := auth.NewToken()
	u, err := s.Conns.StartLogin(r.Context(), in.Provider, browser, appClient(r), map[string]string{"account_type": in.AccountType, "company": in.Company, "invite": in.Invite})
	if err != nil {
		s.internal(w, err)
		return
	}
	if appClient(r) {
		writeJSON(w, 200, map[string]string{"url": u, "browser": browser})
		return
	}
	// Lax: the cookie must arrive when the provider redirects back.
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: browser, Path: callbackPath, HttpOnly: true,
		Secure: !s.InsecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	writeJSON(w, 200, map[string]string{"url": u})
}

func (s *Server) loginCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	app := connections.IsAppLoginState(q.Get("state"))
	if !app {
		http.SetCookie(w, &http.Cookie{Name: oauthCookie, Path: callbackPath, HttpOnly: true,
			Secure: !s.InsecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	}
	if q.Get("error") != "" {
		s.Conns.CancelOAuth(r.Context(), q.Get("state"))
		to := "/login"
		if app {
			to = appLoginURL
		}
		http.Redirect(w, r, to+"?error=cancelled", http.StatusSeeOther)
		return
	}
	if app {
		answer := url.Values{"state": {q.Get("state")}, "code": {q.Get("code")}}
		http.Redirect(w, r, appLoginURL+"?"+answer.Encode(), http.StatusSeeOther)
		return
	}
	browser := ""
	if c, err := r.Cookie(oauthCookie); err == nil {
		browser = c.Value
	}
	s.completeLogin(w, r, q.Get("state"), q.Get("code"), browser)
}

// loginFinish completes a sign-in for the mobile app. A browser must not get
// here: any page could then sign its visitor in to an account of its own choice.
func (s *Server) loginFinish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State   string `json:"state"`
		Code    string `json:"code"`
		Browser string `json:"browser"`
	}
	if !decodeInto(w, r, &in) {
		return
	}
	if !appClient(r) {
		fail(w, http.StatusForbidden, "only the mobile app signs in this way")
		return
	}
	if s.Box == nil || s.Conns == nil {
		fail(w, http.StatusServiceUnavailable, "this sign-in is not configured on the server")
		return
	}
	s.completeLogin(w, r, in.State, in.Code, in.Browser)
}

// completeLogin opens the account of a finished sign-in: the website is sent
// on to its next page, the mobile app gets JSON.
func (s *Server) completeLogin(w http.ResponseWriter, r *http.Request, state, code, browser string) {
	// The page turns the code into text: an address must not be able to put
	// words of its own on the sign-in page.
	back := func(code string) {
		if appClient(r) {
			fail(w, http.StatusForbidden, loginErrors[code])
			return
		}
		http.Redirect(w, r, "/login?error="+code, http.StatusSeeOther)
	}
	l, err := s.Conns.FinishLogin(r.Context(), state, code, browser)
	if errors.Is(err, connections.ErrWorkAccount) {
		back("work")
		return
	}
	if err != nil {
		fmt.Printf("sign-in: %v\n", err)
		back("failed")
		return
	}
	event := "login." + l.Provider
	u, err := s.DB.UserByIdentity(r.Context(), l.Provider, l.Subject)
	if errors.Is(err, pgstate.ErrUserNotFound) {
		u, err = s.DB.UserByEmail(r.Context(), l.Email)
		if err == nil {
			ok, err := s.canLink(r.Context(), u, l)
			if err != nil {
				s.internal(w, err)
				return
			}
			if !ok {
				held, err := s.holdLink(l)
				if err != nil {
					s.internal(w, err)
					return
				}
				if appClient(r) {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": loginErrors["exists"], "link": held})
					return
				}
				http.SetCookie(w, &http.Cookie{Name: linkCookie, Value: held, Path: loginPath, HttpOnly: true,
					Secure: !s.InsecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: 600})
				back("exists")
				return
			}
			if !u.Disabled {
				if err := s.link(r, u, l.Provider, l.Subject); err != nil {
					s.internal(w, err)
					return
				}
			}
		}
	}
	if errors.Is(err, pgstate.ErrUserNotFound) {
		event = "signup." + l.Provider
		if s.DisableSignup {
			back("closed")
			return
		}
		key := "signup:ip:" + clientIP(r)
		if s.limiter.blocked(key) {
			back("busy")
			return
		}
		s.limiter.fail(key)
		kind, name := pgstate.OrgPersonal, l.Email
		if l.Meta["account_type"] == pgstate.OrgCompany {
			kind, name = pgstate.OrgCompany, l.Meta["company"]
		}
		_, u, err = s.DB.SignUpWith(r.Context(), name, kind, l.Email, l.Provider, l.Subject)
		if errors.Is(err, pgstate.ErrEmailTaken) {
			back("exists")
			return
		}
		if err == nil {
			if l.EmailOwned {
				if e := s.DB.MarkEmailOK(r.Context(), u.ID); e != nil {
					slog.Error("confirm address", "error", e)
				}
			}
			if e := s.DB.SetInviter(r.Context(), u.OrgID, l.Meta["invite"]); e != nil {
				slog.Error("invitation", "error", e)
			}
		}
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if u.Blocked {
		back("blocked")
		return
	}
	if u.Disabled {
		back("disabled")
		return
	}
	me, err := s.openSession(w, r, u, event)
	switch {
	case err != nil:
		s.internal(w, err)
	case appClient(r):
		writeJSON(w, 200, me)
	default:
		http.Redirect(w, r, "/app", http.StatusSeeOther)
	}
}

// canLink reports whether l may open u, who has the same email address, without
// u's password: the provider runs that mailbox, and u's address is known to be
// right because the operator entered it or another provider confirmed it. A
// second account at the same provider is someone who got the address later.
func (s *Server) canLink(ctx context.Context, u pgstate.User, l connections.Login) (bool, error) {
	if !l.EmailOwned {
		return false, nil
	}
	linked, err := s.DB.IdentityProviders(ctx, u.ID)
	if err != nil {
		return false, err
	}
	return (u.OrgID == pgstate.DefaultOrg || len(linked) > 0) && !slices.Contains(linked, l.Provider), nil
}

func (s *Server) link(r *http.Request, u pgstate.User, provider, subject string) error {
	if err := s.DB.LinkIdentity(r.Context(), u.ID, provider, subject); err != nil {
		return err
	}
	_ = s.DB.Audit(pgstate.WithOrg(r.Context(), u.OrgID), u.Email, "user.link", provider, clientIP(r))
	return nil
}

type pendingLink struct {
	Provider, Subject, Email string
	Expires                  time.Time
}

// holdLink returns l sealed. The browser keeps it in a cookie, the mobile app
// itself, until the account's password is entered there.
func (s *Server) holdLink(l connections.Login) (string, error) {
	raw, err := json.Marshal(pendingLink{l.Provider, l.Subject, l.Email, time.Now().Add(10 * time.Minute)})
	if err != nil {
		return "", err
	}
	return s.Box.SealAD(string(raw), linkCookie), nil
}

// linkPending links the sign-in held in this browser or by the mobile app
// (held), if any, to u, who has just entered their password.
func (s *Server) linkPending(w http.ResponseWriter, r *http.Request, u pgstate.User, held string) error {
	if c, err := r.Cookie(linkCookie); err == nil {
		held = c.Value
		http.SetCookie(w, &http.Cookie{Name: linkCookie, Path: loginPath, HttpOnly: true,
			Secure: !s.InsecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	}
	if held == "" {
		return nil
	}
	var p pendingLink
	raw, err := s.Box.OpenAD(held, linkCookie)
	if err != nil || json.Unmarshal([]byte(raw), &p) != nil || time.Now().After(p.Expires) || p.Email != u.Email {
		return nil // stale or for another account: an ordinary sign-in
	}
	return s.link(r, u, p.Provider, p.Subject)
}
