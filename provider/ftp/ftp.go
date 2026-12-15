// Package ftp is the FTP / FTPS adapter. FTP control connections are not
// safe for parallel use, so the Store keeps a small pool (Config.MaxConns)
// that it dials lazily and closes after a minute of inactivity; callers never
// need to close it.
package ftp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"path"
	"strconv"
	"sync"
	"time"

	"github.com/jlaffaye/ftp"

	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/remotefs"
)

// TLS modes.
const (
	TLSNone     = ""         // plain FTP (credentials travel unencrypted)
	TLSExplicit = "explicit" // AUTH TLS on port 21 (FTPES), the usual FTPS
	TLSImplicit = "implicit" // TLS from the first byte, port 990
)

// Config says how to reach and log in to a server.
type Config struct {
	Host       string
	Port       int // 0 = 21 (990 for implicit TLS)
	User       string
	Password   string
	TLS        string
	SkipVerify bool // accept any certificate (self-signed servers)
	MaxConns   int  // parallel connections, default 4
	// AllowPrivate lets the server be on a private network (LAN, loopback);
	// off on public deployments so customers cannot reach our own network.
	AllowPrivate bool
	Timeout      time.Duration
	IdleClose    time.Duration // default 1 minute
}

func (c Config) addr() string {
	port := c.Port
	if port == 0 {
		port = 21
		if c.TLS == TLSImplicit {
			port = 990
		}
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

type pool struct {
	cfg  Config
	sem  chan struct{}
	mu   sync.Mutex
	idle []*idleConn
}

type idleConn struct {
	c     *ftp.ServerConn
	since time.Time
}

func (p *pool) dial(ctx context.Context) (*ftp.ServerConn, error) {
	timeout := p.cfg.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	opts := []ftp.DialOption{ftp.DialWithContext(ctx), ftp.DialWithDialer(*netguard.Dialer(p.cfg.AllowPrivate, net.Dialer{Timeout: timeout}))}
	if p.cfg.TLS != TLSNone {
		tc := &tls.Config{ServerName: p.cfg.Host, InsecureSkipVerify: p.cfg.SkipVerify, ClientSessionCache: tls.NewLRUClientSessionCache(8)} // #nosec G402 -- opt-in per connection
		if p.cfg.TLS == TLSImplicit {
			opts = append(opts, ftp.DialWithTLS(tc))
		} else {
			opts = append(opts, ftp.DialWithExplicitTLS(tc))
		}
	}
	c, err := ftp.Dial(p.cfg.addr(), opts...)
	if err != nil {
		return nil, fmt.Errorf("%w: ftp connect: %v", provider.ErrRetryable, err)
	}
	if err := c.Login(p.cfg.User, p.cfg.Password); err != nil {
		c.Quit()
		var te *textproto.Error
		if errors.As(err, &te) && te.Code == ftp.StatusNotLoggedIn {
			return nil, fmt.Errorf("%w: ftp login: %v", provider.ErrAuthExpired, err)
		}
		return nil, fmt.Errorf("ftp login: %w", err)
	}
	return c, nil
}

func (p *pool) get(ctx context.Context) (*ftp.ServerConn, error) {
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	p.mu.Lock()
	if n := len(p.idle); n > 0 {
		ic := p.idle[n-1]
		p.idle = p.idle[:n-1]
		p.mu.Unlock()
		return ic.c, nil
	}
	p.mu.Unlock()
	c, err := p.dial(ctx)
	if err != nil {
		<-p.sem
	}
	return c, err
}

// put returns a connection; a broken one (err from the transport) is closed.
func (p *pool) put(c *ftp.ServerConn, err error) {
	defer func() { <-p.sem }()
	if err != nil && !isReply(err) {
		c.Quit()
		return
	}
	p.mu.Lock()
	p.idle = append(p.idle, &idleConn{c, time.Now()})
	first := len(p.idle) == 1
	p.mu.Unlock()
	if first {
		idle := p.cfg.IdleClose
		if idle <= 0 {
			idle = time.Minute
		}
		time.AfterFunc(idle, func() { p.reap(idle) })
	}
}

func (p *pool) reap(idle time.Duration) {
	p.mu.Lock()
	keep := p.idle[:0]
	var drop []*ftp.ServerConn
	for _, ic := range p.idle {
		if time.Since(ic.since) >= idle {
			drop = append(drop, ic.c)
		} else {
			keep = append(keep, ic)
		}
	}
	p.idle = keep
	again := len(keep) > 0
	p.mu.Unlock()
	for _, c := range drop {
		c.Quit()
	}
	if again {
		time.AfterFunc(idle, func() { p.reap(idle) })
	}
}

// isReply: the server answered (the connection is still usable).
func isReply(err error) bool {
	var te *textproto.Error
	return errors.As(err, &te)
}

func mapErr(err error) error {
	var te *textproto.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, provider.ErrRetryable), errors.Is(err, provider.ErrAuthExpired), errors.Is(err, provider.ErrNotFound):
		return err
	case errors.As(err, &te) && (te.Code == ftp.StatusFileUnavailable || te.Code == 450):
		return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
	case errors.As(err, &te) && te.Code >= 400 && te.Code < 500:
		return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	case !isReply(err):
		return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	return err
}

func (p *pool) do(ctx context.Context, f func(*ftp.ServerConn) error) error {
	for attempt := 0; ; attempt++ {
		c, err := p.get(ctx)
		if err != nil {
			return err
		}
		err = f(c)
		p.put(c, err)
		if err == nil || attempt > 0 || isReply(err) {
			return mapErr(err) // an idle connection the server dropped is retried once
		}
	}
}

type fsys struct{ p *pool }

func entry(e *ftp.Entry) remotefs.Entry {
	return remotefs.Entry{Name: path.Base(e.Name), Dir: e.Type == ftp.EntryTypeFolder, Size: int64(e.Size), ModTime: e.Time}
}

func (f fsys) ReadDir(ctx context.Context, dir string) (out []remotefs.Entry, err error) {
	err = f.p.do(ctx, func(c *ftp.ServerConn) error {
		// LIST of a missing folder is often an empty success; check it exists.
		if dir != "/" {
			if err := c.ChangeDir(dir); err != nil {
				return err
			}
		}
		ents, err := c.List(dir)
		out = out[:0]
		for _, e := range ents {
			if e.Type == ftp.EntryTypeLink {
				continue
			}
			out = append(out, entry(e))
		}
		return err
	})
	return out, err
}

func (f fsys) Stat(ctx context.Context, p string) (remotefs.Entry, error) {
	if p == "/" {
		return remotefs.Entry{Name: "/", Dir: true}, nil
	}
	dir, name := path.Split(p)
	ents, err := f.ReadDir(ctx, path.Clean(dir))
	if err != nil {
		return remotefs.Entry{}, err
	}
	for _, e := range ents {
		if e.Name == name {
			return e, nil
		}
	}
	return remotefs.Entry{}, fmt.Errorf("%w: %s", provider.ErrNotFound, p)
}

type reader struct {
	r    *ftp.Response
	p    *pool
	c    *ftp.ServerConn
	err  error
	once sync.Once
}

func (r *reader) Read(b []byte) (int, error) {
	n, err := r.r.Read(b)
	if err != nil && err != io.EOF {
		r.err = err
	}
	return n, err
}

func (r *reader) Close() error {
	err := r.r.Close()
	r.once.Do(func() {
		if r.err == nil && err != nil && !isReply(err) {
			r.err = err
		}
		r.p.put(r.c, r.err)
	})
	return nil // an early close aborts the transfer, which the server reports
}

func (f fsys) Open(ctx context.Context, p string, offset int64) (io.ReadCloser, error) {
	c, err := f.p.get(ctx)
	if err != nil {
		return nil, err
	}
	r, err := c.RetrFrom(p, uint64(offset))
	if err != nil {
		f.p.put(c, err)
		return nil, mapErr(err)
	}
	return &reader{r: r, p: f.p, c: c}, nil
}

func (f fsys) Create(ctx context.Context, p string, r io.Reader) error {
	c, err := f.p.get(ctx)
	if err != nil {
		return err
	}
	err = c.Stor(p, r)
	f.p.put(c, err)
	return mapErr(err)
}

func (f fsys) Rename(ctx context.Context, from, to string) error {
	return f.p.do(ctx, func(c *ftp.ServerConn) error {
		err := c.Rename(from, to)
		if err != nil && isReply(err) { // some servers (IIS) refuse to overwrite
			if c.Delete(to) == nil {
				err = c.Rename(from, to)
			}
		}
		return err
	})
}

func (f fsys) Remove(ctx context.Context, p string) error {
	return f.p.do(ctx, func(c *ftp.ServerConn) error { return c.Delete(p) })
}

func (f fsys) RemoveDir(ctx context.Context, p string) error {
	return f.p.do(ctx, func(c *ftp.ServerConn) error { return c.RemoveDir(p) })
}

func (f fsys) Mkdir(ctx context.Context, p string) error {
	return f.p.do(ctx, func(c *ftp.ServerConn) error {
		err := c.MakeDir(p)
		if err != nil && isReply(err) && c.ChangeDir(p) == nil {
			return nil // already there
		}
		return err
	})
}

// Open returns a Store for folder root on the server. Nothing is dialed until
// the first call.
func Open(cfg Config, root string) (*remotefs.Store, error) {
	if cfg.Host == "" || cfg.User == "" {
		return nil, errors.New("ftp: host and user are required")
	}
	switch cfg.TLS {
	case TLSNone, TLSExplicit, TLSImplicit:
	default:
		return nil, fmt.Errorf("ftp: unknown TLS mode %q", cfg.TLS)
	}
	n := cfg.MaxConns
	if n <= 0 {
		n = 4
	}
	return remotefs.New(fsys{&pool{cfg: cfg, sem: make(chan struct{}, n)}}, root), nil
}

// Check logs in once and lists root: the panel's "test connection".
func Check(ctx context.Context, cfg Config, root string) error {
	st, err := Open(cfg, root)
	if err != nil {
		return err
	}
	_, err = st.ListDir(ctx, "")
	if errors.Is(err, provider.ErrNotFound) {
		return nil // the folder is created on the first upload
	}
	return err
}

// Home logs in and returns the folder the server starts the user in.
func Home(ctx context.Context, cfg Config) (string, error) {
	p := &pool{cfg: cfg, sem: make(chan struct{}, 1)}
	c, err := p.dial(ctx)
	if err != nil {
		return "", err
	}
	defer c.Quit()
	dir, err := c.CurrentDir()
	if err != nil || dir == "" {
		return "/", nil // PWD is optional in practice
	}
	return dir, nil
}
