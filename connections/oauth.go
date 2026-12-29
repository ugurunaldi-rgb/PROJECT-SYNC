package connections

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/provider/box"
	"github.com/ugurunaldi-rgb/project-sync/provider/dropbox"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// OAuthEnabled reports whether delegated Microsoft sign-in is configured.
func (m *Manager) OAuthEnabled() bool { return m.MS.ClientID != "" && m.MS.RedirectURL != "" }

// GoogleEnabled reports whether Google Drive sign-in is configured.
func (m *Manager) GoogleEnabled() bool { return m.Google.ClientID != "" && m.Google.RedirectURL != "" }

// BoxEnabled reports whether Box sign-in is configured.
func (m *Manager) BoxEnabled() bool { return m.BoxCloud.ClientID != "" && m.BoxCloud.RedirectURL != "" }

// DropboxEnabled reports whether Dropbox sign-in is configured.
func (m *Manager) DropboxEnabled() bool {
	return m.Dropbox.ClientID != "" && m.Dropbox.RedirectURL != ""
}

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
	case GDriveOAuth, GPhotosOAuth:
		if !m.GoogleEnabled() {
			return "", errors.New("Google sign-in is not configured (CLOUDSYNC_GOOGLE_CLIENT_ID, CLOUDSYNC_GOOGLE_CLIENT_SECRET, CLOUDSYNC_PUBLIC_URL)")
		}
	case DropboxOAuth:
		if !m.DropboxEnabled() {
			return "", errors.New("Dropbox sign-in is not configured (CLOUDSYNC_DROPBOX_APP_KEY, CLOUDSYNC_DROPBOX_APP_SECRET, CLOUDSYNC_PUBLIC_URL)")
		}
	case BoxOAuth:
		if !m.BoxEnabled() {
			return "", errors.New("Box sign-in is not configured (CLOUDSYNC_BOX_CLIENT_ID, CLOUDSYNC_BOX_CLIENT_SECRET, CLOUDSYNC_PUBLIC_URL)")
		}
	case yandexSignIn:
		if !m.YandexEnabled() {
			return "", errors.New("Yandex sign-in is not configured (CLOUDSYNC_YANDEX_CLIENT_ID, CLOUDSYNC_YANDEX_CLIENT_SECRET, CLOUDSYNC_PUBLIC_URL)")
		}
	default:
		return "", fmt.Errorf("kind %q has no sign-in", kind)
	}
	if _, err := m.DB.ConnectionByName(ctx, name); err == nil {
		return "", pgstate.ErrConnExists
	}
	return m.startSignIn(ctx, kind, name, actor, nil)
}

// StartReconnect begins a new sign-in for an existing signed-in connection
// (its token expired or was revoked). On success its credentials are replaced
// in place, so the pairs that use it keep working without changes.
func (m *Manager) StartReconnect(ctx context.Context, name, actor string) (string, error) {
	c, err := m.DB.ConnectionByName(ctx, name)
	if err != nil {
		return "", err
	}
	switch c.Kind {
	case OneDriveOAuth:
		if !m.OAuthEnabled() {
			return "", errors.New("Microsoft sign-in is not configured on the server")
		}
	case GDriveOAuth, GPhotosOAuth:
		if !m.GoogleEnabled() {
			return "", errors.New("Google sign-in is not configured on the server")
		}
	case DropboxOAuth:
		if !m.DropboxEnabled() {
			return "", errors.New("Dropbox sign-in is not configured on the server")
		}
	case BoxOAuth:
		if !m.BoxEnabled() {
			return "", errors.New("Box sign-in is not configured on the server")
		}
	case WebDAVLogin:
		if !signedInYandex(c) || !m.YandexEnabled() {
			return "", fmt.Errorf("%s connections are not renewed by signing in", c.Kind)
		}
		return m.startSignIn(ctx, yandexSignIn, name, actor, map[string]string{"reconnect": "1"})
	default:
		return "", fmt.Errorf("%s connections are not renewed by signing in", c.Kind)
	}
	meta := map[string]string{"reconnect": "1"}
	if t := c.Meta["tenant_id"]; t != "" {
		meta["tenant_id"] = t
	}
	return m.startSignIn(ctx, c.Kind, name, actor, meta)
}

func (m *Manager) startSignIn(ctx context.Context, kind, name, actor string, meta map[string]string) (string, error) {
	if meta == nil {
		meta = map[string]string{}
	}
	state, hash := auth.NewToken()
	verifier := oauth2.GenerateVerifier()
	if kind == BoxOAuth {
		err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{ConnName: name, Kind: BoxOAuth, Actor: actor,
			Meta: meta, Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
		if err != nil {
			return "", err
		}
		return m.boxConfig().AuthCodeURL(state), nil
	}
	if kind == yandexSignIn {
		err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{ConnName: name, Kind: yandexSignIn, Actor: actor,
			Meta: meta, Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
		if err != nil {
			return "", err
		}
		return m.yandexConfig().AuthCodeURL(state, oauth2.SetAuthURLParam("force_confirm", "yes")), nil
	}
	if kind == DropboxOAuth {
		err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{ConnName: name, Kind: DropboxOAuth, Actor: actor,
			Meta: meta, Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
		if err != nil {
			return "", err
		}
		// token_access_type=offline: Dropbox returns a refresh token.
		return m.dropboxConfig().AuthCodeURL(state, oauth2.S256ChallengeOption(verifier),
			oauth2.SetAuthURLParam("token_access_type", "offline"), oauth2.SetAuthURLParam("force_reapprove", "true")), nil
	}
	if kind == GDriveOAuth || kind == GPhotosOAuth {
		err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{ConnName: name, Kind: kind, Actor: actor,
			Meta: meta, Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
		if err != nil {
			return "", err
		}
		// offline + consent: Google returns a refresh token on every sign-in.
		cfg := m.googleConfig()
		if kind == GPhotosOAuth {
			cfg = m.photosConfig()
		}
		return cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.AccessTypeOffline,
			oauth2.SetAuthURLParam("prompt", "consent select_account")), nil
	}
	tenant := meta["tenant_id"]
	if tenant == "" {
		tenant = m.MS.Tenant
	}
	if tenant == "" {
		tenant = "organizations"
	}
	meta["tenant_id"] = tenant
	err := m.DB.PutOAuthState(ctx, hash, pgstate.OAuthState{ConnName: name, Kind: OneDriveOAuth, Actor: actor,
		Meta: meta, Verifier: m.Box.SealAD(verifier, "oauth:"+hash)}, stateTTL)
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
	ctx = pgstate.WithOrg(ctx, st.Org) // the customer who started the sign-in
	verifier, err := m.Box.OpenAD(st.Verifier, "oauth:"+hash)
	if err != nil {
		return pgstate.Connection{}, st.Actor, err
	}
	cfg, idp, lookup := m.oauthConfig(st.Meta["tenant_id"]), "Microsoft", m.account
	switch st.Kind {
	case GDriveOAuth:
		cfg, idp, lookup = m.googleConfig(), "Google", m.googleAccount
	case GPhotosOAuth: // the picker scope does not tell who signed in
		cfg, idp, lookup = m.photosConfig(), "Google", func(context.Context, *http.Client) string { return "" }
	case BoxOAuth:
		cfg, idp, lookup = m.boxConfig(), "Box", func(ctx context.Context, hc *http.Client) string {
			return box.Account(ctx, hc, boxAPI(m.BoxAPI))
		}
	case yandexSignIn:
		cfg, idp, lookup = m.yandexConfig(), "Yandex", yandexAccount
	case DropboxOAuth:
		cfg, idp, lookup = m.dropboxConfig(), "Dropbox", func(ctx context.Context, hc *http.Client) string {
			return dropbox.Account(ctx, hc, m.DropboxAPI)
		}
	}
	var opts []oauth2.AuthCodeOption
	if st.Kind != BoxOAuth && st.Kind != yandexSignIn { // no PKCE there; the client secret authenticates
		opts = append(opts, oauth2.VerifierOption(verifier))
	}
	tok, err := cfg.Exchange(ctx, code, opts...)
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
	reconnect := meta["reconnect"] == "1"
	delete(meta, "reconnect")
	ts := cfg.TokenSource(ctx, tok)
	if acct := lookup(ctx, oauth2.NewClient(ctx, ts)); acct != "" {
		meta["account"] = acct
	}
	if t, err := ts.Token(); err == nil && t.RefreshToken != "" {
		tok = t // the lookup may have refreshed, and Box rotates refresh tokens
	}
	kind := st.Kind
	if kind == yandexSignIn {
		kind = WebDAVLogin
		meta["signin"], meta["service"] = yandexSignIn, yandexSignIn
	}
	sealed := m.seal(st.ConnName, Secret{RefreshToken: tok.RefreshToken})
	if reconnect {
		old, err := m.DB.ConnectionByName(ctx, st.ConnName)
		if err != nil {
			return old, st.Actor, err
		}
		if old.Kind != kind {
			return old, st.Actor, errors.New("connection changed during sign-in")
		}
		if err := m.DB.ReplaceConnection(ctx, old.ID, meta, sealed); err != nil {
			return old, st.Actor, err
		}
		c, err := m.DB.Connection(ctx, old.ID)
		return c, st.Actor, err
	}
	c := pgstate.Connection{Name: st.ConnName, Kind: kind, Meta: meta, CreatedBy: st.Actor,
		Sealed: sealed}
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

func (m *Manager) boxConfig() *oauth2.Config {
	return &oauth2.Config{ClientID: m.BoxCloud.ClientID, ClientSecret: m.BoxCloud.ClientSecret, RedirectURL: m.BoxCloud.RedirectURL,
		Endpoint: oauth2.Endpoint{AuthURL: cmp.Or(m.BoxAuthURL, "https://account.box.com/api/oauth2/authorize"),
			TokenURL: cmp.Or(m.BoxTokenURL, "https://api.box.com/oauth2/token"), AuthStyle: oauth2.AuthStyleInParams}}
}

func boxAPI(base string) string {
	if base == "" {
		return ""
	}
	return strings.TrimRight(base, "/") + "/2.0"
}

func (m *Manager) dropboxConfig() *oauth2.Config {
	return &oauth2.Config{ClientID: m.Dropbox.ClientID, ClientSecret: m.Dropbox.ClientSecret, RedirectURL: m.Dropbox.RedirectURL,
		Endpoint: oauth2.Endpoint{AuthURL: cmp.Or(m.DropboxAuthURL, "https://www.dropbox.com/oauth2/authorize"),
			TokenURL: cmp.Or(m.DropboxTokenURL, "https://api.dropboxapi.com/oauth2/token"), AuthStyle: oauth2.AuthStyleInParams}}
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
