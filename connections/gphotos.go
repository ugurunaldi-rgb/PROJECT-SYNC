package connections

import (
	"context"
	"errors"

	"golang.org/x/oauth2"

	"github.com/ugurunaldi-rgb/project-sync/provider/gphotos"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// GooglePhotosScopes let the app see only what the person picks.
var GooglePhotosScopes = []string{"https://www.googleapis.com/auth/photospicker.mediaitems.readonly"}

// ReadOnly reports whether a connection kind can only be copied from.
func ReadOnly(kind string) bool { return kind == GPhotosOAuth }

func (m *Manager) photosConfig() *oauth2.Config {
	c := m.googleConfig()
	c.Scopes = GooglePhotosScopes
	return c
}

// photos opens connection c's current picking session.
func (m *Manager) photos(ctx context.Context, c pgstate.Connection, sec Secret) (*gphotos.Store, error) {
	if m.Google.ClientID == "" {
		return nil, errors.New("Google Photos connections need CLOUDSYNC_GOOGLE_CLIENT_ID/SECRET on the worker")
	}
	ts := m.refreshing(ctx, c, sec, m.photosConfig())
	return gphotos.New(oauth2.NewClient(ctx, ts), m.PhotosAPI, c.Meta["session"]), nil
}

func (m *Manager) photosOf(ctx context.Context, name string) (pgstate.Connection, *gphotos.Store, error) {
	c, err := m.DB.ConnectionByName(ctx, name)
	if err != nil {
		return c, nil, err
	}
	if c.Kind != GPhotosOAuth {
		return c, nil, pgstate.ErrConnNotFound
	}
	sec, err := m.unseal(c)
	if err != nil {
		return c, nil, err
	}
	st, err := m.photos(ctx, c, sec)
	return c, st, err
}

// PickPhotos starts a new picking session for connection name and returns the
// Google page where the person picks. It takes the place of the earlier pick.
func (m *Manager) PickPhotos(ctx context.Context, name string) (string, error) {
	c, st, err := m.photosOf(ctx, name)
	if err != nil {
		return "", err
	}
	ses, err := st.NewSession(ctx)
	if err != nil {
		return "", err
	}
	if c.Meta == nil {
		c.Meta = map[string]string{}
	}
	c.Meta["session"] = ses.ID
	if err := m.DB.ReplaceConnection(ctx, c.ID, c.Meta, c.Sealed); err != nil {
		return "", err
	}
	return ses.PickerURI + "/autoclose", nil
}

// PhotosPicked reports whether the person has finished picking.
func (m *Manager) PhotosPicked(ctx context.Context, name string) (bool, error) {
	c, st, err := m.photosOf(ctx, name)
	if err != nil || c.Meta["session"] == "" {
		return false, err
	}
	ses, err := st.Session(ctx)
	return ses.Picked, err
}
