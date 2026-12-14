package connections

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/impersonate"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

type serviceAccount struct {
	Type        string `json:"type"`
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
}

// parseServiceAccount accepts only a Google service account key file, so a
// pasted credential of another type (external account, user login) cannot
// make the worker fetch tokens from somewhere else.
func parseServiceAccount(s string) (serviceAccount, error) {
	var sa serviceAccount
	if err := json.Unmarshal([]byte(s), &sa); err != nil {
		return sa, errors.New("service_account_json is not valid JSON (download the key file from IAM > Service accounts > Keys)")
	}
	if sa.Type != "service_account" || sa.ClientEmail == "" || !strings.Contains(sa.PrivateKey, "PRIVATE KEY") {
		return sa, errors.New(`service_account_json must be a service account key file ("type": "service_account")`)
	}
	return sa, nil
}

// gcsClient builds a Cloud Storage client for connection c. With "impersonate"
// set, the key (or, without one, the platform's own credentials) only mints
// short-lived tokens for the customer's service account.
func (m *Manager) gcsClient(ctx context.Context, c pgstate.Connection, sec Secret, endpoint string) (*storage.Client, error) {
	var base []option.ClientOption
	if sec.ServiceAccountJSON != "" {
		base = append(base, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(sec.ServiceAccountJSON)))
	}
	opts := base
	if imp := c.Meta["impersonate"]; imp != "" {
		ts, err := impersonate.CredentialsTokenSource(context.WithoutCancel(ctx), impersonate.CredentialsConfig{
			TargetPrincipal: imp, Scopes: []string{storage.ScopeFullControl}}, base...)
		if err != nil {
			return nil, err
		}
		opts = []option.ClientOption{option.WithTokenSource(m.tracked(ctx, c.ID, ts))}
	}
	if endpoint != "" {
		// JSON reads: the XML read path ignores a custom endpoint.
		opts = append(opts, option.WithEndpoint(strings.TrimRight(endpoint, "/")+"/storage/v1/"), storage.WithJSONReads())
	}
	return storage.NewClient(ctx, opts...)
}

// gcsBuckets lists the buckets of the connection's project.
func (m *Manager) gcsBuckets(ctx context.Context, c pgstate.Connection, sec Secret) ([]string, error) {
	cl, err := m.gcsClient(ctx, c, sec, m.GCSEndpoint)
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	var names []string
	it := cl.Buckets(ctx, c.Meta["project_id"])
	for {
		b, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
		names = append(names, b.Name)
	}
}
