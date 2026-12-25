package gdrive_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/drivefake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/gdrive"
)

func TestSearchAndLink(t *testing.T) {
	ctx := context.Background()
	srv, svc := drivefake.New(t)
	s := gdrive.New(svc, "root", "")
	s.ExportNative()
	for _, k := range []string{"Belgeler/Fatura 2025.pdf", "Belgeler/notlar.txt", "fatura.txt"} {
		if _, err := s.Put(ctx, k, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
			t.Fatal(err)
		}
	}
	srv.AddGoogleDoc("root", "Fatura listesi")
	got, err := s.Search(ctx, "", "fatura", 10)
	paths := map[string]bool{}
	for _, o := range got {
		paths[o.Path] = true
	}
	if err != nil || len(got) != 3 || !paths["Belgeler/Fatura 2025.pdf"] || !paths["Fatura listesi.docx"] {
		t.Fatalf("search = %+v, %v", got, err)
	}
	if got, err := s.Search(ctx, "Belgeler", "fatura", 10); err != nil || len(got) != 1 {
		t.Fatalf("in one folder = %+v, %v", got, err)
	}
	// Camera names have no spaces: Drive's own search does not find the middle.
	if _, err := s.Put(ctx, "Foto/IMG_20250101_tatil.jpg", strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Search(ctx, "", "tatil", 10); err != nil || len(got) != 1 || got[0].Path != "Foto/IMG_20250101_tatil.jpg" {
		t.Fatalf("middle of a name = %+v, %v", got, err)
	}
	l, err := s.CreateLink(ctx, "Belgeler", true, time.Now())
	if err != nil || l.URL == "" || l.ID == "" || len(srv.Public) != 1 {
		t.Fatalf("link = %+v, %v", l, err)
	}
	// Public already: the owner's own setting, not ours to close.
	if again, err := s.CreateLink(ctx, "Belgeler", true, time.Now()); err != nil || again.ID != "" || again.URL != l.URL {
		t.Fatalf("already public = %+v, %v", again, err)
	}
	if err := s.CloseLink(ctx, l.ID); err != nil || len(srv.Public) != 0 {
		t.Fatalf("close: %v", err)
	}
	if err := s.CloseLink(ctx, l.ID); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("close again: %v", err)
	}
}
