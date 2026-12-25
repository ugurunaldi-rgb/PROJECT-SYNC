package sftp_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/sftpfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
	"github.com/ugurunaldi-rgb/project-sync/provider/sftp"
)

func cfg(s *sftpfake.Server) sftp.Config {
	return sftp.Config{Host: s.Host, Port: s.Port, User: s.User, Password: s.Password, HostKey: s.HostKey, AllowPrivate: true}
}

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		s := sftpfake.Start(t)
		st, err := sftp.Open(cfg(s), s.Root+"/data")
		if err != nil {
			t.Fatal(err)
		}
		return st
	})
}

// The same contract with OpenSSH's sftp-server answering. CI's Ubuntu runner
// must have it, so there a missing program fails instead of skipping.
func TestOpenSSHConformance(t *testing.T) {
	const bin = "/usr/lib/openssh/sftp-server"
	if _, err := os.Stat(bin); err != nil {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			t.Fatal(err)
		}
		t.Skip("OpenSSH sftp-server not installed")
	}
	t.Setenv("SFTP_SERVER", bin)
	TestConformance(t)
}

func TestScanAndPinnedHostKey(t *testing.T) {
	s := sftpfake.Start(t)
	ctx := context.Background()
	fp, err := sftp.ScanHostKey(ctx, s.Host, s.Port, true)
	if err != nil || fp != s.HostKey {
		t.Fatalf("scan = %q, %v; want %q", fp, err, s.HostKey)
	}
	c := cfg(s)
	c.HostKey = "SHA256:somethingelse"
	st, _ := sftp.Open(c, s.Root)
	if _, err := st.Stat(ctx, "x"); !errors.Is(err, sftp.ErrHostKey) || !errors.Is(err, provider.ErrFatal) {
		t.Fatalf("wrong host key err = %v", err)
	}
}

func TestBadPasswordIsAuthError(t *testing.T) {
	s := sftpfake.Start(t)
	c := cfg(s)
	c.Password = "wrong"
	st, _ := sftp.Open(c, s.Root)
	if _, err := st.Stat(context.Background(), "x"); !errors.Is(err, provider.ErrAuthExpired) {
		t.Fatalf("err = %v", err)
	}
}

func TestSessionIsShared(t *testing.T) {
	s := sftpfake.Start(t)
	st, _ := sftp.Open(cfg(s), s.Root)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := st.Put(ctx, "f", strings.NewReader("abc"), provider.PutMeta{Size: 3}); err != nil {
			t.Fatal(err)
		}
	}
	if s.Logins != 1 {
		t.Fatalf("logins = %d, want 1", s.Logins)
	}
}

func TestPrivateHostRefused(t *testing.T) {
	s := sftpfake.Start(t)
	c := cfg(s)
	c.AllowPrivate = false
	st, _ := sftp.Open(c, s.Root)
	if _, err := st.Stat(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "private network") {
		t.Fatalf("err = %v", err)
	}
}
