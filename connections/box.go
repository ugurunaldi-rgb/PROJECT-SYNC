package connections

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Box takes a refresh token only once: two renewals with the same one end in
// "refresh token has expired". So a Box sign-in is renewed by one caller at a
// time, across the server and the worker, with the stored row locked; the
// others find the new access token there.

// boxSource returns the token source of a Box connection. force renews even
// when the stored access token still works (to check the sign-in).
func (m *Manager) boxSource(ctx context.Context, c pgstate.Connection, force bool) oauth2.TokenSource {
	src := &stored{m: m, ctx: context.WithoutCancel(ctx), c: c, cfg: m.boxConfig(), force: force}
	return m.tracked(ctx, c.ID, oauth2.ReuseTokenSource(nil, src))
}

type stored struct {
	m     *Manager
	ctx   context.Context
	c     pgstate.Connection
	cfg   *oauth2.Config
	force bool
}

func (s *stored) Token() (*oauth2.Token, error) {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	var t *oauth2.Token
	err := s.m.DB.RotateConnectionSecret(ctx, s.c.ID, func(sealed string) (string, error) {
		c := s.c
		c.Sealed = sealed
		sec, err := s.m.unseal(c)
		if err != nil {
			return "", err
		}
		if !s.force && sec.AccessToken != "" && time.Until(sec.TokenExpiry) > time.Minute {
			t = &oauth2.Token{AccessToken: sec.AccessToken, TokenType: "Bearer", Expiry: sec.TokenExpiry}
			return "", nil
		}
		// The request is finished even if the caller gives up: a refresh token
		// that was used but not stored would end the sign-in.
		t, err = s.cfg.TokenSource(ctx, &oauth2.Token{RefreshToken: sec.RefreshToken}).Token()
		if err != nil {
			return "", err
		}
		if t.RefreshToken != "" {
			sec.RefreshToken = t.RefreshToken
		}
		sec.AccessToken, sec.TokenExpiry = t.AccessToken, t.Expiry
		return s.m.seal(c.Name, sec), nil
	})
	if err != nil {
		return nil, fmt.Errorf("renew sign-in: %w", err)
	}
	return t, nil
}

// Revoke ends the sign-in at the provider when a connection is removed. Only
// Box and Dropbox: Google would end every other connection of the same Google
// account too, and Microsoft has no call for a single token.
func (m *Manager) Revoke(ctx context.Context, c pgstate.Connection) error {
	sec, err := m.unseal(c)
	if err != nil {
		return err
	}
	var req *http.Request
	switch c.Kind {
	case BoxOAuth:
		cfg := m.boxConfig()
		form := url.Values{"client_id": {cfg.ClientID}, "client_secret": {cfg.ClientSecret}, "token": {sec.RefreshToken}}
		u := strings.TrimSuffix(cfg.Endpoint.TokenURL, "token") + "revoke"
		if req, err = http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode())); err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	case DropboxOAuth:
		t, terr := m.refreshing(ctx, c, sec, m.dropboxConfig()).Token()
		if terr != nil {
			return terr
		}
		u := strings.TrimSuffix(m.dropboxConfig().Endpoint.TokenURL, "/oauth2/token") + "/2/auth/token/revoke"
		if req, err = http.NewRequestWithContext(ctx, http.MethodPost, u, nil); err == nil {
			t.SetAuthHeader(req)
		}
	default:
		return nil
	}
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("revoke: HTTP %d", res.StatusCode)
	}
	return nil
}
