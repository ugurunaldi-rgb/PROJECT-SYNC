package connections

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// OAuthEnabled reports whether delegated Microsoft sign-in is configured.
func (m *Manager) OAuthEnabled() bool { return m.MS.ClientID != "" && m.MS.RedirectURL != "" }

const stateTTL = 10 * time.Minute

// StartOAuth begins a delegated Microsoft sign-in for a new connection named
// name and returns the URL to send the browser to. Authorization code + PKCE;
// the state is single use and expires after ten minutes.
func (m *Manager) StartOAuth(ctx context.Context, name, actor string) (string, error) {
	if !m.OAuthEnabled() {
		return "", errors.New("Microsoft sign-in is not configured (CLOUDSYNC_MS_CLIENT_ID, CLOUDSYNC_MS_CLIENT_SECRET, CLOUDSYNC_PUBLIC_URL)")
	}
	if _, err := m.DB.ConnectionByName(ctx, name); err == nil {
		return "", pgstate.ErrConnExists
	}
	tenant := m.MS.Tenant
	if tenant == "" {
		tenant = "organizations"
	}
	state, hash := auth.NewToken()
	verifier := oauth2.GenerateVerifier()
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
	cfg := m.oauthConfig(st.Meta["tenant_id"])
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return pgstate.Connection{}, st.Actor, fmt.Errorf("Microsoft sign-in failed: %w", err)
	}
	if tok.RefreshToken == "" {
		return pgstate.Connection{}, st.Actor, errors.New("Microsoft returned no refresh token (offline_access not granted)")
	}
	meta := st.Meta
	if upn := m.account(ctx, cfg.Client(ctx, tok)); upn != "" {
		meta["account"] = upn
	}
	c := pgstate.Connection{Name: st.ConnName, Kind: OneDriveOAuth, Meta: meta, CreatedBy: st.Actor,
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
