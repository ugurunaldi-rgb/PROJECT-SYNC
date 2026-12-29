package connections_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/internal/davfake"
)

func TestNextcloudSignIn(t *testing.T) {
	m, _ := setup(t)
	m.AllowPrivateHosts = true
	ctx := context.Background()
	dav := davfake.Start(t)
	signedIn := false
	var nc *httptest.Server
	nc = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/index.php/login/v2":
			_, _ = w.Write([]byte(`{"login":"` + nc.URL + `/login","poll":{"token":"t1","endpoint":"` + nc.URL + `/poll"}}`))
		case r.URL.Path == "/poll" && r.PostFormValue("token") == "t1" && signedIn:
			// The app password works at the fake WebDAV server.
			_, _ = w.Write([]byte(`{"server":"` + dav.URL + `","loginName":"` + dav.User + `","appPassword":"` + dav.Password + `"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(nc.Close)
	n := name(t)
	login, handle, err := m.StartNextcloud(ctx, n, nc.URL, "admin@x")
	if err != nil || login != nc.URL+"/login" {
		t.Fatalf("start = %q, %v", login, err)
	}
	if _, done, err := m.PollNextcloud(ctx, handle, "admin@x"); err != nil || done {
		t.Fatalf("before sign-in: %v, %v", done, err)
	}
	signedIn = true
	if _, _, err := m.PollNextcloud(ctx, handle, "someone@else"); !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("another person's handle: %v", err)
	}
	// davfake serves at its root, so the saved address is not there.
	c, done, err := m.PollNextcloud(ctx, handle, "admin@x")
	if err == nil {
		t.Cleanup(func() { _ = m.DB.DeleteConnection(ctx, c.ID) })
		if !done || c.Meta["username"] != dav.User || c.Meta["endpoint"] != dav.URL+"/remote.php/webdav" {
			t.Fatalf("connection = %+v", c.Meta)
		}
	} else if !errors.Is(err, connections.ErrConnect) {
		t.Fatal(err)
	}
	if _, _, err := m.PollNextcloud(ctx, handle, "admin@x"); !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("handle used twice: %v", err)
	}
}

func TestB2FindsEndpoint(t *testing.T) {
	m, _ := setup(t)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, secret, _ := r.BasicAuth(); secret != "right" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(api.Close)
	m.B2API, m.AllowPrivateHosts = api.URL, true
	_, err := m.Create(context.Background(), connections.Input{Name: name(t), Kind: connections.S3Keys,
		Meta:   map[string]string{"service": "b2"},
		Secret: connections.Secret{AccessKeyID: "id", SecretAccessKey: "wrong"}}, "admin@x")
	if !errors.Is(err, connections.ErrConnect) {
		t.Fatalf("wrong key: %v", err)
	}
}
