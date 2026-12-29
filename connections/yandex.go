package connections

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"path"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/yandex"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// yandexSignIn names a Yandex sign-in while it is under way. The connection it
// makes is kept with the other folder clouds (WebDAVLogin), told apart by
// meta "signin".
const yandexSignIn = "yandex"

// YandexApp is the application registered at oauth.yandex.com.
type YandexApp struct{ ClientID, ClientSecret, RedirectURL string }

// YandexEnabled reports whether Yandex sign-in is configured.
func (m *Manager) YandexEnabled() bool {
	return m.Yandex.ClientID != "" && m.Yandex.RedirectURL != ""
}

func (m *Manager) yandexConfig() *oauth2.Config {
	return &oauth2.Config{ClientID: m.Yandex.ClientID, ClientSecret: m.Yandex.ClientSecret, RedirectURL: m.Yandex.RedirectURL,
		Endpoint: oauth2.Endpoint{AuthURL: cmp.Or(m.YandexAuthURL, "https://oauth.yandex.com/authorize"),
			TokenURL: cmp.Or(m.YandexTokenURL, "https://oauth.yandex.com/token"), AuthStyle: oauth2.AuthStyleInParams}}
}

func signedInYandex(c pgstate.Connection) bool { return c.Meta["signin"] == yandexSignIn }

// openFolderCloud opens a WebDAVLogin connection, by whichever door it has.
func (m *Manager) openFolderCloud(ctx context.Context, c pgstate.Connection, sec Secret, root string) (provider.Provider, error) {
	ts := m.refreshing(ctx, c, sec, m.yandexConfig())
	return yandex.New(ts, m.YandexAPI, path.Join("/", c.Meta["folder"], root)), nil
}

// yandexAccount is the signed-in login, or "" (display only).
func yandexAccount(ctx context.Context, hc *http.Client) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://login.yandex.ru/info?format=json", nil)
	if err != nil {
		return ""
	}
	res, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var me struct {
		Login string `json:"login"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&me) != nil {
		return ""
	}
	return me.Login
}
