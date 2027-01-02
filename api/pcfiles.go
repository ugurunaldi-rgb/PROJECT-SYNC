package api

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"log"
	"math"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/connections"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/record"
	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// Transfers between a user's own computer and a connection, through the
// browser. Content streams straight through this server (ADR-0002): an
// upload's request body goes into the cloud's Put, a download is the cloud's
// Get copied into the response; nothing is written to our disk.
//
//	PUT /api/v1/connections/{name}/upload?path=FOLDER&name=REL/FILE   body = file
//	GET /api/v1/connections/{name}/download?path=FILE_OR_FOLDER        file, or .zip of a folder

// maxZipFiles caps a folder download.
const maxZipFiles = 20000

// cleanRel checks a file name sent by the browser (may hold sub-folders of a
// dropped folder) and returns it '/'-separated, without "." or "..".
func cleanRel(name string) (string, bool) {
	name = strings.Trim(strings.ReplaceAll(name, "\\", "/"), "/")
	if name == "" || len(name) > 1024 {
		return "", false
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "\x00\r\n") {
			return "", false
		}
	}
	return name, true
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	conn, folder := r.PathValue("name"), strings.Trim(r.URL.Query().Get("path"), "/")
	rel, ok := cleanRel(r.URL.Query().Get("name"))
	if !ok {
		fail(w, http.StatusBadRequest, "invalid file name")
		return
	}
	if _, ok := s.allowed(w, r, conn, path.Join(folder, rel), pgstate.AccessWrite); !ok {
		return
	}
	if !s.fits(w, r, max(r.ContentLength, 1)) {
		return
	}
	started := time.Now()
	dst, base, err := s.Conns.OpenAt(r.Context(), conn, folder)
	if !s.openOK(w, err) {
		return
	}
	size := r.ContentLength
	if size < 0 {
		size = -1
	}
	var cut int64 // send in pieces of this size
	if l, err := s.Conns.FileLimits(r.Context(), conn); err == nil {
		if p := l.PieceSize(); r.URL.Query().Get("split") == "1" && p > 0 && size > p {
			cut = p
		} else if l.MaxFile > 0 && size > l.MaxFile {
			fail(w, http.StatusRequestEntityTooLarge, transfer.TooLarge(l.MaxFile).Error())
			return
		}
	}
	cr := &countingReader{r: r.Body}
	var key string
	var o provider.Object
	if q := r.URL.Query(); q.Get("sync") == "1" && cut == 0 { // phonesync.go
		var same bool
		was, werr := strconv.ParseInt(q.Get("was"), 10, 64)
		if werr != nil {
			was = -1
		}
		ms, _ := strconv.ParseInt(q.Get("mtime"), 10, 64)
		key, same, err = syncKey(r.Context(), dst, path.Join(base, rel), size, was, time.UnixMilli(ms))
		if err == nil && same {
			_, _ = io.Copy(io.Discard, r.Body)
			writeJSON(w, http.StatusCreated, map[string]any{"path": path.Join(folder, rel), "size": size, "same": true})
			return
		}
		if err == nil {
			o, err = dst.Put(r.Context(), key, cr, provider.PutMeta{Size: size, ContentType: r.Header.Get("Content-Type")})
		}
	} else if cut > 0 {
		key, o, err = putPieces(r.Context(), dst, path.Join(base, rel), cr, size, cut)
	} else if key, _, err = transfer.FreeKey(r.Context(), dst, path.Join(base, rel), -1); err == nil {
		o, err = dst.Put(r.Context(), key, cr, provider.PutMeta{Size: size, ContentType: r.Header.Get("Content-Type")})
	}
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	if s.Transfers != nil && s.Transfers.Meter != nil {
		_ = s.Transfers.Meter(r.Context(), cr.n, 1)
	}
	browserPath := path.Join(folder, strings.TrimPrefix(strings.TrimPrefix(key, base), "/"))
	s.audit1(r, "upload", conn+":/"+browserPath)
	s.recordOwn(r, record.Upload, transfer.Request{DstConn: conn, DstPath: folder, Items: []transfer.Item{{Path: rel}}}, started, cr.n, 1, true)
	writeJSON(w, http.StatusCreated, map[string]any{"path": browserPath, "size": o.Size, "renamed": key != path.Join(base, rel)})
}

// openOK writes the error of Conns.OpenAt, if any.
func (s *Server) openOK(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, pgstate.ErrConnNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, connections.ErrNeedFolder):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		fail(w, http.StatusBadGateway, err.Error())
	}
	return false
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

func attachment(name string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
		return v
	}
	return "attachment"
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	conn, p := r.PathValue("name"), strings.Trim(r.URL.Query().Get("path"), "/")
	if _, ok := s.allowed(w, r, conn, p, pgstate.AccessRead); !ok {
		return
	}
	src, key, err := s.Conns.OpenAt(r.Context(), conn, p)
	if err == nil {
		connections.ShowNative(src)
	}
	if errors.Is(err, connections.ErrNeedFolder) {
		fail(w, http.StatusBadRequest, "choose a file or folder to download")
		return
	}
	if !s.openOK(w, err) {
		return
	}
	s.send(w, r, src, key, conn, p)
}

// send streams the file at key, or the folder there as a zip; p is its path in
// connection conn.
func (s *Server) send(w http.ResponseWriter, r *http.Request, src provider.Provider, key, conn, p string) {
	ctx, started := r.Context(), time.Now()
	name := path.Base("/" + p)
	if p == "" {
		name = conn
	}
	if key != "" {
		rc, o, err := src.Get(ctx, key, nil)
		if err == nil {
			defer rc.Close()
			if !s.fits(w, r, o.Size) {
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", attachment(name))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if o.Size >= 0 {
				w.Header().Set("Content-Length", strconv.FormatInt(o.Size, 10))
			}
			n, err := io.Copy(w, rc)
			s.meterDownload(r, n, 1, conn, transfer.Item{Path: p}, started, err == nil)
			return
		}
		if !errors.Is(err, provider.ErrNotFound) {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	// A folder: stream it as a zip.
	prefix := ""
	if key != "" {
		prefix = key + "/"
	}
	// The folder is listed a page at a time and its files are sent as they are
	// found: a phone gives up on a download that sends nothing for long.
	first, err := src.List(ctx, prefix, "")
	for err == nil && len(first.Objects) == 0 && first.NextCursor != "" {
		first, err = src.List(ctx, prefix, first.NextCursor)
	}
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	if len(first.Objects) == 0 && !s.isFolder(ctx, conn, p) {
		fail(w, http.StatusNotFound, "no such file or folder")
		return
	}
	left := int64(math.MaxInt64)
	a, err := s.DB.Allowance(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	if a != nil {
		left = a.Left()
	}
	var size int64
	for _, o := range first.Objects {
		size += max(o.Size, 0)
	}
	if !s.fits(w, r, size) { // said in words while nothing is sent yet
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", attachment(name+".zip"))
	total, files, err := zipTree(ctx, w, src, prefix, first, left)
	s.meterDownload(r, total, files, conn, transfer.Item{Path: p, Dir: true}, started, err == nil)
	if err != nil {
		log.Printf("download %s:%s: %v", conn, p, err)
		panic(http.ErrAbortHandler) // the browser shows a failed download, not a broken zip
	}
}

// isFolder reports whether p is there as a folder: an empty one lists no
// files, and downloads as an empty zip.
func (s *Server) isFolder(ctx context.Context, conn, p string) bool {
	if p == "" {
		return true
	}
	dir, name := path.Split(p)
	entries, err := s.Conns.Browse(ctx, conn, strings.TrimSuffix(dir, "/"))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Dir && e.Name == name {
			return true
		}
	}
	return false
}

// zipTree writes the files under prefix to w as a zip, beginning with the page
// first; at most left bytes and maxZipFiles files.
func zipTree(ctx context.Context, w http.ResponseWriter, src provider.Provider, prefix string, first provider.Page, left int64) (total, files int64, err error) {
	zw := zip.NewWriter(w)
	for page := first; ; {
		for _, o := range page.Objects {
			if o.IsDir {
				continue
			}
			if files >= maxZipFiles {
				return total, files, errors.New("the folder has more than " + strconv.Itoa(maxZipFiles) + " files")
			}
			if max(o.Size, 0) > left-total {
				return total, files, errors.New("the folder is larger than what is left this month")
			}
			rc, _, err := src.Get(ctx, o.Path, nil)
			if err != nil {
				return total, files, err
			}
			fw, err := zw.CreateHeader(&zip.FileHeader{Name: strings.TrimPrefix(o.Path, prefix), Method: zip.Store, Modified: o.ModTime})
			if err == nil {
				var n int64
				n, err = io.Copy(fw, rc)
				total += n
			}
			rc.Close()
			if err == nil {
				err = zw.Flush()
			}
			if err != nil {
				return total, files, err
			}
			_ = http.NewResponseController(w).Flush()
			files++
		}
		if page.NextCursor == "" {
			return total, files, zw.Close()
		}
		if page, err = src.List(ctx, prefix, page.NextCursor); err != nil {
			return total, files, err
		}
	}
}

func (s *Server) meterDownload(r *http.Request, bytes, files int64, conn string, it transfer.Item, started time.Time, whole bool) {
	if s.Transfers != nil && s.Transfers.Meter != nil && bytes > 0 {
		_ = s.Transfers.Meter(r.Context(), bytes, files)
	}
	s.audit1(r, "download", conn+":/"+it.Path)
	s.recordOwn(r, record.Download, transfer.Request{SrcConn: conn, Items: []transfer.Item{it}}, started, bytes, files, whole)
}

// putPieces stores size bytes of r as "name.001", ".002"… of at most cut bytes
// each, and returns the first one. Nothing is left behind if one fails.
func putPieces(ctx context.Context, dst provider.Provider, name string, r io.Reader, size, cut int64) (string, provider.Object, error) {
	n := int((size + cut - 1) / cut)
	name, err := transfer.FreeSet(ctx, dst, name, n)
	if err != nil {
		return "", provider.Object{}, err
	}
	var first provider.Object
	for i := 1; i <= n; i++ {
		part := min(cut, size-int64(i-1)*cut)
		body := &countingReader{r: io.LimitReader(r, part)}
		o, err := dst.Put(ctx, transfer.PartName(name, i), body, provider.PutMeta{Size: part})
		if err == nil && body.n != part {
			err = errors.New("the upload ended early")
		}
		if err != nil {
			for k := 1; k <= i; k++ {
				_ = dst.Delete(context.WithoutCancel(ctx), transfer.PartName(name, k), "")
			}
			return "", provider.Object{}, err
		}
		if i == 1 {
			first = o
		}
	}
	return transfer.PartName(name, 1), first, nil
}
