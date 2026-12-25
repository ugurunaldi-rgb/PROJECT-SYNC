// Package sftpfake runs an in-process SSH server with the SFTP subsystem on a
// temporary folder, for adapter tests. With SFTP_SERVER set to the path of
// OpenSSH's sftp-server, that program answers instead of the Go one.
package sftpfake

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Server is a running fake.
type Server struct {
	Host, User, Password, HostKey string
	Port                          int
	Root                          string // folder served (absolute)
	Logins                        int
}

// Start serves t.TempDir() for user "test" / password "secret".
func Start(t *testing.T) *Server {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{User: "test", Password: "secret", Root: t.TempDir(), HostKey: ssh.FingerprintSHA256(signer.PublicKey())}
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		if c.User() == s.User && string(pw) == s.Password {
			s.Logins++
			return nil, nil
		}
		return nil, errDenied
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	s.Host = host
	s.Port, _ = strconv.Atoi(port)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(t, c, cfg)
		}
	}()
	return s
}

type denied struct{}

func (denied) Error() string { return "denied" }

var errDenied = denied{}

// external pipes the session to an sftp-server process.
func external(t *testing.T, bin string, ch ssh.Channel) {
	cmd := exec.Command(bin)
	cmd.Stdout, cmd.Stderr = ch, os.Stderr
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		t.Errorf("sftpfake: %s: %v", bin, err)
		return
	}
	go func() {
		io.Copy(in, ch)
		in.Close()
	}()
	cmd.Wait()
	ch.SendRequest("exit-status", false, make([]byte, 4))
}

func serve(t *testing.T, c net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		c.Close()
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			nc.Reject(ssh.UnknownChannelType, "no")
			continue
		}
		ch, in, err := nc.Accept()
		if err != nil {
			continue
		}
		go func() {
			for req := range in {
				ok := req.Type == "subsystem" && len(req.Payload) > 4 && string(req.Payload[4:]) == "sftp"
				req.Reply(ok, nil)
				if ok {
					go func() {
						if bin := os.Getenv("SFTP_SERVER"); bin != "" {
							external(t, bin, ch)
						} else if srv, err := sftp.NewServer(ch); err == nil {
							srv.Serve()
						}
						ch.Close()
					}()
				}
			}
		}()
	}
}
