// Package registry maps sync URIs to provider adapters.
//
//	s3://bucket/prefix, gs://bucket/prefix, az://container/prefix,
//	onedrive://me/folder, onedrive://users/UPN/folder, onedrive://sites/SITE_ID/folder
//	or onedrive://DRIVE_ID/folder,
//	gdrive://root/folder or gdrive://FOLDER_OR_SHARED_DRIVE_ID/folder,
//	dropbox://root/folder, box://root/folder or box://FOLDER_ID/folder,
//	ftp://root/folder, sftp://root/folder and webdav://root/folder (stored connections only),
//	file:///path or a plain local path.
package registry

import (
	"context"
	"fmt"
	"net/url"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/azblob"
	"github.com/ugurunaldi-rgb/project-sync/provider/box"
	"github.com/ugurunaldi-rgb/project-sync/provider/dropbox"
	"github.com/ugurunaldi-rgb/project-sync/provider/gcs"
	"github.com/ugurunaldi-rgb/project-sync/provider/gdrive"
	"github.com/ugurunaldi-rgb/project-sync/provider/local"
	"github.com/ugurunaldi-rgb/project-sync/provider/onedrive"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
)

// Open returns the adapter for uri. endpoint overrides the service URL for
// S3-compatible stores, Azure Blob and Graph ("" = default).
func Open(ctx context.Context, uri, endpoint string) (provider.Provider, error) {
	u, err := url.Parse(uri)
	if err != nil || len(u.Scheme) <= 1 { // plain path (incl. Windows drive letters)
		return local.New(uri)
	}
	switch u.Scheme {
	case "file":
		return local.New(u.Path)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("missing bucket in %q", uri)
	}
	switch u.Scheme {
	case "s3":
		st, err := s3p.Open(ctx, u.Host, u.Path, endpoint)
		if err == nil {
			err = st.ApplyQuery(u.Query())
		}
		return st, err
	case "gs":
		return gcs.Open(ctx, u.Host, u.Path)
	case "az":
		return azblob.Open(u.Host, u.Path, endpoint)
	case "gdrive":
		return gdrive.Open(ctx, u.Host, u.Path)
	case "onedrive":
		return onedrive.Open(u.Host, u.Path, endpoint)
	case "dropbox":
		return dropbox.Open(u.Host, u.Path, endpoint)
	case "box":
		return box.Open(u.Host, u.Path, endpoint)
	case "ftp", "sftp", "webdav":
		return nil, fmt.Errorf("%s URIs need a stored connection (server, user and password)", u.Scheme)
	}
	return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
}

// Validate checks a URI's syntax without connecting or needing credentials.
func Validate(uri string) error {
	u, err := url.Parse(uri)
	if err != nil || len(u.Scheme) <= 1 || u.Scheme == "file" {
		return nil // local path
	}
	switch u.Scheme {
	case "onedrive":
		_, _, err := onedrive.Target(u.Host, u.Path)
		return err
	case "dropbox":
		if u.Host != "root" {
			return fmt.Errorf("dropbox URIs start with dropbox://root/")
		}
		return nil
	case "box":
		return nil
	case "gphotos":
		return nil
	case "ftp", "sftp", "webdav":
		if u.Host != "root" {
			return fmt.Errorf("%s URIs start with %s://root/", u.Scheme, u.Scheme)
		}
		return nil
	case "s3", "gs", "az", "gdrive":
		if u.Host == "" {
			return fmt.Errorf("missing bucket in %q", uri)
		}
		if u.Scheme == "s3" {
			return new(s3p.Store).ApplyQuery(u.Query())
		}
		if u.RawQuery != "" {
			return fmt.Errorf("%s URIs take no options", u.Scheme)
		}
		return nil
	}
	return fmt.Errorf("unsupported scheme %q", u.Scheme)
}
