// Package ftpfake runs an in-process FTP server (optionally with explicit
// TLS) on a temporary folder, for adapter tests.
package ftpfake

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	ftpserver "github.com/fclairamb/ftpserverlib"
	"github.com/spf13/afero"
)

// Server is a running fake serving Root for User/Password.
type Server struct {
	Host, User, Password, Root string
	Port                       int
	Logins                     atomic.Int32
	tls                        bool
	cert                       tls.Certificate
}

// Start serves t.TempDir(); withTLS offers AUTH TLS with a self-signed cert.
func Start(t *testing.T, withTLS bool) *Server {
	t.Helper()
	s := &Server{User: "test", Password: "secret", Root: t.TempDir(), tls: withTLS}
	if withTLS {
		s.cert = selfSigned(t)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	s.Host = host
	s.Port, _ = strconv.Atoi(port)
	srv := ftpserver.NewFtpServer(&driver{s: s, ln: ln})
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	t.Cleanup(func() { srv.Stop() })
	return s
}

type driver struct {
	s  *Server
	ln net.Listener
}

func (d *driver) GetSettings() (*ftpserver.Settings, error) {
	return &ftpserver.Settings{Listener: d.ln, PublicHost: "127.0.0.1", IdleTimeout: 60}, nil
}
func (d *driver) ClientConnected(ftpserver.ClientContext) (string, error) { return "fake ftp", nil }
func (d *driver) ClientDisconnected(ftpserver.ClientContext)              {}
func (d *driver) AuthUser(_ ftpserver.ClientContext, user, pass string) (ftpserver.ClientDriver, error) {
	if user != d.s.User || pass != d.s.Password {
		return nil, errors.New("denied")
	}
	d.s.Logins.Add(1)
	return afero.NewBasePathFs(afero.NewOsFs(), d.s.Root), nil
}
func (d *driver) GetTLSConfig() (*tls.Config, error) {
	if !d.s.tls {
		return nil, errors.New("no tls")
	}
	return &tls.Config{Certificates: []tls.Certificate{d.s.cert}}, nil
}

func selfSigned(t *testing.T) tls.Certificate {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
