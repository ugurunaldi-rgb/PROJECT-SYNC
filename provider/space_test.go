package provider_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/box"
	"github.com/ugurunaldi-rgb/project-sync/provider/dropbox"
	"github.com/ugurunaldi-rgb/project-sync/provider/onedrive"
)

func TestSpace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/drive": // OneDrive
			_, _ = w.Write([]byte(`{"quota":{"used":10,"total":100}}`))
		case "/users/get_space_usage": // Dropbox
			_, _ = w.Write([]byte(`{"used":20,"allocation":{".tag":"individual","allocated":200}}`))
		case "/2.0/users/me": // Box
			_, _ = w.Write([]byte(`{"space_used":30,"space_amount":300}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tok := func(context.Context) (string, error) { return "t", nil }
	db := dropbox.New(nil, "")
	db.SetEndpoint(srv.URL)
	bx := box.New(nil, "0", "")
	bx.SetEndpoint(srv.URL)
	for name, r := range map[string]provider.SpaceReporter{
		"onedrive": onedrive.New(nil, srv.URL+"/drive", "", tok), "dropbox": db, "box": bx,
	} {
		sp, err := r.Space(context.Background())
		if err != nil || sp.Used == 0 || sp.Total != sp.Used*10 {
			t.Errorf("%s: %+v %v", name, sp, err)
		}
	}
}
