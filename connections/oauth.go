package connections

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// OAuthEnabled reports whether delegated Microsoft sign-in is configured.
func (m *Manager) OAuthEnabled() bool { return m.MS.ClientID != "" && m.MS.RedirectURL != "" }

// GoogleEnabled reports whether Google Drive sign-in is configured.
func (m *Manager) GoogleEnabled() bool { return m.Google.ClientID != "" && m.Google.RedirectURL != "" }

// GoogleScopes are requested for a Google Drive sign-in (full Drive access:
// the pair may read or write anywhere the user chooses).
var GoogleScopes = []string{"https://www.googleapis.com/auth/drive"}

const stateTTL = 10 * time.Minute

// StartOAuth begins a delegated Microsoft sign-in (see StartSignIn).
func (m *Manager) StartOAuth(ctx context.Context, name, actor string) (string, error) {
	return m.StartSignIn(ctx, OneDriveOAuth, name, actor)
}

// StartSignIn begins a sign-in for a new connection of kind (OneDriveOAuth or
// GDriveOAuth) named name and returns the URL to send the browser to.
// Authorization code + PKCE; the state is single use and expires after ten minutes.
func (m *Manager) StartSignIn(ctx context.Context, kind, name, actor string) (string, error) {
	switch kind {
	case OneDriveOAuth:
		if !m.OAuthEnabled() {
			return "", errors.New("Microsoft sign-in is not configured (CLOUDSYNC_MS_CLIENT_ID, CLOUDSYNC_MS_CLIENT_SECRET, CLOUDSYNC_PUBLIC_URL)")
		}
	case GDriveOAuth:
		if !m.GoogleEnabled() {
			return "", errors.New("Google sign-in is not configured (CLOUDSYNC_GOOGLE_CLIENT_ID, CLOUDSYNC_GOOGLE_CLIENT_SECRET, CLOUDSYNC_PUBLIC_URL)")
		}
	default:
		return "", fmt.Errorf("kind %q has no sign-in", kind)
	}
	if _, err := m.DB.ConnectionByName(ctx, name); err == nil {
		return "", pgstate.ErrConnExists
	}
	state, hash := auth.NewToken()
	verifier := oauth2.GenerateVerifier()
	if kind == GDriveOAuth {
		err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{ConnName: name, Kind: GDriveOAuth, Actor: actor,
			Meta: map[string]string{}, Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
		if err != nil {
			return "", err
		}
		// offline + consent: Google returns a refresh token on every sign-in.
		return m.googleConfig().AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.AccessTypeOffline,
			oauth2.SetAuthURLParam("prompt", "consent select_account")), nil
	}
	tenant := m.MS.Tenant
	if tenant == "" {
		tenant = "organizations"
	}
	err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{ConnName: name, Kind: OneDriveOAuth, Actor: actor,
		Meta: map[string]string{"tenant_id": tenant}, Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
	if err != nil {
		return "", err
	}
	return m.oauthConfig(tenant).AuthCodeURL(state, oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "select_account")), nil
}

// FinishOAuth completes the sign-in started with state, stores the connection
// (refresh token sealed) and returns it with the acting user.
func (m *Manager) FinishOAuth(ctx context.Context, state, code string) (pgstate.Connection, string, error) {
	if state == "" || code == "" {
		return pgstate.Connection{}, "", errors.New("sign-in response is incomplete")
	}
	hash := auth.HashToken(state)
	st, err := m.DB.TakeOAuthState(ctx, hash)
	if err != nil {
		return pgstate.Connection{}, "", err
	}
	verifier, err := m.Box.OpenAD(st.Verifier, "oauth:"+hash)
	if err != nil {
		return pgstate.Connection{}, st.Actor, err
	}
	cfg, idp, lookup := m.oauthConfig(st.Meta["tenant_id"]), "Microsoft", m.account
	if st.Kind == GDriveOAuth {
		cfg, idp, lookup = m.googleConfig(), "Google", m.googleAccount
	}
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return pgstate.Connection{}, st.Actor, fmt.Errorf("%s sign-in failed: %w", idp, err)
	}
	if tok.RefreshToken == "" {
		return pgstate.Connection{}, st.Actor, fmt.Errorf("%s returned no refresh token (offline access not granted)", idp)
	}
	meta := st.Meta
	if meta == nil {
		meta = map[string]string{}
	}
	if acct := lookup(ctx, cfg.Client(ctx, tok)); acct != "" {
		meta["account"] = acct
	}
	c := pgstate.Connection{Name: st.ConnName, Kind: st.Kind, Meta: meta, CreatedBy: st.Actor,
		Sealed: m.seal(st.ConnName, Secret{RefreshToken: tok.RefreshToken})}
	id, err := m.DB.CreateConnection(ctx, c)
	if err != nil {
		return c, st.Actor, err
	}
	c, err = m.DB.Connection(ctx, id)
	return c, st.Actor, err
}

// CancelOAuth discards a pending sign-in (the user declined at Microsoft).
func (m *Manager) CancelOAuth(ctx context.Context, state string) {
	_, _ = m.DB.TakeOAuthState(ctx, auth.HashToken(state))
}

// account returns the signed-in user's UPN, or "" (best effort, display only).
func (m *Manager) account(ctx context.Context, hc *http.Client) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.graph()+"/me?$select=userPrincipalName", nil)
	if err != nil {
		return ""
	}
	resp, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var me struct {
		UPN string `json:"userPrincipalName"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&me) != nil {
		return ""
	}
	return me.UPN
}

func (m *Manager) googleConfig() *oauth2.Config {
	authURL, tokenURL := m.GoogleAuthURL, m.GoogleTokenURL
	if authURL == "" {
		authURL = "https://accounts.google.com/o/oauth2/v2/auth"
	}
	if tokenURL == "" {
		tokenURL = "https://oauth2.googleapis.com/token"
	}
	return &oauth2.Config{ClientID: m.Google.ClientID, ClientSecret: m.Google.ClientSecret, RedirectURL: m.Google.RedirectURL,
		Scopes: GoogleScopes, Endpoint: oauth2.Endpoint{AuthURL: authURL, TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams}}
}

// googleAccount returns the signed-in Google user's e-mail, or "" (display only).
func (m *Manager) googleAccount(ctx context.Context, hc *http.Client) string {
	base := strings.TrimRight(m.DriveURL, "/")
	if base == "" {
		base = "https://www.googleapis.com/drive/v3"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/about?fields=user(emailAddress)", nil)
	if err != nil {
		return ""
	}
	resp, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var about struct {
		User struct {
			Email string `json:"emailAddress"`
		} `json:"user"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&about) != nil {
		return ""
	}
	return about.User.Email
}
