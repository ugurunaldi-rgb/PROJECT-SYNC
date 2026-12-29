package connections_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fsouza/fake-gcs-server/fakestorage"

	"github.com/ugurunaldi-rgb/project-sync/connections"
)

// serviceAccountKey returns a key file whose token_uri is a local fake.
func serviceAccountKey(t *testing.T, tokens *atomic.Int32) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"access_token":"ya29.test","token_type":"Bearer","expires_in":3600}`))
	}))
	t.Cleanup(tok.Close)
	b, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "proj-1", "client_email": "sync@proj-1.iam.gserviceaccount.com",
		"private_key_id": "k1", "client_id": "1", "token_uri": tok.URL,
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: must(x509.MarshalPKCS8PrivateKey(k))})),
	})
	return string(b)
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func TestGCSValidate(t *testing.T) {
	var n atomic.Int32
	key := serviceAccountKey(t, &n)
	for _, in := range []connections.Input{
		{Kind: connections.GCSAccount, Secret: connections.Secret{ServiceAccountJSON: key}},
		{Kind: connections.GCSAccount, Meta: map[string]string{"impersonate": "c@cust.iam.gserviceaccount.com", "project_id": "cust"}},
		{Kind: connections.GCSAccount, Meta: map[string]string{"impersonate": "c@cust.iam.gserviceaccount.com"}, Secret: connections.Secret{ServiceAccountJSON: key}},
	} {
		if err := connections.Validate(in); err != nil {
			t.Fatalf("%v: %v", in.Meta, err)
		}
	}
	for _, in := range []connections.Input{
		{Kind: connections.GCSAccount},
		{Kind: connections.GCSAccount, Secret: connections.Secret{ServiceAccountJSON: `{"type":"external_account"}`}},
		{Kind: connections.GCSAccount, Secret: connections.Secret{ServiceAccountJSON: "not json"}},
		{Kind: connections.GCSAccount, Meta: map[string]string{"impersonate": "someone@gmail.com", "project_id": "p"}},
		{Kind: connections.GCSAccount, Meta: map[string]string{"impersonate": "c@cust.iam.gserviceaccount.com"}},
	} {
		if connections.Validate(in) == nil {
			t.Fatalf("accepted %+v", in)
		}
	}
	if connections.Scheme(connections.GCSAccount) != "gs" {
		t.Fatal("scheme")
	}
}

func TestGCSConnection(t *testing.T) {
	m, _ := setup(t)
	m.AllowPrivateHosts = true // fake token server
	ctx := context.Background()
	srv, err := fakestorage.NewServerWithOptions(fakestorage.Options{Scheme: "http", NoListener: false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	srv.CreateBucketWithOpts(fakestorage.CreateBucketOpts{Name: "bkt"})
	var tokens atomic.Int32
	c, err := m.Create(ctx, connections.Input{Name: name(t), Kind: connections.GCSAccount,
		Secret: connections.Secret{ServiceAccountJSON: serviceAccountKey(t, &tokens)}}, "admin@x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
	if c.Meta["account"] != "sync@proj-1.iam.gserviceaccount.com" || c.Meta["project_id"] != "proj-1" {
		t.Fatalf("meta = %v", c.Meta)
	}
	p, err := m.Open(ctx, c.ID, "gs://bkt/pre", srv.URL())
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, p)
	if tokens.Load() == 0 {
		t.Fatal("key file was not used to fetch a token")
	}
	m.GCSEndpoint = srv.URL()
	es, err := m.Browse(ctx, c.Name, "")
	if err != nil || len(es) != 1 || es[0].Name != "bkt" {
		t.Fatalf("roots = %v, %v", es, err)
	}
}
