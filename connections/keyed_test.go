package connections_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/internal/davfake"
	"github.com/ugurunaldi-rgb/project-sync/internal/s3fake"
)

func TestS3CompatibleConnection(t *testing.T) {
	m, _ := setup(t)
	m.S3Endpoint = "" // only the connection's own endpoint may be used
	ctx := context.Background()
	ep := aws.ToString(s3fake.Client(t, "files", "other").Options().BaseEndpoint)
	in := connections.Input{Name: name(t), Kind: connections.S3Keys,
		Meta:   map[string]string{"service": "r2", "endpoint": ep, "region": "auto"},
		Secret: connections.Secret{AccessKeyID: "AKIATESTTEST", SecretAccessKey: "s"}}
	if _, err := m.Create(ctx, in, "admin@x"); !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("loopback endpoint allowed: %v", err)
	}
	m.AllowPrivateHosts = true
	c, err := m.Create(ctx, in, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	p, err := m.Open(ctx, c.ID, "s3://files/yedek", "")
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	if ents, err := m.Browse(ctx, c.Name, ""); err != nil || len(ents) != 2 {
		t.Fatalf("buckets = %+v, %v", ents, err)
	}
	if ents, err := m.Browse(ctx, c.Name, "files/yedek"); err != nil || len(ents) != 1 || ents[0].Path != "files/yedek/a" {
		t.Fatalf("browse = %+v, %v", ents, err)
	}
	if c, err = m.Check(ctx, c.Name); err != nil || c.Health != connections.HealthOK {
		t.Fatalf("check = %s, %v", c.Health, err)
	}

	// A key limited to one bucket: only that bucket is shown; a wrong name is refused.
	in.Name = name(t) + "-one"
	in.Meta = map[string]string{"endpoint": ep, "bucket": "missing"}
	if _, err := m.Create(ctx, in, "admin@x"); !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("missing bucket accepted: %v", err)
	}
	in.Meta = map[string]string{"endpoint": ep, "bucket": "files"}
	one, err := m.Create(ctx, in, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, one.ID) })
	if ents, err := m.Browse(ctx, one.Name, ""); err != nil || len(ents) != 1 || ents[0].Name != "files" {
		t.Fatalf("buckets = %+v, %v", ents, err)
	}
}

func TestWebDAVConnection(t *testing.T) {
	m, _ := setup(t)
	m.AllowPrivateHosts = true
	ctx := context.Background()
	s := davfake.Start(t)
	in := connections.Input{Name: name(t), Kind: connections.WebDAVLogin,
		Meta:   map[string]string{"service": "nextcloud", "endpoint": s.URL, "username": s.User},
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
	uri, err := connections.URIFor(c.Kind, "yedek")
	if err != nil || uri != "webdav://root/yedek" {
		t.Fatalf("uri = %s, %v", uri, err)
	}
	p, err := m.Open(ctx, c.ID, uri, "")
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	if ents, err := m.Browse(ctx, c.Name, "yedek"); err != nil || len(ents) != 1 || ents[0].Path != "yedek/a" {
		t.Fatalf("browse = %+v, %v", ents, err)
	}
	if _, known, err := m.Space(ctx, c.Name); err != nil || known {
		t.Fatalf("space known = %v, %v", known, err)
	}
	s.Password = "changed"
	if c, err = m.Check(ctx, c.Name); err != nil || c.Health != connections.HealthError {
		t.Fatalf("check = %s, %v", c.Health, err)
	}
}

func TestKeyedValidate(t *testing.T) {
	keys := connections.Secret{AccessKeyID: "a", SecretAccessKey: "b", Password: "p"}
	for _, bad := range []connections.Input{
		{Kind: connections.S3Keys, Meta: map[string]string{"endpoint": "s3.example.com"}},
		{Kind: connections.S3Keys, Meta: map[string]string{"endpoint": "https://s3.example.com/bucket"}},
		{Kind: connections.S3Keys, Meta: map[string]string{"bucket": "a/b"}},
		{Kind: connections.S3Keys, Meta: map[string]string{"service": "<b>"}},
		{Kind: connections.WebDAVLogin, Meta: map[string]string{"endpoint": "https://x.example"}},
		{Kind: connections.WebDAVLogin, Meta: map[string]string{"endpoint": "ftp://x", "username": "u"}},
		{Kind: connections.WebDAVLogin, Meta: map[string]string{"endpoint": "https://u:p@x", "username": "u"}},
	} {
		bad.Secret = keys
		if err := connections.Validate(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
