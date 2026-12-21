package connections

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Signing in to PROJECT SYNC itself with a Google or Microsoft account
// (OpenID Connect, authorization code + PKCE + nonce). It uses the same apps
// and redirect address as cloud connections but asks for the user's identity
// only, never for their files.

// Login providers.
const (
	LoginGoogle    = "google"
	LoginMicrosoft = "microsoft"
)

const (
	loginStatePrefix = "login." // tells the shared callback which flow a state belongs to
	loginKindPrefix  = "login_" // oauth_states.kind
	noSub            = "sign-in response has no user id"
	msPersonalTenant = "9188040d-6c67-4c5b-b112-36a304b66dad" // Microsoft accounts (outlook.com, hotmail.com...)
)

// Login is a verified identity from a sign-in, with what StartLogin was given.
type Login struct {
	Provider, Subject, Email string
	Meta                     map[string]string
}

// ErrWorkAccount refuses Microsoft work and school accounts (see identity).
var ErrWorkAccount = errors.New("Microsoft work accounts cannot be used to sign in")

// LoginEnabled reports whether signing in with provider is configured.
func (m *Manager) LoginEnabled(provider string) bool {
	switch provider {
	case LoginGoogle:
		return m.GoogleEnabled() && m.Google.ClientSecret != ""
	case LoginMicrosoft:
		return m.OAuthEnabled() && m.MS.ClientSecret != ""
	}
	return false
}

// IsLoginState reports whether a callback's state came from StartLogin.
func IsLoginState(state string) bool { return strings.HasPrefix(state, loginStatePrefix) }

func (m *Manager) loginConfig(provider string) *oauth2.Config {
	if provider == LoginGoogle {
		cfg := m.googleConfig()
		cfg.Scopes = []string{"openid", "email"}
		return cfg
	}
	cfg := m.oauthConfig(cmp.Or(m.MS.Tenant, "common"))
	cfg.Scopes = []string{"openid", "email", "profile"}
	return cfg
}

// StartLogin begins a sign-in and returns the URL to send the browser to.
// browser is a secret held in the visitor's cookie: the sign-in can only be
// finished in the browser that started it. meta comes back in Login.Meta.
func (m *Manager) StartLogin(ctx context.Context, provider, browser string, meta map[string]string) (string, error) {
	if !m.LoginEnabled(provider) {
		return "", fmt.Errorf("signing in with %q is not configured", provider)
	}
	token, _ := auth.NewToken()
	state := loginStatePrefix + token
	hash := auth.HashToken(state)
	verifier, nonce := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	stored := map[string]string{"nonce": nonce, "browser": auth.HashToken(browser)}
	for k, v := range meta {
		stored["x_"+k] = v
	}
	err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{Kind: loginKindPrefix + provider, Meta: stored,
		Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
	if err != nil {
		return "", err
	}
	return m.loginConfig(provider).AuthCodeURL(state, oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("nonce", nonce), oauth2.SetAuthURLParam("prompt", "select_account")), nil
}

// FinishLogin completes a sign-in started with StartLogin in the same browser.
func (m *Manager) FinishLogin(ctx context.Context, state, code, browser string) (Login, error) {
	if !IsLoginState(state) || code == "" || browser == "" {
		return Login{}, errors.New("sign-in response is incomplete")
	}
	hash := auth.HashToken(state)
	st, err := m.DB.TakeOAuthState(ctx, hash)
	if err != nil {
		return Login{}, err
	}
	provider, ok := strings.CutPrefix(st.Kind, loginKindPrefix)
	if !ok || !m.LoginEnabled(provider) || st.Meta["browser"] != auth.HashToken(browser) {
		return Login{}, errors.New("this sign-in was started in another browser")
	}
	verifier, err := m.Box.OpenAD(st.Verifier, "oauth:"+hash)
	if err != nil {
		return Login{}, err
	}
	cfg := m.loginConfig(provider)
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Login{}, fmt.Errorf("sign-in failed: %w", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	l, err := m.identity(provider, raw, cfg.ClientID, st.Meta["nonce"])
	if err != nil {
		return Login{}, err
	}
	l.Meta = map[string]string{}
	for k, v := range st.Meta {
		if name, ok := strings.CutPrefix(k, "x_"); ok {
			l.Meta[name] = v
		}
	}
	return l, nil
}

// identity checks an ID token's claims. Its signature is not checked: the
// token came straight from the provider's token endpoint over TLS, which
// OpenID Connect Core 3.1.3.7 accepts in its place.
func (m *Manager) identity(provider, raw, clientID, nonce string) (Login, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return Login{}, errors.New("sign-in response has no identity")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Login{}, errors.New("sign-in response is malformed")
	}
	var c struct {
		Iss, Aud, Sub, Nonce, Email, Tid, Oid string
		Exp                                   int64
		EmailVerified                         bool `json:"email_verified"`
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return Login{}, errors.New("sign-in response is malformed")
	}
	if c.Aud != clientID || c.Nonce != nonce || nonce == "" || time.Now().After(time.Unix(c.Exp, 0).Add(time.Minute)) {
		return Login{}, errors.New("sign-in response is not valid for this request")
	}
	l := Login{Provider: provider, Email: pgstate.NormalizeEmail(c.Email)}
	switch provider {
	case LoginGoogle:
		if c.Iss != "https://accounts.google.com" && c.Iss != "accounts.google.com" {
			return Login{}, errors.New("sign-in response has an unexpected issuer")
		}
		if c.Sub == "" {
			return Login{}, errors.New(noSub)
		}
		if !c.EmailVerified {
			return Login{}, errors.New("verify your email address with Google first")
		}
		l.Subject = c.Sub
	case LoginMicrosoft:
		if c.Tid == "" || c.Iss != m.authority()+"/"+c.Tid+"/v2.0" {
			return Login{}, errors.New("sign-in response has an unexpected issuer")
		}
		if c.Oid == "" {
			return Login{}, errors.New(noSub)
		}
		// A company's admin can put any address in its users' email claim, so
		// only personal accounts, whose address Microsoft verified, are taken.
		if c.Tid != msPersonalTenant {
			return Login{}, ErrWorkAccount
		}
		l.Subject = c.Tid + ":" + c.Oid
	}
	if !strings.Contains(l.Email, "@") {
		return Login{}, errors.New("the account has no email address")
	}
	return l, nil
}
