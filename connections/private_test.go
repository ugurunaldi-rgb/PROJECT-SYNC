package connections_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/internal/netguard"
)

// A customer's Azure connection string or Google key file names the server we
// talk to; neither may lead into the platform's own network.
func TestCloudCredentialsCannotReachPrivateHosts(t *testing.T) {
	m, _ := setup(t)
	m.AllowPrivateHosts = false
	ctx := context.Background()

	var tokens atomic.Int32
	_, err := m.Create(ctx, connections.Input{Name: name(t) + "g", Kind: connections.GCSAccount,
		Secret: connections.Secret{ServiceAccountJSON: serviceAccountKey(t, &tokens)}}, "a@x")
	if !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("key file with a private token address: %v", err)
	}

	c, err := m.Create(ctx, connections.Input{Name: name(t) + "a", Kind: connections.AzureConnStr,
		Secret: connections.Secret{ConnectionString: "DefaultEndpointsProtocol=http;AccountName=a;AccountKey=aGVsbG8=;BlobEndpoint=http://127.0.0.1:1/a;"}}, "a@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	p, err := m.Open(ctx, c.ID, "az://box/", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.List(ctx, "", ""); !errors.Is(err, netguard.ErrPrivate) {
		t.Fatalf("list: %v", err)
	}
	if _, err := m.Browse(ctx, c.Name, ""); !errors.Is(err, netguard.ErrPrivate) {
		t.Fatalf("browse: %v", err)
	}
}
