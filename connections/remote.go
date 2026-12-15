package connections

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/ftp"
	"github.com/ugurunaldi-rgb/project-sync/provider/sftp"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// FTP and SFTP servers (a customer's own server, NAS or hosting account).
// Meta: host, port, username, folder (start folder, found at creation when
// empty), tls (FTP: ""|explicit|implicit), tls_insecure ("1": accept a
// self-signed certificate), host_key (SFTP: pinned SHA256 fingerprint, read
// on first connect when empty). Secret: password and/or private_key (+passphrase).
// URIs: ftp://root/<path> and sftp://root/<path>, relative to folder.

// ErrConnect: a server connection could not log in when it was created.
var ErrConnect = errors.New("connection test failed")

func validateRemote(in Input) error {
	if err := need(in.Meta, "host", "username"); err != nil {
		return err
	}
	h := strings.TrimSpace(in.Meta["host"])
	if strings.ContainsAny(h, "/@ ") || strings.Contains(h, "://") {
		return errors.New("host is a server name or IP address only (no ftp://, user or folder)")
	}
	if p := in.Meta["port"]; p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return errors.New("port must be between 1 and 65535")
		}
	}
	if f := in.Meta["folder"]; f != "" && !strings.HasPrefix(f, "/") {
		return errors.New("folder must be an absolute path such as /home/user/backup")
	}
	if in.Kind == FTPLogin {
		switch in.Meta["tls"] {
		case ftp.TLSNone, ftp.TLSExplicit, ftp.TLSImplicit:
		default:
			return errors.New(`tls must be "", "explicit" or "implicit"`)
		}
		if in.Secret.Password == "" {
			return errors.New("password is required")
		}
		if in.Meta["host_key"] != "" || in.Secret.PrivateKey != "" {
			return errors.New("host_key and private_key are for SFTP connections")
		}
		return nil
	}
	if in.Meta["tls"] != "" || in.Meta["tls_insecure"] != "" {
		return errors.New("tls options are for FTP connections")
	}
	if k := in.Meta["host_key"]; k != "" && !strings.HasPrefix(k, "SHA256:") {
		return errors.New(`host_key is the server's SHA256 fingerprint ("SHA256:...", ssh-keygen -lf)`)
	}
	if in.Secret.Password == "" && in.Secret.PrivateKey == "" {
		return errors.New("a password or a private key is required")
	}
	return nil
}

func port(meta map[string]string) int {
	n, _ := strconv.Atoi(meta["port"])
	return n
}

func (m *Manager) ftpConfig(meta map[string]string, sec Secret) ftp.Config {
	return ftp.Config{Host: strings.TrimSpace(meta["host"]), Port: port(meta), User: meta["username"], Password: sec.Password,
		TLS: meta["tls"], SkipVerify: meta["tls_insecure"] == "1", AllowPrivate: m.AllowPrivateHosts}
}

func (m *Manager) sftpConfig(meta map[string]string, sec Secret) sftp.Config {
	return sftp.Config{Host: strings.TrimSpace(meta["host"]), Port: port(meta), User: meta["username"], Password: sec.Password,
		PrivateKey: sec.PrivateKey, Passphrase: sec.Passphrase, HostKey: meta["host_key"], AllowPrivate: m.AllowPrivateHosts}
}

// prepareRemote logs in once before a server connection is saved: it pins
// the SFTP host key, finds the start folder and fills the account label.
func (m *Manager) prepareRemote(ctx context.Context, c *pgstate.Connection, sec Secret) error {
	meta := map[string]string{}
	for k, v := range c.Meta {
		meta[k] = v
	}
	meta["host"] = strings.TrimSpace(meta["host"])
	var home string
	var err error
	if c.Kind == SFTPLogin {
		if meta["host_key"] == "" {
			if meta["host_key"], err = sftp.ScanHostKey(ctx, meta["host"], port(meta), m.AllowPrivateHosts); err != nil {
				return fmt.Errorf("could not reach the server: %w", err)
			}
		}
		home, err = sftp.Home(ctx, m.sftpConfig(meta, sec))
	} else {
		home, err = ftp.Home(ctx, m.ftpConfig(meta, sec))
	}
	if err != nil {
		if errors.Is(err, provider.ErrAuthExpired) {
			return errors.New("the server refused the user name or password")
		}
		return fmt.Errorf("could not connect: %w", err)
	}
	if meta["folder"] == "" {
		meta["folder"] = home
	}
	meta["folder"] = path.Clean(meta["folder"])
	acct := meta["username"] + "@" + meta["host"]
	if p := meta["port"]; p != "" {
		acct += ":" + p
	}
	meta["account"] = acct
	c.Meta = meta
	return nil
}

func (m *Manager) openRemote(c pgstate.Connection, sec Secret, u *url.URL) (provider.Provider, error) {
	if u.Host != "root" {
		return nil, fmt.Errorf("%s URIs start with %s://root/", u.Scheme, u.Scheme)
	}
	root := path.Join("/", c.Meta["folder"], u.Path)
	if c.Kind == SFTPLogin {
		return sftp.Open(m.sftpConfig(c.Meta, sec), root)
	}
	return ftp.Open(m.ftpConfig(c.Meta, sec), root)
}

// checkRemote logs in and lists the start folder, recording the result.
func (m *Manager) checkRemote(ctx context.Context, c pgstate.Connection, sec Secret) (pgstate.Connection, error) {
	u, _ := url.Parse(Scheme(c.Kind) + "://root/")
	p, err := m.openRemote(c, sec, u)
	if err == nil {
		_, err = provider.ListDir(ctx, p, "")
		if errors.Is(err, provider.ErrNotFound) {
			err = nil
		}
	}
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if serr := m.DB.SetConnectionHealth(ctx, c.ID, Classify(err), msg); serr != nil {
		return c, serr
	}
	return m.DB.Connection(ctx, c.ID)
}
