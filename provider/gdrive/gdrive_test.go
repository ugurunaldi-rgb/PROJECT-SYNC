package gdrive_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"

	"github.com/ugurunaldi-rgb/project-sync/internal/drivefake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/gdrive"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		_, svc := drivefake.New(t)
		return gdrive.New(svc, "root", "some/prefix")
	})
}

func TestResumableUploadAndIfMatch(t *testing.T) {
	ctx := context.Background()
	_, svc := drivefake.New(t)
	s := gdrive.New(svc, "root", "")
	s.ChunkSize = 256 << 10
	body := bytes.Repeat([]byte("abcdefgh"), 100_000) // 800 KB -> resumable, 4 chunks
	o, err := s.Put(ctx, "a/b/big", bytes.NewReader(body), provider.PutMeta{Size: -1})
	if err != nil || o.Size != int64(len(body)) {
		t.Fatalf("put = %+v, %v", o, err)
	}
	rc, _, err := s.Get(ctx, "a/b/big", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, body) {
		t.Fatal("content mismatch")
	}
	if _, err := s.Put(ctx, "a/b/big", strings.NewReader("x"), provider.PutMeta{Size: 1, IfMatch: "999"}); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("stale IfMatch err = %v", err)
	}
}

// Drive holds two files of one name in one folder; each is read by its id.
func TestSameNameReadByID(t *testing.T) {
	ctx := context.Background()
	_, svc := drivefake.New(t)
	for _, body := range []string{"one", "two"} {
		if _, err := svc.Files.Create(&drive.File{Name: "x.bin", Parents: []string{"root"}}).Media(strings.NewReader(body)).Do(); err != nil {
			t.Fatal(err)
		}
	}
	s := gdrive.New(svc, "root", "")
	objs, err := provider.ListAll(ctx, s, "")
	if err != nil || len(objs) != 2 {
		t.Fatalf("list = %+v, %v", objs, err)
	}
	seen := map[string]bool{}
	for _, o := range objs {
		rc, _, err := s.Get(ctx, s.ByID(o.Path, o.ID), nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		seen[string(b)] = true
	}
	if !seen["one"] || !seen["two"] {
		t.Fatalf("read %v", seen)
	}
}

func TestGoogleDocsSkipped(t *testing.T) {
	srv, svc := drivefake.New(t)
	s := gdrive.New(svc, "root", "")
	ctx := context.Background()
	if _, err := s.Put(ctx, "real.txt", strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
		t.Fatal(err)
	}
	srv.AddGoogleDoc("root", "Notes")
	objs, err := provider.ListAll(ctx, s, "")
	if err != nil || len(objs) != 1 || objs[0].Path != "real.txt" {
		t.Fatalf("list = %+v, %v", objs, err)
	}
}

func TestChanges(t *testing.T) {
	ctx := context.Background()
	_, svc := drivefake.New(t)
	s := gdrive.New(svc, "root", "p")
	outside := gdrive.New(svc, "root", "")
	cs, tok, err := s.Changes(ctx, "")
	if err != nil || !cs.Reset || tok == "" {
		t.Fatalf("initial = %+v %q %v", cs, tok, err)
	}
	put := func(st *gdrive.Store, k string) {
		if _, err := st.Put(ctx, k, strings.NewReader(k), provider.PutMeta{Size: int64(len(k))}); err != nil {
			t.Fatal(err)
		}
	}
	put(s, "d/a")
	put(outside, "elsewhere")
	b, _ := s.Stat(ctx, "d/a")
	cs, tok2, err := s.Changes(ctx, tok)
	if err != nil || tok2 == tok {
		t.Fatal(err)
	}
	if got := summary(cs); got != "+d/a" {
		t.Fatalf("changes = %s", got)
	}
	if err := s.Delete(ctx, "d/a", ""); err != nil {
		t.Fatal(err)
	}
	cs, _, err = s.Changes(ctx, tok2)
	if err != nil || summary(cs) != "-"+b.ID {
		t.Fatalf("after delete = %s, %v", summary(cs), err)
	}
	if cs, _, err := s.Changes(ctx, "bogus"); err != nil || !cs.Reset {
		t.Fatalf("bad token = %+v %v", cs, err)
	}
}

func summary(cs provider.ChangeSet) string {
	var out []string
	for _, c := range cs.Changes {
		if c.Kind == provider.Deleted {
			out = append(out, "-"+c.Object.ID)
		} else {
			out = append(out, "+"+c.Object.Path)
		}
	}
	return strings.Join(out, ",")
}

// As a sync source, Docs/Sheets are exported (.docx/.xlsx), re-exported only
// when edited, and followed by the changes feed; Forms stay skipped.
func TestGoogleDocsExported(t *testing.T) {
	ctx := context.Background()
	srv, svc := drivefake.New(t)
	src, dst := gdrive.New(svc, "root", ""), memory.New()
	if _, err := src.Put(ctx, "real.txt", strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
		t.Fatal(err)
	}
	doc := srv.AddGoogleDoc("root", "Notes")
	srv.AddNative("root", "Budget", "application/vnd.google-apps.spreadsheet")
	srv.AddNative("root", "Survey", "application/vnd.google-apps.form")

	res, err := syncer.Run(ctx, src, dst, syncer.Options{MaxDelete: -1})
	if err != nil || !res.OK() || len(res.Copied) != 3 || res.BytesCopied <= 1 {
		t.Fatalf("first run = %+v, %v", res, err)
	}
	read := func(k string) string {
		rc, _, err := dst.Get(ctx, k, nil)
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		return string(b)
	}
	if got := read("Notes.docx"); !strings.HasPrefix(got, "export of Notes as application/vnd.openxmlformats-officedocument.wordprocessingml") {
		t.Fatalf("Notes.docx = %q", got)
	}
	if got := read("Budget.xlsx"); !strings.Contains(got, "spreadsheetml") {
		t.Fatalf("Budget.xlsx = %q", got)
	}
	if res, err := syncer.Run(ctx, src, dst, syncer.Options{MaxDelete: -1}); err != nil || len(res.Copied) != 0 {
		t.Fatalf("second run copied %v, %v", res.Copied, err)
	}

	tok, err := src.LatestCursor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	srv.Touch(doc)
	if res, err := syncer.Run(ctx, src, dst, syncer.Options{MaxDelete: -1}); err != nil || len(res.Copied) != 1 || res.Copied[0] != "Notes.docx" {
		t.Fatalf("after edit copied %v, %v", res.Copied, err)
	}
	cs, _, err := src.Changes(ctx, tok)
	if err != nil || len(cs.Changes) != 1 || cs.Changes[0].Object.Path != "Notes.docx" {
		t.Fatalf("changes = %+v, %v", cs, err)
	}

	// A Drive destination never sees native documents as files.
	d2 := gdrive.New(svc, "root", "")
	if objs, err := provider.ListAll(ctx, d2, ""); err != nil || len(objs) != 1 {
		t.Fatalf("destination view = %+v, %v", objs, err)
	}
}

// Files copied side by side into a folder that is not there yet must end up in
// one folder: Drive allows two of one name.
func TestParallelPutsMakeOneFolder(t *testing.T) {
	ctx := context.Background()
	fake, _ := drivefake.New(t)
	// A real Drive takes a moment to answer: the looks of two files overlap.
	svc, err := drive.NewService(ctx, option.WithEndpoint(fake.Endpoint()), option.WithHTTPClient(&http.Client{Transport: slow{}}))
	if err != nil {
		t.Fatal(err)
	}
	stores := []*gdrive.Store{gdrive.New(svc, "root", ""), gdrive.New(svc, "root", "")}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := stores[i%2].Put(ctx, fmt.Sprintf("a/b/f%d", i), strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var names []string
	err = svc.Files.List().Q("mimeType = 'application/vnd.google-apps.folder' and trashed = false").
		Pages(ctx, func(l *drive.FileList) error {
			for _, f := range l.Files {
				names = append(names, f.Name)
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 {
		t.Fatalf("folders = %q, want a and b once each", names)
	}
}

type slow struct{}

func (slow) RoundTrip(r *http.Request) (*http.Response, error) {
	time.Sleep(20 * time.Millisecond)
	return http.DefaultTransport.RoundTrip(r)
}

type noUpload struct{}

func (noUpload) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.Contains(r.URL.Path, "/upload/") {
		return nil, errors.New("stream error: CANCEL; received from peer")
	}
	return http.DefaultTransport.RoundTrip(r)
}

// A dropped upload is a passing fault: the engine sends the file again.
func TestDroppedUploadIsRetryable(t *testing.T) {
	ctx := context.Background()
	fake, _ := drivefake.New(t)
	svc, err := drive.NewService(ctx, option.WithEndpoint(fake.Endpoint()), option.WithHTTPClient(&http.Client{Transport: noUpload{}}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = gdrive.New(svc, "root", "").Put(ctx, "a.txt", strings.NewReader("x"), provider.PutMeta{Size: 1})
	if !errors.Is(err, provider.ErrRetryable) {
		t.Fatalf("err = %v", err)
	}
}
