package connections

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"

	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
	"github.com/ugurunaldi-rgb/project-sync/provider/webdav"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// Storage reached with a key or an app password rather than a sign-in page.
//
// s3_keys also covers S3-compatible services. Meta: service (which one, for
// the panel: r2, b2, wasabi...), endpoint (its URL, "" = AWS), region, bucket
// (for keys that may not list buckets; Azure and Google keys take it too).
//
// webdav_login: Nextcloud, pCloud, Koofr, Yandex Disk, a NAS... Meta: service,
// endpoint (WebDAV URL), username, folder (start folder). Secret: password.
// URIs: webdav://root/<path>, relative to folder.

var (
	serviceID  = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	bucketName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,254}$`)
)

func validateService(meta map[string]string) error {
	if s := meta["service"]; s != "" && !serviceID.MatchString(s) {
		return errors.New("service: up to 32 small letters, digits or _")
	}
	return nil
}

func validateBucket(meta map[string]string) error {
	if b := meta["bucket"]; b != "" && !bucketName.MatchString(b) {
		return errors.New("bucket is the bucket's name only")
	}
	return validateService(meta)
}

func validateS3(meta map[string]string) error {
	if err := validateBucket(meta); err != nil {
		return err
	}
	ep := meta["endpoint"]
	if ep == "" {
		return nil
	}
	u, err := url.Parse(ep)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" ||
		u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("endpoint must be the service's address only, such as https://s3.example.com")
	}
	return nil
}

func validateWebDAV(in Input) error {
	if err := need(in.Meta, "endpoint", "username"); err != nil {
		return err
	}
	if err := validateService(in.Meta); err != nil {
		return err
	}
	if _, err := webdav.ParseURL(in.Meta["endpoint"], true); err != nil {
		return err
	}
	if f := in.Meta["folder"]; f != "" && !strings.HasPrefix(f, "/") {
		return errors.New("folder must start with /")
	}
	if in.Secret.Password == "" {
		return errors.New("password is required")
	}
	return nil
}

// openS3 opens an s3_keys connection. A pair's own endpoint wins over the
// connection's; neither may lead into the platform's network.
func (m *Manager) openS3(ctx context.Context, c pgstate.Connection, sec Secret, u *url.URL, endpoint string) (*s3p.Store, error) {
	ep := cmp.Or(endpoint, c.Meta["endpoint"])
	var opts []func(*config.LoadOptions) error
	if ep != "" && ep != m.S3Endpoint && !m.AllowPrivateHosts {
		opts = append(opts, s3p.Guarded())
	}
	st, err := s3p.OpenStatic(ctx, u.Host, u.Path, ep, c.Meta["region"], sec.AccessKeyID, sec.SecretAccessKey, opts...)
	if err != nil {
		return nil, err
	}
	return st, st.ApplyQuery(u.Query())
}

func (m *Manager) openWebDAV(c pgstate.Connection, sec Secret, u *url.URL) (*webdav.Store, error) {
	if u.Host != "root" {
		return nil, errors.New("webdav URIs start with webdav://root/")
	}
	return webdav.Open(webdav.Config{URL: c.Meta["endpoint"], User: c.Meta["username"], Password: sec.Password,
		AllowPrivate: m.AllowPrivateHosts}, path.Join("/", c.Meta["folder"], u.Path))
}

// testable: the connection can be tried without a pair. Keys added without
// naming a service or bucket are often limited to one bucket nobody told us
// about, so those are not.
func testable(kind string, meta map[string]string) bool {
	switch kind {
	case WebDAVLogin:
		return true
	case S3Keys, AzureConnStr, GCSAccount:
		return meta["service"] != "" || meta["endpoint"] != "" || meta["bucket"] != ""
	}
	return false
}

// tryKeyed reads the top of the storage once.
func (m *Manager) tryKeyed(ctx context.Context, c pgstate.Connection) error {
	b := c.Meta["bucket"]
	var err error
	if signedInYandex(c) {
		sec, err := m.unseal(c)
		if err != nil {
			return err
		}
		p, err := m.openFolderCloud(ctx, c, sec, "")
		if err != nil {
			return err
		}
		_, err = provider.ListDir(ctx, p, "")
		return err
	}
	if c.Kind != WebDAVLogin && b == "" {
		_, err = m.rootsOf(ctx, c)
		if s3p.Denied(err) {
			return errors.New("the key was refused or may not list buckets: check the key, or enter the bucket name")
		}
	} else {
		var p provider.Provider
		if p, err = m.open(ctx, c, Scheme(c.Kind)+"://"+cmp.Or(b, "root")+"/", m.browseEndpoint(c)); err == nil {
			_, err = provider.ListDir(ctx, p, "")
		}
	}
	switch {
	case errors.Is(err, provider.ErrAuthExpired):
		return errors.New("the service refused the user name, password or key")
	case errors.Is(err, provider.ErrNotFound):
		return errors.New("no such bucket or folder")
	case errors.Is(err, netguard.ErrPrivate):
		return netguard.ErrPrivate
	case s3p.Denied(err):
		return errors.New("the service refused: check the key and its access to this bucket")
	}
	return err
}

// checkKeyed tries the connection and records the result as its health.
func (m *Manager) checkKeyed(ctx context.Context, c pgstate.Connection) (pgstate.Connection, error) {
	msg, health := "", HealthOK
	if err := m.tryKeyed(ctx, c); err != nil {
		msg, health = err.Error(), HealthError
	}
	if err := m.DB.SetConnectionHealth(ctx, c.ID, health, msg); err != nil {
		return c, err
	}
	return m.DB.Connection(ctx, c.ID)
}
