package onedrive_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

func TestSearchAndLink(t *testing.T) {
	ctx := context.Background()
	s, srv := newStore(t, "")
	for _, k := range []string{"Belgeler/Fatura 2025.pdf", "Belgeler/notlar.txt", "O'Brien/fatura.txt"} {
		if _, err := s.Put(ctx, k, strings.NewReader("fatura"), provider.PutMeta{Size: 6}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Search(ctx, "", "fatura", 10)
	if err != nil || len(got) != 2 { // notlar.txt only matches by content
		t.Fatalf("search = %+v, %v", got, err)
	}
	if got, err := s.Search(ctx, "", "o'brien", 10); err != nil || len(got) != 1 || !got[0].IsDir || got[0].Path != "O'Brien" {
		t.Fatalf("folder = %+v, %v", got, err)
	}
	l, err := s.CreateLink(ctx, "Belgeler/notlar.txt", false, time.Now())
	if err != nil || l.URL == "" || len(srv.Links) != 1 {
		t.Fatalf("link = %+v, %v", l, err)
	}
	if err := s.CloseLink(ctx, l.ID); err != nil || len(srv.Links) != 0 {
		t.Fatalf("close: %v, open %v", err, srv.Links)
	}
	if err := s.CloseLink(ctx, l.ID); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("close again: %v", err)
	}
}
