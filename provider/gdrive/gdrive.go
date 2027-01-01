// Package gdrive is the native adapter for Google Drive (My Drive and shared
// drives). Drive addresses files by ID, so the adapter resolves paths through a
// folder cache, and uses the changes API for delta tracking.
package gdrive

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

const (
	folderMime   = "application/vnd.google-apps.folder"
	googleAppsMT = "application/vnd.google-apps."
	fileFields   = "id,name,size,md5Checksum,sha1Checksum,sha256Checksum,modifiedTime,version,mimeType,parents,trashed"
	listPageSize = 200
)

// exports maps Google-native types to the file format they are exported as.
// Other native types (Forms, Sites, shortcuts...) have no export and are skipped.
var exports = map[string]struct{ ext, mime string }{
	googleAppsMT + "document":     {".docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
	googleAppsMT + "spreadsheet":  {".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	googleAppsMT + "presentation": {".pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
	googleAppsMT + "drawing":      {".pdf", "application/pdf"},
}

type Store struct {
	svc    *drive.Service
	root   string // folder id the store is rooted at ("root" = My Drive)
	prefix string // "" or "a/b" under root

	// ChunkSize is the in-memory upload chunk; bodies larger than it use a
	// resumable upload. Nothing is staged on disk (ADR-0002).
	ChunkSize int

	// Export makes Google Docs, Sheets, Slides and Drawings appear as
	// .docx/.xlsx/.pptx/.pdf files with unknown size, streamed from Drive's
	// export endpoint. Only a sync source turns it on (see ExportNative).
	Export bool

	mu   sync.Mutex
	dirs map[string]string // full folder path -> id ("" = root)
}

// ExportNative turns on Export; the syncer calls it on the source side only,
// so a Drive destination never lists, overwrites or deletes native documents.
func (s *Store) ExportNative() { s.Export = true }

// exported returns the export format of f, if f is a native document that
// is exported.
func (s *Store) exported(f *drive.File) (ext, mime string, ok bool) {
	if !s.Export {
		return "", "", false
	}
	e, ok := exports[f.MimeType]
	return e.ext, e.mime, ok
}

// New wraps a Drive service. rootID is "root" (My Drive), a folder id or a shared drive id.
func New(svc *drive.Service, rootID, prefix string) *Store {
	if rootID == "" {
		rootID = "root"
	}
	return &Store{svc: svc, root: rootID, prefix: strings.Trim(prefix, "/"),
		ChunkSize: 8 << 20, dirs: map[string]string{"": rootID}}
}

// Open uses Application Default Credentials with the drive scope.
func Open(ctx context.Context, rootID, prefix string, opts ...option.ClientOption) (*Store, error) {
	svc, err := drive.NewService(ctx, append([]option.ClientOption{option.WithScopes(drive.DriveScope)}, opts...)...)
	if err != nil {
		return nil, err
	}
	return New(svc, rootID, prefix), nil
}

func (s *Store) Capabilities() provider.Caps {
	// Drive has no atomic If-Match; IfMatch is checked against the file version
	// just before writing (best effort), so ConditionalPut stays false.
	return provider.Caps{Delta: true, Hashes: []provider.HashType{provider.HashMD5, provider.HashSHA1, provider.HashSHA256},
		MaxObjectSize: 5 << 40, ServerSideCopy: true, ReportsModTime: true}
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	var g *googleapi.Error
	if errors.As(err, &g) {
		switch c := g.Code; {
		case c == http.StatusNotFound:
			return fmt.Errorf("%w: %v", provider.ErrNotFound, err)
		case c == http.StatusPreconditionFailed || c == http.StatusConflict:
			return fmt.Errorf("%w: %v", provider.ErrConflict, err)
		case c == http.StatusTooManyRequests || c == http.StatusForbidden && strings.Contains(err.Error(), "ateLimitExceeded"):
			return &provider.RateLimitedError{RetryAfter: time.Second}
		case c == http.StatusUnauthorized:
			return fmt.Errorf("%w: %v", provider.ErrAuthExpired, err)
		case c >= 500:
			return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
		}
		return err
	}
	// No answer from Drive at all: the connection dropped on the way.
	var ne net.Error
	if errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %v", provider.ErrRetryable, err)
	}
	return err
}

func quote(s string) string { return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'" }

func (s *Store) full(p string) string { return strings.Trim(path.Join(s.prefix, p), "/") }

func (s *Store) rel(full string) string {
	if s.prefix == "" {
		return full
	}
	return strings.TrimPrefix(full, s.prefix+"/")
}

func parent(full string) string { return strings.Trim(path.Dir(full), "./") }

func (s *Store) list(ctx context.Context, q, token string, pageSize int64) (*drive.FileList, error) {
	c := s.svc.Files.List().Context(ctx).Q(q).PageSize(pageSize).
		SupportsAllDrives(true).IncludeItemsFromAllDrives(true).
		Fields(googleapi.Field("nextPageToken,files(" + fileFields + ")"))
	if token != "" {
		c = c.PageToken(token)
	}
	l, err := c.Do()
	return l, mapErr(err)
}

// child finds a non-trashed child by name.
func (s *Store) child(ctx context.Context, parentID, name string, folder bool) (*drive.File, error) {
	q := fmt.Sprintf("%s in parents and name = %s and trashed = false", quote(parentID), quote(name))
	if folder {
		q += " and mimeType = " + quote(folderMime)
	} else {
		q += " and mimeType != " + quote(folderMime)
	}
	l, err := s.list(ctx, q, "", 2)
	if err != nil {
		return nil, err
	}
	if len(l.Files) == 0 {
		return nil, fmt.Errorf("%w: %s", provider.ErrNotFound, name)
	}
	return l.Files[0], nil
}

// making holds a lock per folder being made (parent id and name), for all
// stores of this process: two transfers may fill one folder.
var making sync.Map

// folderID resolves (and with create, makes) the folder at full path.
func (s *Store) folderID(ctx context.Context, full string, create bool) (string, error) {
	s.mu.Lock()
	id, ok := s.dirs[full]
	s.mu.Unlock()
	if ok {
		return id, nil
	}
	pid, err := s.folderID(ctx, parent(full), create)
	if err != nil {
		return "", err
	}
	f, err := s.child(ctx, pid, path.Base(full), true)
	if errors.Is(err, provider.ErrNotFound) && create {
		// Drive takes two folders of one name: look again and make it in turn.
		l, _ := making.LoadOrStore(pid+"/"+path.Base(full), new(sync.Mutex))
		l.(*sync.Mutex).Lock()
		defer l.(*sync.Mutex).Unlock()
		f, err = s.child(ctx, pid, path.Base(full), true)
	}
	if errors.Is(err, provider.ErrNotFound) && create {
		f, err = s.svc.Files.Create(&drive.File{Name: path.Base(full), MimeType: folderMime, Parents: []string{pid}}).
			Context(ctx).SupportsAllDrives(true).Fields("id").Do()
		err = mapErr(err)
	}
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.dirs[full] = f.Id
	s.mu.Unlock()
	return f.Id, nil
}

func (s *Store) forget(full string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.dirs {
		if k == full || strings.HasPrefix(k, full+"/") {
			delete(s.dirs, k)
		}
	}
}

func (s *Store) lookup(ctx context.Context, p string) (*drive.File, error) {
	if _, id, ok := strings.Cut(p, "\x00"); ok {
		f, err := s.svc.Files.Get(id).Context(ctx).SupportsAllDrives(true).Fields(googleapi.Field(fileFields)).Do()
		return f, mapErr(err)
	}
	full := s.full(p)
	pid, err := s.folderID(ctx, parent(full), false)
	if err != nil {
		return nil, err
	}
	f, err := s.child(ctx, pid, path.Base(full), false)
	if errors.Is(err, provider.ErrNotFound) && s.Export {
		if nf := s.native(ctx, pid, path.Base(full)); nf != nil {
			return nf, nil
		}
	}
	if err == nil && strings.HasPrefix(f.MimeType, googleAppsMT) && s.Export {
		err = fmt.Errorf("%w: %s", provider.ErrNotFound, p) // listed only under its export name
	}
	return f, err
}

// ByID is a path that names one file among several of the same name, which
// Drive allows in a folder.
func (s *Store) ByID(p, id string) string { return p + "\x00" + id }

// native finds the native document whose export is named name ("Plan.docx" -> Doc "Plan").
func (s *Store) native(ctx context.Context, pid, name string) *drive.File {
	for mt, e := range exports {
		if base, ok := strings.CutSuffix(name, e.ext); ok && base != "" {
			l, err := s.list(ctx, fmt.Sprintf("%s in parents and name = %s and trashed = false and mimeType = %s",
				quote(pid), quote(base), quote(mt)), "", 2)
			if err == nil && len(l.Files) > 0 {
				return l.Files[0]
			}
		}
	}
	return nil
}

func toObject(f *drive.File, key string) provider.Object {
	o := provider.Object{ID: f.Id, Path: key, Size: f.Size, ETag: strconv.FormatInt(f.Version, 10),
		IsDir: f.MimeType == folderMime}
	o.ModTime, _ = time.Parse(time.RFC3339, f.ModifiedTime)
	h := map[provider.HashType]string{}
	for t, v := range map[provider.HashType]string{provider.HashMD5: f.Md5Checksum, provider.HashSHA1: f.Sha1Checksum, provider.HashSHA256: f.Sha256Checksum} {
		if v != "" {
			h[t] = strings.ToLower(v)
		}
	}
	if len(h) > 0 {
		o.Hashes = h
	}
	if strings.HasPrefix(f.MimeType, googleAppsMT) && !o.IsDir {
		o.Size = -1 // exported on read; the size is known only then
	}
	return o
}

type listCursor struct {
	Token  string    `json:"t,omitempty"`
	Dir    [2]string `json:"d"`           // folder being read: path, id
	Queue  []string  `json:"q,omitempty"` // pending folders as "id/path"
	Filter string    `json:"f,omitempty"`
}

// List walks folders breadth-first, one Drive page per call. Google-native
// documents (Docs, Sheets...) have no byte content: they are listed under
// their export name when Export is on, and skipped otherwise.
func (s *Store) List(ctx context.Context, p, cursor string) (provider.Page, error) {
	var c listCursor
	if cursor == "" {
		c.Filter = s.full(p)
		start := c.Filter
		if p != "" && !strings.HasSuffix(p, "/") {
			start = parent(c.Filter)
		} else if c.Filter != "" {
			c.Filter += "/"
		}
		id, err := s.folderID(ctx, start, false)
		if errors.Is(err, provider.ErrNotFound) {
			return provider.Page{}, nil
		} else if err != nil {
			return provider.Page{}, err
		}
		c.Dir = [2]string{start, id}
	} else {
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || json.Unmarshal(b, &c) != nil {
			return provider.Page{}, fmt.Errorf("%w: bad cursor", provider.ErrFatal)
		}
		if c.Token == "" {
			id, dir, _ := strings.Cut(c.Queue[0], "/")
			c.Dir, c.Queue = [2]string{dir, id}, c.Queue[1:]
		}
	}
	l, err := s.list(ctx, quote(c.Dir[1])+" in parents and trashed = false", c.Token, listPageSize)
	if err != nil {
		return provider.Page{}, err
	}
	var page provider.Page
	for _, f := range l.Files {
		full := strings.Trim(c.Dir[0]+"/"+f.Name, "/")
		switch {
		case f.MimeType == folderMime:
			if strings.HasPrefix(full+"/", c.Filter) || strings.HasPrefix(c.Filter, full+"/") {
				c.Queue = append(c.Queue, f.Id+"/"+full)
			}
		case strings.HasPrefix(f.MimeType, googleAppsMT):
			if ext, _, ok := s.exported(f); ok && strings.HasPrefix(full+ext, c.Filter) {
				page.Objects = append(page.Objects, toObject(f, s.rel(full+ext)))
			}
		case strings.HasPrefix(full, c.Filter):
			page.Objects = append(page.Objects, toObject(f, s.rel(full)))
		}
	}
	c.Token = l.NextPageToken
	if c.Token != "" || len(c.Queue) > 0 {
		b, _ := json.Marshal(c)
		page.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return page, nil
}

func (s *Store) Stat(ctx context.Context, p string) (provider.Object, error) {
	f, err := s.lookup(ctx, p)
	if err != nil {
		return provider.Object{}, err
	}
	return toObject(f, p), nil
}

func (s *Store) Get(ctx context.Context, p string, rng *provider.Range) (io.ReadCloser, provider.Object, error) {
	f, err := s.lookup(ctx, p)
	if err != nil {
		return nil, provider.Object{}, err
	}
	if strings.HasPrefix(f.MimeType, googleAppsMT) {
		_, mt, ok := s.exported(f)
		if !ok {
			return nil, provider.Object{}, fmt.Errorf("%w: google-native document %s needs export", provider.ErrUnsupported, p)
		}
		if rng != nil {
			return nil, provider.Object{}, fmt.Errorf("%w: range read of exported document %s", provider.ErrUnsupported, p)
		}
		resp, err := s.svc.Files.Export(f.Id, mt).Context(ctx).Download()
		if err != nil {
			return nil, provider.Object{}, mapErr(err)
		}
		return resp.Body, toObject(f, p), nil
	}
	c := s.svc.Files.Get(f.Id).Context(ctx).SupportsAllDrives(true)
	if rng != nil {
		r := fmt.Sprintf("bytes=%d-", rng.Offset)
		if rng.Length > 0 {
			r += strconv.FormatInt(rng.Offset+rng.Length-1, 10)
		}
		c.Header().Set("Range", r)
	}
	resp, err := c.Download()
	if err != nil {
		return nil, provider.Object{}, mapErr(err)
	}
	if err := provider.CheckRange(resp, rng); err != nil {
		return nil, provider.Object{}, err
	}
	return resp.Body, toObject(f, p), nil
}

func (s *Store) Put(ctx context.Context, p string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	full := s.full(p)
	existing, err := s.lookup(ctx, p)
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		return provider.Object{}, err
	}
	if existing != nil && strings.HasPrefix(existing.MimeType, googleAppsMT) {
		return provider.Object{}, fmt.Errorf("%w: %s is a Google-native document", provider.ErrConflict, p)
	}
	if meta.IfMatch != "" && (existing == nil || strconv.FormatInt(existing.Version, 10) != meta.IfMatch) {
		return provider.Object{}, fmt.Errorf("%w: %s changed", provider.ErrConflict, p)
	}
	chunk, release := readahead.Grow(int64(s.ChunkSize), meta.Size)
	defer release()
	if meta.Size >= 0 { // the client takes a whole chunk of memory even for a tiny file
		chunk = min(chunk, meta.Size+1)
	}
	// A piece is tried for ten minutes, not 32 seconds: a large file is not
	// started again for a short outage.
	mopts := []googleapi.MediaOption{googleapi.ChunkSize(int(chunk)), googleapi.ChunkRetryDeadline(10 * time.Minute)}
	if meta.ContentType != "" {
		mopts = append(mopts, googleapi.ContentType(meta.ContentType))
	}
	var f *drive.File
	if existing != nil {
		f, err = s.svc.Files.Update(existing.Id, &drive.File{}).Context(ctx).SupportsAllDrives(true).
			Media(r, mopts...).Fields(googleapi.Field(fileFields)).Do()
	} else {
		pid, perr := s.folderID(ctx, parent(full), true)
		if perr != nil {
			return provider.Object{}, perr
		}
		f, err = s.svc.Files.Create(&drive.File{Name: path.Base(full), Parents: []string{pid}}).Context(ctx).
			SupportsAllDrives(true).Media(r, mopts...).Fields(googleapi.Field(fileFields)).Do()
	}
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	return toObject(f, p), nil
}

// Delete moves the file to the customer's Drive trash (recoverable for 30 days).
// MakeFolder implements provider.FolderMaker.
func (s *Store) MakeFolder(ctx context.Context, p string) error {
	_, err := s.folderID(ctx, s.full(p), true)
	return err
}

func (s *Store) Delete(ctx context.Context, p, ifMatch string) error {
	f, err := s.lookup(ctx, p)
	if err != nil {
		return err
	}
	if ifMatch != "" && strconv.FormatInt(f.Version, 10) != ifMatch {
		return fmt.Errorf("%w: %s changed", provider.ErrConflict, p)
	}
	_, err = s.svc.Files.Update(f.Id, &drive.File{Trashed: true}).Context(ctx).SupportsAllDrives(true).Fields("id").Do()
	return mapErr(err)
}

// RemoveFolder trashes the folder; Drive takes its content along.
func (s *Store) RemoveFolder(ctx context.Context, p string) error {
	id, err := s.folderID(ctx, s.full(p), false)
	if err != nil {
		return err
	}
	_, err = s.svc.Files.Update(id, &drive.File{Trashed: true}).Context(ctx).SupportsAllDrives(true).Fields("id").Do()
	return mapErr(err)
}

// Move renames and re-parents server-side; an existing target is trashed first.
func (s *Store) Move(ctx context.Context, from, to string) (provider.Object, error) {
	src, err := s.lookup(ctx, from)
	if err != nil {
		return provider.Object{}, err
	}
	if old, err := s.lookup(ctx, to); err == nil && old.Id != src.Id {
		if err := s.Delete(ctx, to, ""); err != nil {
			return provider.Object{}, err
		}
	}
	dst := s.full(to)
	pid, err := s.folderID(ctx, parent(dst), true)
	if err != nil {
		return provider.Object{}, err
	}
	c := s.svc.Files.Update(src.Id, &drive.File{Name: path.Base(dst)}).Context(ctx).SupportsAllDrives(true).
		Fields(googleapi.Field(fileFields))
	if oldParent := strings.Join(src.Parents, ","); oldParent != pid {
		c = c.AddParents(pid).RemoveParents(oldParent)
	}
	f, err := c.Do()
	if err != nil {
		return provider.Object{}, mapErr(err)
	}
	return toObject(f, to), nil
}

// pathOf walks parents up to the store root; ok is false outside the store.
func (s *Store) pathOf(ctx context.Context, f *drive.File) (string, bool, error) {
	var parts []string
	for depth := 0; depth < 64; depth++ {
		if len(f.Parents) == 0 {
			return "", false, nil
		}
		parts = append([]string{f.Name}, parts...)
		pid := f.Parents[0]
		if pid == s.root || s.root == "root" && f.Parents[0] == s.dirs[""] {
			return strings.Join(parts, "/"), true, nil
		}
		var err error
		if f, err = s.svc.Files.Get(pid).Context(ctx).SupportsAllDrives(true).Fields("id,name,parents").Do(); err != nil {
			return "", false, mapErr(err)
		}
		if s.root == "root" && len(f.Parents) == 0 { // reached My Drive's real root id
			s.mu.Lock()
			s.dirs[""] = f.Id
			s.mu.Unlock()
			return strings.Join(parts, "/"), true, nil
		}
	}
	return "", false, nil
}

// Changes reads the Drive changes feed. token "" returns Reset plus a start
// token: the caller does one full List, then follows changes from there.
func (s *Store) Changes(ctx context.Context, token string) (provider.ChangeSet, string, error) {
	if token == "" {
		st, err := s.svc.Changes.GetStartPageToken().Context(ctx).SupportsAllDrives(true).Do()
		if err != nil {
			return provider.ChangeSet{}, "", mapErr(err)
		}
		return provider.ChangeSet{Reset: true}, st.StartPageToken, nil
	}
	var cs provider.ChangeSet
	for {
		l, err := s.svc.Changes.List(token).Context(ctx).SupportsAllDrives(true).IncludeItemsFromAllDrives(true).
			IncludeRemoved(true).Fields(googleapi.Field("nextPageToken,newStartPageToken,changes(fileId,removed,file(" + fileFields + "))")).Do()
		if err != nil {
			if g := (*googleapi.Error)(nil); errors.As(err, &g) && (g.Code == http.StatusGone || g.Code == http.StatusBadRequest) {
				return provider.ChangeSet{Reset: true}, "", nil
			}
			return provider.ChangeSet{}, "", mapErr(err)
		}
		for _, ch := range l.Changes {
			f := ch.File
			if ch.Removed || f == nil || f.Trashed {
				cs.Changes = append(cs.Changes, provider.Change{Kind: provider.Deleted, Object: provider.Object{ID: ch.FileId}})
				continue
			}
			ext, _, export := s.exported(f)
			if f.MimeType == folderMime || strings.HasPrefix(f.MimeType, googleAppsMT) && !export {
				continue
			}
			full, ok, err := s.pathOf(ctx, f)
			if err != nil {
				return provider.ChangeSet{}, "", err
			}
			if !ok || s.prefix != "" && !strings.HasPrefix(full, s.prefix+"/") {
				continue
			}
			cs.Changes = append(cs.Changes, provider.Change{Kind: provider.Upsert, Object: toObject(f, s.rel(full+ext))})
		}
		if l.NewStartPageToken != "" {
			return cs, l.NewStartPageToken, nil
		}
		token = l.NextPageToken
	}
}

// LatestCursor returns the changes start token for "now".
func (s *Store) LatestCursor(ctx context.Context) (string, error) {
	st, err := s.svc.Changes.GetStartPageToken().Context(ctx).SupportsAllDrives(true).Do()
	if err != nil {
		return "", mapErr(err)
	}
	return st.StartPageToken, nil
}

// ListDir lists one folder level (provider.DirLister).
func (s *Store) ListDir(ctx context.Context, dir string) ([]provider.Object, error) {
	full := s.full(dir)
	id, err := s.folderID(ctx, full, false)
	if err != nil {
		return nil, err
	}
	var out []provider.Object
	token := ""
	for {
		l, err := s.list(ctx, quote(id)+" in parents and trashed = false", token, listPageSize)
		if err != nil {
			return nil, err
		}
		for _, f := range l.Files {
			name := strings.Trim(full+"/"+f.Name, "/")
			switch {
			case f.MimeType == folderMime:
				out = append(out, toObject(f, s.rel(name)))
			case strings.HasPrefix(f.MimeType, googleAppsMT):
				if ext, _, ok := s.exported(f); ok {
					out = append(out, toObject(f, s.rel(name+ext)))
				}
			default:
				out = append(out, toObject(f, s.rel(name)))
			}
		}
		if token = l.NextPageToken; token == "" {
			return out, nil
		}
	}
}

// Space reports the account's storage quota (Total 0 = unlimited).
func (s *Store) Space(ctx context.Context) (provider.Space, error) {
	a, err := s.svc.About.Get().Fields("storageQuota").Context(ctx).Do()
	if err != nil {
		return provider.Space{}, mapErr(err)
	}
	if a.StorageQuota == nil {
		return provider.Space{}, nil
	}
	q := a.StorageQuota
	return provider.Space{Used: q.Usage, Total: q.Limit, Files: max(q.UsageInDrive-q.UsageInDriveTrash, 0),
		Trash: q.UsageInDriveTrash, Other: max(q.Usage-q.UsageInDrive, 0)}, nil
}

// DirSizes adds up every folder under dir from one listing of the whole drive
// (provider.DirSizer): one request per 1000 files instead of one per folder.
func (s *Store) DirSizes(ctx context.Context, dir string) (map[string]int64, error) {
	root, err := s.folderID(ctx, s.full(dir), false)
	if err != nil {
		return nil, err
	}
	if root == "root" { // parents name My Drive by its id
		f, err := s.svc.Files.Get(root).Context(ctx).Fields("id").Do()
		if err != nil {
			return nil, mapErr(err)
		}
		root = f.Id
	}
	kids := map[string][]*drive.File{}
	for token := ""; ; {
		l, err := s.list(ctx, "trashed = false", token, 1000)
		if err != nil {
			return nil, err
		}
		for _, f := range l.Files {
			if len(f.Parents) > 0 {
				kids[f.Parents[0]] = append(kids[f.Parents[0]], f)
			}
		}
		if token = l.NextPageToken; token == "" {
			break
		}
	}
	var sum func(id string, depth int) int64
	sum = func(id string, depth int) (n int64) {
		for _, f := range kids[id] {
			if f.MimeType != folderMime {
				n += f.Size
			} else if depth < 100 {
				n += sum(f.Id, depth+1)
			}
		}
		return n
	}
	out := map[string]int64{}
	for _, f := range kids[root] {
		if f.MimeType == folderMime {
			out[f.Name] += sum(f.Id, 0)
		}
	}
	return out, nil
}

// searchPages bounds one Search.
const searchPages = 5

// lookPages of 1000: how far a search goes through the file list itself when
// Drive's own search, which only matches the beginnings of words, finds nothing.
const lookPages = 10

// Search finds items by name (provider.Searcher).
func (s *Store) Search(ctx context.Context, dir, name string, limit int) ([]provider.Object, error) {
	q := "trashed = false"
	for _, w := range strings.Fields(name) {
		q += " and name contains " + quote(w)
	}
	base := s.full(dir)
	if base != "" {
		base += "/"
	}
	var out []provider.Object
	token := ""
	size, pages := int64(listPageSize), searchPages
	for page := 0; page < pages; page++ {
		l, err := s.list(ctx, q, token, size)
		if err != nil {
			return nil, err
		}
		for _, f := range l.Files {
			ext := ""
			if strings.HasPrefix(f.MimeType, googleAppsMT) && f.MimeType != folderMime {
				var ok bool
				if ext, _, ok = s.exported(f); !ok {
					continue
				}
			}
			if !provider.NameContains(f.Name+ext, name) {
				continue
			}
			full, ok, err := s.pathOf(ctx, f)
			if errors.Is(err, provider.ErrNotFound) {
				continue // in a folder this account cannot see
			}
			if err != nil {
				return nil, err
			}
			if full += ext; !ok || !strings.HasPrefix(full, base) {
				continue // shared with the user, not in their drive
			}
			if out = append(out, toObject(f, s.rel(full))); len(out) == limit {
				return out, nil
			}
		}
		token = l.NextPageToken
		if token != "" && page+1 < pages {
			continue
		}
		if len(out) > 0 || size != int64(listPageSize) {
			break
		}
		q, token, size, pages, page = "trashed = false", "", 1000, lookPages, -1
	}
	return out, nil
}

// CreateLink lets anyone with the link view the file or folder
// (provider.Linker). An item that is public already keeps its own setting:
// the link then has no ID, so closing ours never undoes what the owner set.
func (s *Store) CreateLink(ctx context.Context, p string, dir bool, _ time.Time) (provider.Link, error) {
	var id string
	if dir {
		var err error
		if id, err = s.folderID(ctx, s.full(p), false); err != nil {
			return provider.Link{}, err
		}
	} else {
		f, err := s.lookup(ctx, p)
		if err != nil {
			return provider.Link{}, err
		}
		id = f.Id
	}
	f, err := s.svc.Files.Get(id).Context(ctx).SupportsAllDrives(true).Fields("id,webViewLink").Do()
	if err != nil {
		return provider.Link{}, mapErr(err)
	}
	perms, err := s.svc.Permissions.List(id).Context(ctx).SupportsAllDrives(true).PageSize(100).Fields("permissions(id,type)").Do()
	if err != nil {
		return provider.Link{}, mapErr(err)
	}
	for _, x := range perms.Permissions {
		if x.Type == "anyone" {
			return provider.Link{URL: f.WebViewLink}, nil
		}
	}
	perm, err := s.svc.Permissions.Create(id, &drive.Permission{Type: "anyone", Role: "reader"}).
		Context(ctx).SupportsAllDrives(true).Fields("id").Do()
	if err != nil {
		return provider.Link{}, mapErr(err)
	}
	return provider.Link{URL: f.WebViewLink, ID: id + "/" + perm.Id}, nil
}

// CloseLink removes the link's permission.
func (s *Store) CloseLink(ctx context.Context, id string) error {
	file, perm, ok := strings.Cut(id, "/")
	if !ok {
		return fmt.Errorf("%w: bad link id", provider.ErrFatal)
	}
	return mapErr(s.svc.Permissions.Delete(file, perm).Context(ctx).SupportsAllDrives(true).Do())
}
