package connections

// Sign-ins that services without OAuth offer in their own way.
//
// Nextcloud (login flow v2): the person signs in on their own server's page,
// which then hands this platform an app password. No app registration.
//
// Backblaze B2: the key alone says where the account's storage is, so the
// endpoint is not asked (b2_authorize_account).

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

const loginFlowTTL = 20 * time.Minute // Nextcloud's own limit for the token

type pendingLogin struct {
	name, actor, endpoint, token string
	org                          int64
	expires                      time.Time
}

type loginFlows struct {
	sync.Mutex
	m map[string]pendingLogin
}

var errLoginExpired = fmt.Errorf("%w: the sign-in expired, start again", ErrConnect)

func (m *Manager) webClient() *http.Client {
	return &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		DialContext:         netguard.Dialer(m.AllowPrivateHosts, net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		DisableKeepAlives:   true,
	}}
}

// webURL accepts an https address (http too where private hosts are allowed).
func (m *Manager) webURL(s string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && (u.Scheme != "http" || !m.AllowPrivateHosts) {
		return nil, fmt.Errorf("%w: the address must start with https://", ErrConnect)
	}
	return u, nil
}

// getJSON sends req and decodes a 200 answer into out.
func (m *Manager) getJSON(req *http.Request, out any) (int, error) {
	req.Header.Set("User-Agent", "FlingSync") // Nextcloud names the app password after it
	res, err := m.webClient().Do(req)
	if errors.Is(err, netguard.ErrPrivate) {
		return 0, fmt.Errorf("%w: %w", ErrConnect, netguard.ErrPrivate)
	}
	if err != nil {
		return 0, fmt.Errorf("%w: the service could not be reached", ErrConnect)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out); err != nil {
		return 0, fmt.Errorf("%w: the service's answer was not understood", ErrConnect)
	}
	return http.StatusOK, nil
}

// StartNextcloud begins a sign-in on the Nextcloud at address: login is the
// page to open, handle what PollNextcloud is asked with.
func (m *Manager) StartNextcloud(ctx context.Context, name, address, actor string) (login, handle string, err error) {
	if _, err := m.DB.ConnectionByName(ctx, name); err == nil {
		return "", "", pgstate.ErrConnExists
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := m.webURL(address)
	if err != nil {
		return "", "", err
	}
	base := u.Scheme + "://" + u.Host + u.EscapedPath()
	base, _, _ = strings.Cut(base, "/index.php")
	base, _, _ = strings.Cut(base, "/remote.php")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/index.php/login/v2", nil)
	if err != nil {
		return "", "", err
	}
	var out struct {
		Poll  struct{ Token, Endpoint string }
		Login string
	}
	status, err := m.getJSON(req, &out)
	if err != nil {
		return "", "", err
	}
	if status != http.StatusOK || out.Poll.Token == "" {
		return "", "", fmt.Errorf("%w: no Nextcloud sign-in at this address", ErrConnect)
	}
	// Both come from the server: the page is opened in the person's browser.
	if _, err := m.webURL(out.Login); err != nil {
		return "", "", err
	}
	if _, err := m.webURL(out.Poll.Endpoint); err != nil {
		return "", "", err
	}
	handle = rand.Text()
	now := time.Now()
	m.logins.Lock()
	defer m.logins.Unlock()
	if m.logins.m == nil {
		m.logins.m = map[string]pendingLogin{}
	}
	for k, p := range m.logins.m {
		if now.After(p.expires) {
			delete(m.logins.m, k)
		}
	}
	m.logins.m[handle] = pendingLogin{name: name, actor: actor, endpoint: out.Poll.Endpoint, token: out.Poll.Token,
		org: pgstate.OrgOf(ctx), expires: now.Add(loginFlowTTL)}
	return out.Login, handle, nil
}

// PollNextcloud saves the connection once the person has signed in; until
// then done is false.
func (m *Manager) PollNextcloud(ctx context.Context, handle, actor string) (c pgstate.Connection, done bool, err error) {
	m.logins.Lock()
	p, ok := m.logins.m[handle]
	m.logins.Unlock()
	if !ok || p.actor != actor || p.org != pgstate.OrgOf(ctx) || time.Now().After(p.expires) {
		return c, false, errLoginExpired
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, strings.NewReader(url.Values{"token": {p.token}}.Encode()))
	if err != nil {
		return c, false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct{ Server, LoginName, AppPassword string }
	status, err := m.getJSON(req, &out)
	switch {
	case err != nil:
		return c, false, err
	case status == http.StatusNotFound: // not signed in yet
		return c, false, nil
	case status != http.StatusOK || out.AppPassword == "":
		return c, false, errLoginExpired
	}
	m.logins.Lock()
	delete(m.logins.m, handle) // the server answers only once
	m.logins.Unlock()
	server := strings.TrimRight(out.Server, "/")
	// A server behind a proxy may call itself http.
	if rest, ok := strings.CutPrefix(server, "http://"); ok && !m.AllowPrivateHosts {
		server = "https://" + rest
	}
	c, err = m.Create(ctx, Input{Name: p.name, Kind: WebDAVLogin,
		Meta:   map[string]string{"service": "nextcloud", "endpoint": server + "/remote.php/webdav", "username": out.LoginName},
		Secret: Secret{Password: out.AppPassword}}, actor)
	return c, err == nil, err
}

// fillB2 asks Backblaze where a key's storage is, and which bucket it is
// limited to.
func (m *Manager) fillB2(ctx context.Context, in Input) error {
	base := m.B2API
	if base == "" {
		base = "https://api.backblazeb2.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/b2api/v4/b2_authorize_account", nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(in.Secret.AccessKeyID, in.Secret.SecretAccessKey)
	var out struct {
		APIInfo struct {
			StorageAPI struct {
				S3APIURL string `json:"s3ApiUrl"`
				Allowed  struct{ Buckets []struct{ Name string } }
			} `json:"storageApi"`
		} `json:"apiInfo"`
	}
	status, err := m.getJSON(req, &out)
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized {
		return fmt.Errorf("%w: the service refused the user name, password or key", ErrConnect)
	}
	s := out.APIInfo.StorageAPI
	u, err := url.Parse(s.S3APIURL)
	if status != http.StatusOK || err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".backblazeb2.com") {
		return fmt.Errorf("%w: Backblaze did not say where this key's storage is", ErrConnect)
	}
	in.Meta["endpoint"] = "https://" + u.Host
	if parts := strings.Split(u.Hostname(), "."); len(parts) > 3 {
		in.Meta["region"] = parts[1]
	}
	if b := s.Allowed.Buckets; in.Meta["bucket"] == "" && len(b) == 1 && b[0].Name != "" {
		in.Meta["bucket"] = b[0].Name
	}
	return nil
}
