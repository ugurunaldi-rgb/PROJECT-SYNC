package ftp_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/ftpfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/ftp"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

func cfg(s *ftpfake.Server) ftp.Config {
	return ftp.Config{Host: s.Host, Port: s.Port, User: s.User, Password: s.Password, AllowPrivate: true}
}

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		s := ftpfake.Start(t, false)
		st, err := ftp.Open(cfg(s), "/data")
		if err != nil {
			t.Fatal(err)
		}
		return st
	})
}

func TestExplicitTLS(t *testing.T) {
	s := ftpfake.Start(t, true)
	c := cfg(s)
	c.TLS = ftp.TLSExplicit
	ctx := context.Background()
	st, _ := ftp.Open(c, "/")
	if _, err := st.Stat(ctx, "x"); err == nil || errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("self-signed cert accepted without SkipVerify: %v", err)
	}
	c.SkipVerify = true
	st, _ = ftp.Open(c, "/")
	if _, err := st.Put(ctx, "a/b.txt", strings.NewReader("tls"), provider.PutMeta{Size: 3}); err != nil {
		t.Fatal(err)
	}
	rc, _, err := st.Get(ctx, "a/b.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	rc.Close()
}

func TestBadPasswordIsAuthError(t *testing.T) {
	s := ftpfake.Start(t, false)
	c := cfg(s)
	c.Password = "wrong"
	if err := ftp.Check(context.Background(), c, "/"); !errors.Is(err, provider.ErrAuthExpired) {
		t.Fatalf("err = %v", err)
	}
}

func TestConnectionsAreReused(t *testing.T) {
	s := ftpfake.Start(t, false)
	st, _ := ftp.Open(cfg(s), "/")
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := st.Put(ctx, "f", strings.NewReader("abc"), provider.PutMeta{Size: 3}); err != nil {
			t.Fatal(err)
		}
		rc, _, err := st.Get(ctx, "f", nil)
		if err != nil {
			t.Fatal(err)
		}
		rc.Close()
	}
	if n := s.Logins.Load(); n != 1 {
		t.Fatalf("logins = %d, want 1", n)
	}
}

func TestPrivateHostRefused(t *testing.T) {
	s := ftpfake.Start(t, false)
	c := cfg(s)
	c.AllowPrivate = false
	if err := ftp.Check(context.Background(), c, "/"); err == nil || !strings.Contains(err.Error(), "private network") {
		t.Fatalf("err = %v", err)
	}
}
