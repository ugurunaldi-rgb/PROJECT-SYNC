// Package connections manages cloud credentials stored from the panel.
//
// Secrets are sealed with AES-256-GCM (key derived from CLOUDSYNC_SECRET_KEY,
// bound to the connection name) before they reach Postgres, are never returned
// by the API and never logged. Only workers unseal them, in memory, to open an
// adapter. Customer content still never touches our storage (ADR-0002).
package connections

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
	"google.golang.org/api/option"

	"github.com/ugurunaldi-rgb/project-sync/auth"
	"github.com/ugurunaldi-rgb/project-sync/internal/throttle"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/azblob"
	"github.com/ugurunaldi-rgb/project-sync/provider/box"
	"github.com/ugurunaldi-rgb/project-sync/provider/crypt"
	"github.com/ugurunaldi-rgb/project-sync/provider/dropbox"
	"github.com/ugurunaldi-rgb/project-sync/provider/gcs"
	"github.com/ugurunaldi-rgb/project-sync/provider/gdrive"
	"github.com/ugurunaldi-rgb/project-sync/provider/onedrive"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
	"github.com/ugurunaldi-rgb/project-sync/provider/yandex"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Kinds of connection.
const (
	OneDriveApp   = "onedrive_app"        // Entra app registration, application permissions (client credentials)
	OneDriveOAuth = "onedrive_oauth"      // a user's delegated sign-in (refresh token)
	S3Keys        = "s3_keys"             // access key of AWS or an S3-compatible service
	S3Role        = "s3_role"             // AWS IAM role assumed with an external ID (preferred, MVP-SPEC §6)
	AzureConnStr  = "azblob_connstr"      // Azure Storage connection string / SAS
	GDriveOAuth   = "gdrive_oauth"        // a user's Google sign-in (refresh token)
	EncKey        = "encryption_key"      // customer key for client-side encryption (32 bytes, base64)
	GCSAccount    = "gcs_service_account" // Google Cloud service account key and/or impersonation (MVP-SPEC §6)
	DropboxOAuth  = "dropbox_oauth"       // a user's Dropbox sign-in (refresh token)
	BoxOAuth      = "box_oauth"           // a user's Box sign-in (rotating refresh token)
	GPhotosOAuth  = "gphotos_oauth"       // Google Photos, picked by the user; a source only
	FTPLogin      = "ftp_login"           // FTP / FTPS server, user name and password
	SFTPLogin     = "sftp_login"          // SFTP (SSH) server, password or private key
	WebDAVLogin   = "webdav_login"        // WebDAV server (Nextcloud, pCloud, NAS...), user name and (app) password
)

// Scheme returns the URI scheme a kind can serve.
func Scheme(kind string) string {
	switch kind {
	case OneDriveApp, OneDriveOAuth:
		return "onedrive"
	case S3Keys, S3Role:
		return "s3"
	case AzureConnStr:
		return "az"
	case GDriveOAuth:
		return "gdrive"
	case GPhotosOAuth:
		return "gphotos"
	case DropboxOAuth:
		return "dropbox"
	case BoxOAuth:
		return "box"
	case GCSAccount:
		return "gs"
	case FTPLogin:
		return "ftp"
	case SFTPLogin:
		return "sftp"
	case WebDAVLogin:
		return "webdav"
	}
	return ""
}

// Secret is the sealed part of a connection.
type Secret struct {
	ClientSecret string `json:"client_secret,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	// Box only: the access token got with RefreshToken, shared by every user
	// of the connection until it runs out (see box.go).
	AccessToken        string    `json:"access_token,omitempty"`
	TokenExpiry        time.Time `json:"token_expiry,omitzero"`
	AccessKeyID        string    `json:"access_key_id,omitempty"`
	SecretAccessKey    string    `json:"secret_access_key,omitempty"`
	ConnectionString   string    `json:"connection_string,omitempty"`
	EncryptionKey      string    `json:"encryption_key,omitempty"`       // base64, 32 bytes
	ServiceAccountJSON string    `json:"service_account_json,omitempty"` // Google service account key file
	Password           string    `json:"password,omitempty"`             // FTP / SFTP / WebDAV
	PrivateKey         string    `json:"private_key,omitempty"`          // SFTP, PEM
	Passphrase         string    `json:"passphrase,omitempty"`           // of an encrypted private_key
}

// decodeKey parses an encryption key (standard or URL base64, 32 bytes).
func decodeKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if k, err := enc.DecodeString(s); err == nil && len(k) == 32 {
			return k, nil
		}
	}
	return nil, errors.New("encryption_key must be 32 bytes in base64 (openssl rand -base64 32)")
}

// KeyFingerprint identifies a key without revealing it (first 8 hex of SHA-256).
func KeyFingerprint(k []byte) string {
	sum := sha256.Sum256(k)
	return hex.EncodeToString(sum[:4])
}

// Key returns the customer encryption key of connection id: the key itself,
// or a wrapper around the customer's KMS key (the platform never holds it).
func (m *Manager) Key(ctx context.Context, id int64) (crypt.Key, error) {
	c, err := m.DB.Connection(ctx, id)
	if err != nil {
		return crypt.Key{}, err
	}
	if c.Kind != EncKey {
		return crypt.Key{}, fmt.Errorf("connection %q is not an encryption key", c.Name)
	}
	sec, err := m.unseal(c)
	if err != nil {
		return crypt.Key{}, err
	}
	if c.Meta["kms_key_arn"] != "" {
		w, err := m.newAWSKMS(ctx, c.Meta, sec)
		return crypt.Key{KMS: w}, err
	}
	k, err := decodeKey(sec.EncryptionKey)
	return crypt.Key{Local: k}, err
}

// MicrosoftApp is the platform's own Entra app used for delegated sign-in.
type MicrosoftApp struct {
	ClientID, ClientSecret string
	Tenant                 string // "organizations" (default), "common" or a tenant id
	RedirectURL            string // <public URL>/api/v1/connections/oauth/callback
}

// GoogleApp is the platform's own Google Cloud OAuth client (type "Web
// application") used for Google Drive sign-in.
type GoogleApp struct {
	ClientID, ClientSecret string
	RedirectURL            string // same callback as Microsoft
}

// BoxApp is the platform's Box OAuth 2.0 app (Box Developer Console, "User Authentication (OAuth 2.0)").
type BoxApp struct {
	ClientID, ClientSecret string
	RedirectURL            string // same callback as Microsoft
}

// DropboxApp is the platform's Dropbox app (scoped access, full Dropbox).
type DropboxApp struct {
	ClientID, ClientSecret string // app key and secret
	RedirectURL            string // same callback as Microsoft
}

// Manager seals, stores and opens connections.
type Manager struct {
	DB        *pgstate.DB
	Box       *auth.Box    // auth.NewBoxFor(key, "connections")
	MS        MicrosoftApp // delegated sign-in; empty ClientID disables it
	Google    GoogleApp    // Google Drive sign-in; empty ClientID disables it
	Dropbox   DropboxApp   // Dropbox sign-in; empty ClientID disables it
	BoxCloud  BoxApp       // Box sign-in; empty ClientID disables it
	Authority string       // default https://login.microsoftonline.com
	GraphURL  string       // default onedrive.DefaultEndpoint

	GoogleAuthURL, GoogleTokenURL   string // defaults: Google's OAuth endpoints (overridden in tests)
	DriveURL                        string // default https://www.googleapis.com/drive/v3 (account lookup)
	DropboxAuthURL, DropboxTokenURL string // defaults: Dropbox's OAuth endpoints (overridden in tests)
	DropboxAPI                      string // default dropbox.DefaultAPI and DefaultContent (tests: one fake)

	Yandex                                   YandexApp // Yandex Disk sign-in; empty ClientID disables it
	YandexAuthURL, YandexTokenURL, YandexAPI string    // overrides for tests
	BoxAuthURL, BoxTokenURL                  string    // defaults: Box's OAuth endpoints (overridden in tests)
	BoxAPI                                   string    // fake server base for tests ("" = Box)
	S3Endpoint                               string    // file browser's S3 service URL ("" = AWS; tests use a fake)
	GCSEndpoint                              string    // file browser's Cloud Storage URL ("" = Google)
	KMSEndpoint                              string    // AWS KMS URL for tests ("" = AWS)
	// AllowPrivateHosts lets FTP/SFTP/WebDAV/S3-compatible connections reach private networks
	// (LAN, loopback). Off on public deployments (CLOUDSYNC_ALLOW_PRIVATE_HOSTS).
	AllowPrivateHosts bool
	B2API             string // Backblaze's sign-in API ("" = Backblaze; tests use a fake)
	logins            loginFlows
	limits            throttle.Limits // one queue of requests per connection
	PhotosAPI         string          // replaces Google Photos' address (tests)
}

// DelegatedScopes are requested for a user's sign-in.
var DelegatedScopes = []string{"offline_access", "User.Read", "Files.ReadWrite.All", "Sites.Read.All"}

func (m *Manager) authority() string {
	if m.Authority != "" {
		return strings.TrimRight(m.Authority, "/")
	}
	return "https://login.microsoftonline.com"
}

func (m *Manager) graph() string {
	if m.GraphURL != "" {
		return strings.TrimRight(m.GraphURL, "/")
	}
	return onedrive.DefaultEndpoint
}

func ad(name string) string { return "connection:" + name }

func (m *Manager) seal(name string, s Secret) string {
	b, _ := json.Marshal(s)
	return m.Box.SealAD(string(b), ad(name))
}

func (m *Manager) unseal(c pgstate.Connection) (Secret, error) {
	var s Secret
	plain, err := m.Box.OpenAD(c.Sealed, ad(c.Name))
	if err != nil {
		return s, fmt.Errorf("connection %q: %w", c.Name, err)
	}
	return s, json.Unmarshal([]byte(plain), &s)
}

// Input is a connection entered in the panel.
type Input struct {
	Name, Kind string
	Meta       map[string]string // tenant_id, client_id, region, account
	Secret     Secret
}

func need(m map[string]string, keys ...string) error {
	for _, k := range keys {
		if strings.TrimSpace(m[k]) == "" {
			return fmt.Errorf("%s is required", k)
		}
	}
	return nil
}

// Validate checks an Input without storing it.
func Validate(in Input) error {
	if in.Meta == nil {
		in.Meta = map[string]string{}
	}
	for k := range in.Meta {
		switch k {
		case "tenant_id", "client_id", "region", "account", "role_arn", "external_id", "impersonate", "project_id", "kms_key_arn",
			"host", "port", "username", "folder", "tls", "tls_insecure", "host_key", "service", "endpoint", "bucket":
		default:
			return fmt.Errorf("unknown field %q", k)
		}
	}
	switch in.Kind {
	case OneDriveApp:
		if err := need(in.Meta, "tenant_id", "client_id"); err != nil {
			return err
		}
		if in.Secret.ClientSecret == "" {
			return errors.New("client_secret is required")
		}
	case S3Keys:
		if in.Secret.AccessKeyID == "" || in.Secret.SecretAccessKey == "" {
			return errors.New("access_key_id and secret_access_key are required")
		}
		return validateS3(in.Meta)
	case S3Role:
		if !strings.HasPrefix(in.Meta["role_arn"], "arn:aws") || !strings.Contains(in.Meta["role_arn"], ":role/") {
			return errors.New("role_arn must be an IAM role ARN (arn:aws:iam::ACCOUNT:role/NAME)")
		}
		if len(strings.TrimSpace(in.Meta["external_id"])) < 8 {
			return errors.New("external_id is required (at least 8 characters)")
		}
		if (in.Secret.AccessKeyID == "") != (in.Secret.SecretAccessKey == "") {
			return errors.New("give both access_key_id and secret_access_key, or neither (platform credentials)")
		}
	case AzureConnStr:
		if !strings.Contains(in.Secret.ConnectionString, "=") {
			return errors.New("connection_string is required")
		}
		return validateBucket(in.Meta)
	case EncKey:
		if arn := in.Meta["kms_key_arn"]; arn != "" {
			if in.Secret.EncryptionKey != "" {
				return errors.New("give either a key or kms_key_arn, not both")
			}
			if (in.Secret.AccessKeyID == "") != (in.Secret.SecretAccessKey == "") {
				return errors.New("give both access_key_id and secret_access_key, or neither (platform credentials)")
			}
			if r := in.Meta["role_arn"]; r != "" && !strings.Contains(r, ":role/") {
				return errors.New("role_arn must be an IAM role ARN")
			}
			return validKMSKey(arn)
		}
		if _, err := decodeKey(in.Secret.EncryptionKey); err != nil {
			return err
		}
	case GCSAccount:
		if err := validateBucket(in.Meta); err != nil {
			return err
		}
		imp := strings.TrimSpace(in.Meta["impersonate"])
		if imp != "" && !strings.HasSuffix(imp, ".iam.gserviceaccount.com") {
			return errors.New("impersonate must be a service account email (NAME@PROJECT.iam.gserviceaccount.com)")
		}
		if in.Secret.ServiceAccountJSON == "" {
			if imp == "" {
				return errors.New("give a service account key (JSON), a service account to impersonate, or both")
			}
			if strings.TrimSpace(in.Meta["project_id"]) == "" {
				return errors.New("project_id is required when no key file is given")
			}
			return nil
		}
		if _, err := parseServiceAccount(in.Secret.ServiceAccountJSON); err != nil {
			return err
		}
	case FTPLogin, SFTPLogin:
		return validateRemote(in)
	case WebDAVLogin:
		return validateWebDAV(in)
	case OneDriveOAuth, GDriveOAuth, DropboxOAuth, BoxOAuth, GPhotosOAuth:
		return fmt.Errorf("%s connections are created by signing in", in.Kind)
	default:
		return fmt.Errorf("unknown kind %q", in.Kind)
	}
	return nil
}

// azureOptions keeps a customer's connection string out of private networks.
func (m *Manager) azureOptions() []azblob.Option {
	if m.AllowPrivateHosts {
		return nil
	}
	return []azblob.Option{azblob.Guarded()}
}

// Create validates, seals and stores a connection entered in the panel.
func (m *Manager) Create(ctx context.Context, in Input, actor string) (pgstate.Connection, error) {
	if err := Validate(in); err != nil {
		return pgstate.Connection{}, err
	}
	if in.Kind == GCSAccount {
		if err := m.checkKeyHosts(in.Secret.ServiceAccountJSON); err != nil {
			return pgstate.Connection{}, fmt.Errorf("%w: %w", ErrConnect, err)
		}
	}
	if in.Kind == S3Keys && in.Meta["service"] == "b2" && in.Meta["endpoint"] == "" {
		if err := m.fillB2(ctx, in); err != nil {
			return pgstate.Connection{}, err
		}
	}
	c := pgstate.Connection{Name: in.Name, Kind: in.Kind, Meta: in.Meta, Sealed: m.seal(in.Name, in.Secret), CreatedBy: actor}
	if in.Kind == S3Role {
		if c.Meta == nil {
			c.Meta = map[string]string{}
		}
		c.Meta["account"] = in.Meta["role_arn"]
	}
	if in.Kind == S3Keys || in.Kind == EncKey {
		if c.Meta == nil {
			c.Meta = map[string]string{}
		}
		c.Meta["account"] = mask(in.Secret.AccessKeyID)
		if k, err := decodeKey(in.Secret.EncryptionKey); err == nil {
			c.Meta["account"] = "anahtar " + KeyFingerprint(k)
		}
		if arn := in.Meta["kms_key_arn"]; arn != "" {
			c.Meta["account"] = "KMS " + arn
		}
	}
	if in.Kind == GCSAccount {
		if c.Meta == nil {
			c.Meta = map[string]string{}
		}
		sa, _ := parseServiceAccount(in.Secret.ServiceAccountJSON)
		c.Meta["account"] = sa.ClientEmail
		if c.Meta["project_id"] == "" {
			c.Meta["project_id"] = sa.ProjectID
		}
		if imp := c.Meta["impersonate"]; imp != "" {
			c.Meta["account"] = imp
		}
	}
	if in.Kind == FTPLogin || in.Kind == SFTPLogin {
		if err := m.prepareRemote(ctx, &c, in.Secret); err != nil {
			return c, fmt.Errorf("%w: %w", ErrConnect, err)
		}
	}
	if in.Kind == WebDAVLogin {
		u, _ := url.Parse(in.Meta["endpoint"])
		c.Meta["account"] = in.Meta["username"] + "@" + u.Host
	}
	if testable(in.Kind, in.Meta) {
		tctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		if err := m.tryKeyed(tctx, c); err != nil {
			return c, fmt.Errorf("%w: %w", ErrConnect, err)
		}
	}
	id, err := m.DB.CreateConnection(ctx, c)
	if err != nil {
		return c, err
	}
	return m.DB.Connection(ctx, id)
}

// mask keeps a key id recognisable without revealing it: AKIA…WXYZ.
func mask(s string) string {
	if len(s) <= 8 {
		return "…"
	}
	return s[:4] + "…" + s[len(s)-4:]
}

// Open builds the adapter for uri with connection id's credentials.
func (m *Manager) Open(ctx context.Context, id int64, uri, endpoint string) (provider.Provider, error) {
	c, err := m.DB.Connection(ctx, id)
	if err != nil {
		return nil, err
	}
	return m.open(ctx, c, uri, endpoint)
}

func (m *Manager) open(ctx context.Context, c pgstate.Connection, uri, endpoint string) (provider.Provider, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != Scheme(c.Kind) {
		return nil, fmt.Errorf("connection %q (%s) cannot open %s URIs", c.Name, c.Kind, schemeOf(uri))
	}
	sec, err := m.unseal(c)
	if err != nil {
		return nil, err
	}
	// The clouds of people's own accounts are sent their requests in turn.
	hc := &http.Client{Transport: m.limits.Transport(c.ID, nil)}
	paced := context.WithValue(ctx, oauth2.HTTPClient, hc)
	switch c.Kind {
	case S3Keys:
		return m.openS3(ctx, c, sec, u, endpoint)
	case S3Role:
		st, err := s3p.OpenRole(ctx, u.Host, u.Path, endpoint, c.Meta["region"], c.Meta["role_arn"], c.Meta["external_id"],
			sec.AccessKeyID, sec.SecretAccessKey)
		if err == nil {
			err = st.ApplyQuery(u.Query())
		}
		return st, err
	case AzureConnStr:
		return azblob.OpenConnString(sec.ConnectionString, u.Host, u.Path, m.azureOptions()...)
	case GCSAccount:
		cl, err := m.gcsClient(ctx, c, sec, endpoint)
		if err != nil {
			return nil, err
		}
		return gcs.New(cl, u.Host, u.Path), nil
	case GDriveOAuth:
		if m.Google.ClientID == "" {
			return nil, errors.New("Google Drive connections need CLOUDSYNC_GOOGLE_CLIENT_ID/SECRET on the worker")
		}
		ts := m.refreshing(ctx, c, sec, m.googleConfig())
		opts := []option.ClientOption{option.WithHTTPClient(oauth2.NewClient(paced, ts))}
		if endpoint != "" {
			opts = append(opts, option.WithEndpoint(strings.TrimRight(endpoint, "/")+"/"))
		}
		return gdrive.Open(ctx, u.Host, u.Path, opts...)
	case GPhotosOAuth:
		return m.photos(paced, c, sec)
	case DropboxOAuth:
		if m.Dropbox.ClientID == "" {
			return nil, errors.New("Dropbox connections need CLOUDSYNC_DROPBOX_APP_KEY/SECRET on the worker")
		}
		if u.Host != "root" {
			return nil, errors.New("dropbox URIs start with dropbox://root/")
		}
		ts := m.refreshing(ctx, c, sec, m.dropboxConfig())
		st := dropbox.New(oauth2.NewClient(paced, ts), u.Path)
		st.SetEndpoint(cmp.Or(endpoint, m.DropboxAPI))
		return st, nil
	case FTPLogin, SFTPLogin:
		return m.openRemote(c, sec, u)
	case WebDAVLogin:
		if signedInYandex(c) {
			st, err := m.openFolderCloud(ctx, c, sec, u.Path)
			if y, ok := st.(*yandex.Store); ok {
				y.SetHTTPClient(hc)
			}
			return st, err
		}
		return m.openWebDAV(c, sec, u)
	case BoxOAuth:
		if m.BoxCloud.ClientID == "" {
			return nil, errors.New("Box connections need CLOUDSYNC_BOX_CLIENT_ID/SECRET on the worker")
		}
		ts := m.boxSource(ctx, c, false)
		st := box.New(oauth2.NewClient(paced, ts), box.RootID(u.Host), u.Path)
		st.SetEndpoint(cmp.Or(endpoint, m.BoxAPI))
		return st, nil
	}
	drivePath, prefix, err := onedrive.Target(u.Host, u.Path)
	if err != nil {
		return nil, err
	}
	graph := m.graph()
	if endpoint != "" {
		graph = strings.TrimRight(endpoint, "/")
	}
	var ts oauth2.TokenSource
	switch c.Kind {
	case OneDriveApp:
		cc := clientcredentials.Config{ClientID: c.Meta["client_id"], ClientSecret: sec.ClientSecret,
			TokenURL: m.tokenURL(c.Meta["tenant_id"]), Scopes: []string{"https://graph.microsoft.com/.default"}}
		ts = m.tracked(ctx, c.ID, cc.TokenSource(context.WithoutCancel(ctx)))
	case OneDriveOAuth:
		if m.MS.ClientID == "" {
			return nil, errors.New("delegated OneDrive connections need CLOUDSYNC_MS_CLIENT_ID/SECRET on the worker")
		}
		ts = m.refreshing(ctx, c, sec, m.oauthConfig(c.Meta["tenant_id"]))
	default:
		return nil, fmt.Errorf("unknown connection kind %q", c.Kind)
	}
	return onedrive.New(hc, graph+drivePath, prefix, func(context.Context) (string, error) {
		t, err := ts.Token()
		if err != nil {
			return "", fmt.Errorf("connection %q: sign-in failed: %w", c.Name, err)
		}
		return t.AccessToken, nil
	}), nil
}

func schemeOf(uri string) string {
	if i := strings.Index(uri, "://"); i > 0 {
		return uri[:i] + "://"
	}
	return "local"
}

func (m *Manager) tokenURL(tenant string) string {
	return m.authority() + "/" + url.PathEscape(tenant) + "/oauth2/v2.0/token"
}

func (m *Manager) oauthConfig(tenant string) *oauth2.Config {
	if tenant == "" {
		tenant = m.MS.Tenant
	}
	if tenant == "" {
		tenant = "organizations"
	}
	base := m.authority() + "/" + url.PathEscape(tenant) + "/oauth2/v2.0"
	return &oauth2.Config{ClientID: m.MS.ClientID, ClientSecret: m.MS.ClientSecret, RedirectURL: m.MS.RedirectURL,
		Scopes: DelegatedScopes, Endpoint: oauth2.Endpoint{AuthURL: base + "/authorize", TokenURL: base + "/token",
			AuthStyle: oauth2.AuthStyleInParams}}
}

// refreshing returns a token source for a signed-in connection that persists
// the refresh token whenever the identity provider rotates it.
func (m *Manager) refreshing(ctx context.Context, c pgstate.Connection, sec Secret, cfg *oauth2.Config) oauth2.TokenSource {
	base := cfg.TokenSource(context.WithoutCancel(ctx), &oauth2.Token{RefreshToken: sec.RefreshToken})
	return m.tracked(ctx, c.ID, &rotating{base: base, last: sec.RefreshToken, save: func(rt string) error {
		sec.RefreshToken = rt
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return m.DB.UpdateConnectionSecret(sctx, c.ID, m.seal(c.Name, sec))
	}})
}

// rotating persists a new refresh token whenever Microsoft rotates it.
type rotating struct {
	mu   sync.Mutex
	base oauth2.TokenSource
	last string
	save func(string) error
}

func (r *rotating) Token() (*oauth2.Token, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, err := r.base.Token()
	if err != nil {
		return nil, err
	}
	if t.RefreshToken != "" && t.RefreshToken != r.last {
		if err := r.save(t.RefreshToken); err != nil {
			return nil, fmt.Errorf("store rotated refresh token: %w", err)
		}
		r.last = t.RefreshToken
	}
	return t, nil
}

// Health values stored for a connection.
const (
	HealthOK     = "ok"
	HealthReauth = "reauth" // sign-in expired, revoked or the app secret is wrong: sign in / update again
	HealthError  = "error"  // anything else (network, provider outage)
)

// Classify maps a token error to a health value.
func Classify(err error) string {
	if err == nil {
		return HealthOK
	}
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		switch re.ErrorCode {
		case "invalid_grant", "invalid_client", "unauthorized_client", "interaction_required", "consent_required":
			return HealthReauth
		}
		if re.Response != nil && (re.Response.StatusCode == 400 || re.Response.StatusCode == 401) {
			return HealthReauth
		}
	}
	return HealthError
}

// tracked records the connection's health: every failure, and the first
// success of this token source (one write per run, not per request).
func (m *Manager) tracked(ctx context.Context, id int64, ts oauth2.TokenSource) oauth2.TokenSource {
	return &healthSource{base: ts, record: func(err error) {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		_ = m.DB.SetConnectionHealth(sctx, id, Classify(err), msg)
	}}
}

type healthSource struct {
	base   oauth2.TokenSource
	record func(error)
	mu     sync.Mutex
	ok     bool
}

func (h *healthSource) Token() (*oauth2.Token, error) {
	t, err := h.base.Token()
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		h.ok = false
		h.record(err)
	} else if !h.ok {
		h.ok = true
		h.record(nil)
	}
	return t, err
}

// ErrNotCheckable: the kind has no cheap credential check (keys are checked when a pair runs).
var ErrNotCheckable = errors.New("this kind of connection is checked when a pair runs")

// Check verifies a sign-in based connection by getting a fresh access token,
// records the result and returns the updated connection.
func (m *Manager) Check(ctx context.Context, name string) (pgstate.Connection, error) {
	c, err := m.DB.ConnectionByName(ctx, name)
	if err != nil {
		return c, err
	}
	sec, err := m.unseal(c)
	if err != nil {
		return c, err
	}
	var ts oauth2.TokenSource
	switch c.Kind {
	case OneDriveApp:
		cc := clientcredentials.Config{ClientID: c.Meta["client_id"], ClientSecret: sec.ClientSecret,
			TokenURL: m.tokenURL(c.Meta["tenant_id"]), Scopes: []string{"https://graph.microsoft.com/.default"}}
		ts = m.tracked(ctx, c.ID, cc.TokenSource(ctx))
	case OneDriveOAuth:
		if m.MS.ClientID == "" {
			return c, errors.New("Microsoft sign-in is not configured on the server")
		}
		ts = m.refreshing(ctx, c, sec, m.oauthConfig(c.Meta["tenant_id"]))
	case GDriveOAuth:
		if m.Google.ClientID == "" {
			return c, errors.New("Google sign-in is not configured on the server")
		}
		ts = m.refreshing(ctx, c, sec, m.googleConfig())
	case GPhotosOAuth:
		if m.Google.ClientID == "" {
			return c, errors.New("Google sign-in is not configured on the server")
		}
		ts = m.refreshing(ctx, c, sec, m.photosConfig())
	case DropboxOAuth:
		if m.Dropbox.ClientID == "" {
			return c, errors.New("Dropbox sign-in is not configured on the server")
		}
		ts = m.refreshing(ctx, c, sec, m.dropboxConfig())
	case BoxOAuth:
		if m.BoxCloud.ClientID == "" {
			return c, errors.New("Box sign-in is not configured on the server")
		}
		ts = m.boxSource(ctx, c, true)
	case FTPLogin, SFTPLogin:
		return m.checkRemote(ctx, c, sec)
	case WebDAVLogin, S3Keys, AzureConnStr, GCSAccount:
		if !testable(c.Kind, c.Meta) {
			return c, ErrNotCheckable
		}
		return m.checkKeyed(ctx, c)
	default:
		return c, ErrNotCheckable
	}
	_, _ = ts.Token() // the result is recorded as the connection's health
	return m.DB.Connection(ctx, c.ID)
}
