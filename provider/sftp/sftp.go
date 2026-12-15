// Package sftp is the SFTP (SSH file transfer) adapter. It connects lazily,
// shares one SSH session between parallel transfers and closes it after a
// minute of inactivity, so callers never need to close the Store.
//
// The server's host key must be pinned (Config.HostKey, "SHA256:..." as
// ssh-keygen -lf prints it); ScanHostKey reads it on first connect.
package sftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/remotefs"
)

// Config says how to reach and log in to a server.
type Config struct {
	Host       string
	Port       int // 0 = 22
	User       string
	Password   string
	PrivateKey string // PEM (OpenSSH or PKCS#8), optional
	Passphrase string // for an encrypted PrivateKey
	HostKey    string // required fingerprint, "SHA256:..."
	Timeout    time.Duration
	IdleClose  time.Duration // default 1 minute
	// AllowPrivate lets the server be on a private network (LAN, loopback);
	// off on public deployments so customers cannot reach our own network.
	AllowPrivate bool
}

func (c Config) addr() string {
	port := c.Port
	if port == 0 {
		port = 22
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

func (c Config) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return 20 * time.Second
}

// ErrHostKey: the server presented a different host key than the pinned one.
var ErrHostKey = errors.New("sftp: host key mismatch (server key changed or a man-in-the-middle)")

func (c Config) clientConfig() (*ssh.ClientConfig, error) {
	var auth []ssh.AuthMethod
	if c.PrivateKey != "" {
		var signer ssh.Signer
		var err error
		if c.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(c.PrivateKey), []byte(c.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(c.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("sftp: private key: %w", err)
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	if c.Password != "" {
		pw := c.Password
		auth = append(auth, ssh.Password(pw), ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
			ans := make([]string, len(qs))
			for i := range ans {
				ans[i] = pw
			}
			return ans, nil
		}))
	}
	if c.HostKey == "" {
		return nil, errors.New("sftp: host key fingerprint is required")
	}
	want := c.HostKey
	return &ssh.ClientConfig{
		User: c.User,
		Auth: auth,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != want {
				return ErrHostKey
			}
			return nil
		},
		Timeout: c.timeout(),
	}, nil
}

// ScanHostKey connects without logging in and returns the server's host key
// fingerprint (trust on first use when a connection is created).
func ScanHostKey(ctx context.Context, host string, port int, allowPrivate bool) (string, error) {
	cfg := Config{Host: host, Port: port, AllowPrivate: allowPrivate}
	var got string
	cc := &ssh.ClientConfig{User: "cloudsync-scan", Timeout: cfg.timeout(),
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			got = ssh.FingerprintSHA256(key)
			return errors.New("scanned")
		}}
	d := netguard.Dialer(cfg.AllowPrivate, net.Dialer{Timeout: cfg.timeout()})
	conn, err := d.DialContext(ctx, "tcp", cfg.addr())
	if err != nil {
		return "", fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	defer conn.Close()
	_, _, _, err = ssh.NewClientConn(conn, cfg.addr(), cc)
	if got == "" {
		return "", fmt.Errorf("sftp: no host key from %s: %v", cfg.addr(), err)
	}
	return got, nil
}

// session is the shared, lazily dialed connection.
type session struct {
	cfg    Config
	mu     sync.Mutex
	ssh    *ssh.Client
	cl     *sftp.Client
	active int
	timer  *time.Timer
}

func (s *session) get(ctx context.Context) (*sftp.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active++
	if s.timer != nil {
		s.timer.Stop()
	}
	if s.cl != nil {
		return s.cl, nil
	}
	cc, err := s.cfg.clientConfig()
	if err != nil {
		s.active--
		return nil, err
	}
	d := netguard.Dialer(s.cfg.AllowPrivate, net.Dialer{Timeout: s.cfg.timeout()})
	conn, err := d.DialContext(ctx, "tcp", s.cfg.addr())
	if err != nil {
		s.active--
		return nil, fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, s.cfg.addr(), cc)
	if err != nil {
		conn.Close()
		s.active--
		if errors.Is(err, ErrHostKey) {
			return nil, fmt.Errorf("%w: %w", provider.ErrFatal, ErrHostKey)
		}
		return nil, fmt.Errorf("%w: sftp login: %v", provider.ErrAuthExpired, err)
	}
	s.ssh = ssh.NewClient(c, chans, reqs)
	s.cl, err = sftp.NewClient(s.ssh, sftp.UseConcurrentWrites(true))
	if err != nil {
		s.ssh.Close()
		s.ssh, s.cl = nil, nil
		s.active--
		return nil, fmt.Errorf("sftp subsystem: %w", err)
	}
	return s.cl, nil
}

// put releases a client; err tells whether the connection broke.
func (s *session) put(cl *sftp.Client, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active--
	if err != nil && isConnErr(err) && s.cl == cl {
		s.closeLocked()
		return
	}
	if s.active == 0 && s.cl != nil {
		idle := s.cfg.IdleClose
		if idle <= 0 {
			idle = time.Minute
		}
		if s.timer == nil {
			s.timer = time.AfterFunc(idle, s.idle)
		} else {
			s.timer.Reset(idle)
		}
	}
}

func (s *session) idle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == 0 {
		s.closeLocked()
	}
}

func (s *session) closeLocked() {
	if s.cl != nil {
		s.cl.Close()
		s.ssh.Close()
	}
	s.cl, s.ssh = nil, nil
}

func isConnErr(err error) bool {
	var se *sftp.StatusError
	if errors.As(err, &se) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrExist) {
		return false
	}
	return true
}

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%w: %v", provider.ErrFatal, err)
	case isConnErr(err):
		return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	return err
}

// do runs f with a client, redialing once if the session had dropped.
func (s *session) do(ctx context.Context, f func(*sftp.Client) error) error {
	for attempt := 0; ; attempt++ {
		cl, err := s.get(ctx)
		if err != nil {
			return err
		}
		err = f(cl)
		s.put(cl, err)
		if err == nil || attempt > 0 || !isConnErr(err) {
			return mapErr(err)
		}
	}
}

type fsys struct{ s *session }

func entry(fi os.FileInfo) remotefs.Entry {
	return remotefs.Entry{Name: fi.Name(), Dir: fi.IsDir(), Size: fi.Size(), ModTime: fi.ModTime()}
}

func (f fsys) ReadDir(ctx context.Context, dir string) (out []remotefs.Entry, err error) {
	err = f.s.do(ctx, func(c *sftp.Client) error {
		fis, err := c.ReadDirContext(ctx, dir)
		out = out[:0]
		for _, fi := range fis {
			out = append(out, entry(fi))
		}
		return err
	})
	return out, err
}

func (f fsys) Stat(ctx context.Context, p string) (e remotefs.Entry, err error) {
	err = f.s.do(ctx, func(c *sftp.Client) error {
		fi, err := c.Stat(p)
		if err == nil {
			e = entry(fi)
		}
		return err
	})
	return e, err
}

type reader struct {
	*sftp.File
	s    *session
	cl   *sftp.Client
	once sync.Once
}

func (r *reader) Close() error {
	err := r.File.Close()
	r.once.Do(func() { r.s.put(r.cl, nil) })
	return err
}

func (f fsys) Open(ctx context.Context, p string, offset int64) (io.ReadCloser, error) {
	cl, err := f.s.get(ctx)
	if err != nil {
		return nil, err
	}
	fh, err := cl.Open(p)
	if err == nil && offset > 0 {
		_, err = fh.Seek(offset, io.SeekStart)
	}
	if err != nil {
		if fh != nil {
			fh.Close()
		}
		f.s.put(cl, err)
		return nil, mapErr(err)
	}
	return &reader{File: fh, s: f.s, cl: cl}, nil
}

func (f fsys) Create(ctx context.Context, p string, r io.Reader) error {
	cl, err := f.s.get(ctx)
	if err != nil {
		return err
	}
	fh, err := cl.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err == nil {
		_, err = fh.ReadFrom(r)
		if cerr := fh.Close(); err == nil {
			err = cerr
		}
	}
	f.s.put(cl, err)
	return mapErr(err)
}

func (f fsys) Rename(ctx context.Context, from, to string) error {
	return f.s.do(ctx, func(c *sftp.Client) error {
		if _, ok := c.HasExtension("posix-rename@openssh.com"); ok {
			return c.PosixRename(from, to)
		}
		if err := c.Remove(to); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return c.Rename(from, to)
	})
}

func (f fsys) Remove(ctx context.Context, p string) error {
	return f.s.do(ctx, func(c *sftp.Client) error { return c.Remove(p) })
}

func (f fsys) RemoveDir(ctx context.Context, p string) error {
	return f.s.do(ctx, func(c *sftp.Client) error { return c.RemoveDirectory(p) })
}

func (f fsys) Mkdir(ctx context.Context, p string) error {
	return f.s.do(ctx, func(c *sftp.Client) error {
		err := c.Mkdir(p)
		if err != nil {
			if fi, serr := c.Stat(p); serr == nil && fi.IsDir() {
				return nil
			}
		}
		return err
	})
}

// Open returns a Store for folder root on the server. Nothing is dialed until
// the first call.
func Open(cfg Config, root string) (*remotefs.Store, error) {
	if cfg.Host == "" || cfg.User == "" {
		return nil, errors.New("sftp: host and user are required")
	}
	if cfg.Password == "" && cfg.PrivateKey == "" {
		return nil, errors.New("sftp: a password or a private key is required")
	}
	if _, err := cfg.clientConfig(); err != nil {
		return nil, err
	}
	return remotefs.New(fsys{&session{cfg: cfg}}, root), nil
}

// Home logs in and returns the user's home folder.
func Home(ctx context.Context, cfg Config) (string, error) {
	s := &session{cfg: cfg}
	cl, err := s.get(ctx)
	if err != nil {
		return "", err
	}
	defer func() { s.mu.Lock(); s.closeLocked(); s.mu.Unlock() }()
	dir, err := cl.Getwd()
	if err != nil || dir == "" {
		return "/", nil
	}
	return dir, nil
}
