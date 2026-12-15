package connections_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/internal/ftpfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/sftpfake"
)

func TestSFTPConnection(t *testing.T) {
	m, _ := setup(t)
	m.AllowPrivateHosts = true
	ctx := context.Background()
	s := sftpfake.Start(t)
	in := connections.Input{Name: name(t), Kind: connections.SFTPLogin,
		Meta:   map[string]string{"host": s.Host, "port": strconv.Itoa(s.Port), "username": s.User, "folder": s.Root},
		Secret: connections.Secret{Password: "wrong"}}
	if _, err := m.Create(ctx, in, "admin@x"); !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("bad password err = %v", err)
	}
	in.Secret.Password = s.Password
	c, err := m.Create(ctx, in, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Meta["host_key"] != s.HostKey || c.Meta["account"] != s.User+"@"+s.Host+":"+strconv.Itoa(s.Port) {
		t.Fatalf("meta = %v", c.Meta)
	}
	p, err := m.Open(ctx, c.ID, "sftp://root/yedek", "")
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	if _, err := os.Stat(filepath.Join(s.Root, "yedek", "a", "b.txt")); err != nil {
		t.Fatal(err)
	}
	ents, err := m.Browse(ctx, c.Name, "yedek")
	if err != nil || len(ents) != 1 || ents[0].Path != "yedek/a" || !ents[0].Dir {
		t.Fatalf("browse = %+v, %v", ents, err)
	}
	if u, _ := connections.URIFor(c.Kind, "yedek/a"); u != "sftp://root/yedek/a" {
		t.Fatalf("uri = %s", u)
	}
	if c, err = m.Check(ctx, c.Name); err != nil || c.Health != connections.HealthOK {
		t.Fatalf("check = %s, %v", c.Health, err)
	}
}

func TestFTPConnection(t *testing.T) {
	m, _ := setup(t)
	ctx := context.Background()
	s := ftpfake.Start(t, false)
	in := connections.Input{Name: name(t), Kind: connections.FTPLogin,
		Meta:   map[string]string{"host": s.Host, "port": strconv.Itoa(s.Port), "username": s.User},
		Secret: connections.Secret{Password: s.Password}}
	if _, err := m.Create(ctx, in, "admin@x"); !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("loopback allowed without AllowPrivateHosts: %v", err)
	}
	m.AllowPrivateHosts = true
	c, err := m.Create(ctx, in, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Meta["folder"] != "/" {
		t.Fatalf("meta = %v", c.Meta)
	}
	p, err := m.Open(ctx, c.ID, "ftp://root/", "")
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	if _, err := os.Stat(filepath.Join(s.Root, "a", "b.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestRemoteValidate(t *testing.T) {
	ok := connections.Input{Kind: connections.FTPLogin, Meta: map[string]string{"host": "ftp.example.com", "username": "u", "tls": "explicit"},
		Secret: connections.Secret{Password: "p"}}
	if err := connections.Validate(ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*connections.Input){
		func(i *connections.Input) { i.Meta["host"] = "ftp://ftp.example.com" },
		func(i *connections.Input) { i.Meta["port"] = "70000" },
		func(i *connections.Input) { i.Meta["tls"] = "yes" },
		func(i *connections.Input) { i.Secret.Password = "" },
		func(i *connections.Input) { i.Meta["folder"] = "relative" },
		func(i *connections.Input) { i.Kind = connections.SFTPLogin }, // tls is FTP only
		func(i *connections.Input) {
			i.Kind, i.Meta["tls"], i.Meta["host_key"] = connections.SFTPLogin, "", "md5:x"
		}, // fingerprint format
	} {
		in := connections.Input{Kind: ok.Kind, Meta: map[string]string{}, Secret: ok.Secret}
		for k, v := range ok.Meta {
			in.Meta[k] = v
		}
		bad(&in)
		if err := connections.Validate(in); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
}
