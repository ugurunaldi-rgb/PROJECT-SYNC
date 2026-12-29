package connections

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/azblob"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

// ErrNeedFolder: the path is a connection's root of buckets or containers,
// where files cannot be written.
var ErrNeedFolder = errors.New("choose a bucket or folder first")

// Browsable reports whether the file browser can open a connection kind.
func Browsable(kind string) bool {
	switch kind {
	case OneDriveOAuth, GDriveOAuth, GPhotosOAuth, DropboxOAuth, BoxOAuth, S3Keys, S3Role, AzureConnStr, GCSAccount, FTPLogin, SFTPLogin, WebDAVLogin:
		return true
	}
	return false
}

// cleanPath normalises a browser path ("" = the connection's root) and
// refuses ".." segments.
func cleanPath(p string) (string, error) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "", nil
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid path %q", p)
		}
	}
	return p, nil
}

// OpenAt opens connection name for browser path p and returns the adapter and
// the path inside it. On S3 and Azure the first segment is the bucket or
// container; at their root (p == "") it returns ErrNeedFolder.
func (m *Manager) OpenAt(ctx context.Context, name, p string) (provider.Provider, string, error) {
	c, err := m.DB.ConnectionByName(ctx, name)
	if err != nil {
		return nil, "", err
	}
	if p, err = cleanPath(p); err != nil {
		return nil, "", err
	}
	var uri, rel string
	switch c.Kind {
	case OneDriveOAuth:
		uri, rel = "onedrive://me/", p
	case GDriveOAuth:
		uri, rel = "gdrive://root/", p
	case GPhotosOAuth:
		uri, rel = "gphotos://library/", p
	case DropboxOAuth:
		uri, rel = "dropbox://root/", p
	case BoxOAuth:
		uri, rel = "box://root/", p
	case FTPLogin, SFTPLogin, WebDAVLogin:
		uri, rel = Scheme(c.Kind)+"://root/", p
	case S3Keys, S3Role, AzureConnStr, GCSAccount:
		if p == "" {
			return nil, "", ErrNeedFolder
		}
		bucket, rest, _ := strings.Cut(p, "/")
		uri, rel = Scheme(c.Kind)+"://"+bucket+"/", rest
	default:
		return nil, "", fmt.Errorf("connection %q (%s) cannot be browsed", c.Name, c.Kind)
	}
	pr, err := m.open(ctx, c, uri, m.browseEndpoint(c))
	return pr, rel, err
}

// browseEndpoint is the operator's service URL override for the file browser.
func (m *Manager) browseEndpoint(c pgstate.Connection) string {
	switch {
	case c.Kind == S3Role, c.Kind == S3Keys && c.Meta["endpoint"] == "":
		return m.S3Endpoint
	case c.Kind == GCSAccount:
		return m.GCSEndpoint
	}
	return ""
}

// Entry is one row of the file browser.
type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"` // browser path, to pass back to Browse or a transfer
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"` // -1 = unknown (Google documents before export)
	Modified string `json:"modified,omitempty"`
}

// Browse lists one folder of connection name. Folders come first, then files,
// each by name.
func (m *Manager) Browse(ctx context.Context, name, p string) ([]Entry, error) {
	pr, rel, err := m.OpenAt(ctx, name, p)
	if errors.Is(err, ErrNeedFolder) {
		return m.roots(ctx, name)
	}
	if err != nil {
		return nil, err
	}
	ShowNative(pr) // Google documents are files too: listed as what they export to
	objs, err := provider.ListDir(ctx, pr, rel)
	if err != nil {
		return nil, err
	}
	base := strings.TrimSuffix(strings.TrimSuffix(strings.Trim(p, "/"), rel), "/") // bucket on S3/Azure
	out := make([]Entry, 0, len(objs))
	for _, o := range objs {
		e := Entry{Name: path.Base(o.Path), Path: strings.Trim(base+"/"+o.Path, "/"), Dir: o.IsDir, Size: o.Size}
		if strings.HasPrefix(e.Name, ".cloudsync") || strings.HasPrefix(o.Path, ".cloudsync/") {
			continue // sync bookkeeping
		}
		if !o.ModTime.IsZero() {
			e.Modified = o.ModTime.UTC().Format("2006-01-02T15:04:05Z")
		}
		out = append(out, e)
	}
	sortEntries(out)
	return out, nil
}

// ShowNative makes pr show documents that have no bytes of their own, under
// the name they export to. Only for reading and deleting them: a destination
// must never see them, or it would overwrite them.
func ShowNative(pr provider.Provider) {
	if e, ok := pr.(interface{ ExportNative() }); ok {
		e.ExportNative()
	}
}

// FolderSizes adds up every folder right under p in one pass, where the cloud
// can do that. ok is false where it cannot.
func (m *Manager) FolderSizes(ctx context.Context, name, p string) (sizes map[string]int64, ok bool, err error) {
	pr, rel, err := m.OpenAt(ctx, name, p)
	if err != nil {
		return nil, false, err
	}
	d, ok := pr.(provider.DirSizer)
	if !ok {
		return nil, false, nil
	}
	byName, err := d.DirSizes(ctx, rel)
	if err != nil {
		return nil, false, err
	}
	sizes = map[string]int64{}
	for n, v := range byName {
		sizes[strings.Trim(p+"/"+n, "/")] = v
	}
	return sizes, true, nil
}

func sortEntries(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].Dir != es[j].Dir {
			return es[i].Dir
		}
		return strings.ToLower(es[i].Name) < strings.ToLower(es[j].Name)
	})
}

// roots lists the buckets (S3) or containers (Azure) of a connection.
func (m *Manager) roots(ctx context.Context, name string) ([]Entry, error) {
	c, err := m.DB.ConnectionByName(ctx, name)
	if err != nil {
		return nil, err
	}
	return m.rootsOf(ctx, c)
}

func (m *Manager) rootsOf(ctx context.Context, c pgstate.Connection) ([]Entry, error) {
	if b := c.Meta["bucket"]; b != "" { // the credentials may not list the others
		return []Entry{{Name: b, Path: b, Dir: true}}, nil
	}
	sec, err := m.unseal(c)
	if err != nil {
		return nil, err
	}
	var names []string
	switch c.Kind {
	case S3Keys, S3Role:
		var pr provider.Provider
		if pr, err = m.open(ctx, c, "s3://bucket-list/", m.browseEndpoint(c)); err == nil {
			names, err = pr.(*s3p.Store).Buckets(ctx)
		}
	case AzureConnStr:
		names, err = azblob.Containers(ctx, sec.ConnectionString, m.azureOptions()...)
	case GCSAccount:
		names, err = m.gcsBuckets(ctx, c, sec)
	}
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(names))
	for _, n := range names {
		out = append(out, Entry{Name: n, Path: n, Dir: true})
	}
	sortEntries(out)
	return out, nil
}

// URIFor turns a file-browser folder of a connection kind into the pair URI
// that names it (scheduled syncs created from the customer app).
func URIFor(kind, folder string) (string, error) {
	p, err := cleanPath(folder)
	if err != nil {
		return "", err
	}
	switch kind {
	case OneDriveOAuth:
		return "onedrive://me/" + p, nil
	case GDriveOAuth:
		return "gdrive://root/" + p, nil
	case GPhotosOAuth:
		return "gphotos://library/" + p, nil
	case DropboxOAuth:
		return "dropbox://root/" + p, nil
	case BoxOAuth:
		return "box://root/" + p, nil
	case FTPLogin, SFTPLogin, WebDAVLogin:
		return Scheme(kind) + "://root/" + p, nil
	case S3Keys, S3Role, AzureConnStr, GCSAccount:
		if p == "" {
			return "", ErrNeedFolder
		}
		return Scheme(kind) + "://" + p, nil
	}
	return "", fmt.Errorf("%s connections cannot be used from the file browser", kind)
}

// FolderOf is the inverse of URIFor: the browser folder a pair URI names.
// ok is false for URIs the browser cannot show.
func FolderOf(kind, uri string) (string, bool) {
	var rest string
	var found bool
	switch kind {
	case OneDriveOAuth:
		rest, found = strings.CutPrefix(uri, "onedrive://me/")
	case GDriveOAuth:
		rest, found = strings.CutPrefix(uri, "gdrive://root/")
	case GPhotosOAuth:
		rest, found = strings.CutPrefix(uri, "gphotos://library/")
	case DropboxOAuth:
		rest, found = strings.CutPrefix(uri, "dropbox://root/")
	case BoxOAuth:
		rest, found = strings.CutPrefix(uri, "box://root/")
	case FTPLogin, SFTPLogin, WebDAVLogin:
		rest, found = strings.CutPrefix(uri, Scheme(kind)+"://root/")
	case S3Keys, S3Role, AzureConnStr, GCSAccount:
		rest, found = strings.CutPrefix(uri, Scheme(kind)+"://")
		if i := strings.IndexAny(rest, "?#"); i >= 0 {
			rest = rest[:i]
		}
	}
	if !found {
		return "", false
	}
	p, err := cleanPath(rest)
	return p, err == nil
}

// Space reports connection name's account quota; ok is false when the
// provider has none to report (S3, Azure, FTP...).
func (m *Manager) Space(ctx context.Context, name string) (sp provider.Space, ok bool, err error) {
	pr, _, err := m.OpenAt(ctx, name, "")
	if errors.Is(err, ErrNeedFolder) {
		return sp, false, nil
	}
	if err != nil {
		return sp, false, err
	}
	r, ok := pr.(provider.SpaceReporter)
	if !ok {
		return sp, false, nil
	}
	sp, err = r.Space(ctx)
	if errors.Is(err, provider.ErrUnsupported) { // this server reports none
		return sp, false, nil
	}
	return sp, err == nil, err
}

// FolderSize is the total of the files under a folder.
type FolderSize struct {
	Bytes   int64 `json:"bytes"`
	Files   int64 `json:"files"`
	Partial bool  `json:"partial,omitempty"` // stopped at MaxSizeObjects or the deadline
}

// MaxSizeObjects caps how many objects one Size call counts.
var MaxSizeObjects int64 = 500_000

// Size adds up every file under folder p of connection name (the whole
// connection at ""). It stops early, marking the result Partial, when ctx
// ends or after MaxSizeObjects objects.
func (m *Manager) Size(ctx context.Context, name, p string) (FolderSize, error) {
	var out FolderSize
	pr, rel, err := m.OpenAt(ctx, name, p)
	if errors.Is(err, ErrNeedFolder) { // S3/Azure/GCS root: every bucket
		roots, err := m.roots(ctx, name)
		if err != nil {
			return out, err
		}
		for _, r := range roots {
			s, err := m.Size(ctx, name, r.Path)
			if err != nil {
				return out, err
			}
			out.Bytes, out.Files, out.Partial = out.Bytes+s.Bytes, out.Files+s.Files, out.Partial || s.Partial
			if out.Partial {
				break
			}
		}
		return out, nil
	}
	if err != nil {
		return out, err
	}
	prefix := strings.Trim(rel, "/")
	if prefix != "" {
		prefix += "/"
	}
	cursor := ""
	for {
		page, err := pr.List(ctx, prefix, cursor)
		if ctx.Err() != nil {
			out.Partial = true
			return out, nil
		}
		if err != nil {
			return out, err
		}
		for _, o := range page.Objects {
			if o.IsDir || strings.HasPrefix(o.Path, ".cloudsync/") || strings.Contains(o.Path, "/.cloudsync/") {
				continue
			}
			if o.Size > 0 {
				out.Bytes += o.Size
			}
			out.Files++
		}
		if out.Files >= MaxSizeObjects {
			out.Partial = page.NextCursor != ""
			return out, nil
		}
		if page.NextCursor == "" {
			return out, nil
		}
		cursor = page.NextCursor
	}
}
