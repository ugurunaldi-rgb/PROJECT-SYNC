package connections_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/connections"
)

// Scaleway answers a wrong key with a bare "Forbidden", the same as a key that
// lacks a right, so the message has to cover both.
func TestRefusedKeyMessage(t *testing.T) {
	m, _ := setup(t)
	m.AllowPrivateHosts = true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<Error><Code>Forbidden</Code><Message>Forbidden</Message></Error>"))
	}))
	t.Cleanup(srv.Close)
	for bucket, want := range map[string]string{
		"":      "check the key, or enter the bucket name",
		"files": "check the key and its access to this bucket",
	} {
		in := connections.Input{Name: name(t) + bucket, Kind: connections.S3Keys,
			Meta:   map[string]string{"service": "scaleway", "endpoint": srv.URL, "bucket": bucket},
			Secret: connections.Secret{AccessKeyID: "AKIATESTTEST", SecretAccessKey: "wrong"}}
		_, err := m.Create(context.Background(), in, "admin@x")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("bucket %q: err = %v, want %q", bucket, err, want)
		}
	}
}
