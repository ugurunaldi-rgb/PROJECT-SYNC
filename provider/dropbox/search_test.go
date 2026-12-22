package dropbox_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/dropboxfake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

func TestSearch(t *testing.T) {
	ctx := context.Background()
	s := newStore(dropboxfake.New(t), "")
	for _, k := range []string{"Belgeler/Fatura.pdf", "notlar.txt"} {
		if _, err := s.Put(ctx, k, strings.NewReader("x"), provider.PutMeta{Size: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.Search(ctx, "", "fatura", 10); err != nil || len(got) != 1 || got[0].Path != "Belgeler/Fatura.pdf" {
		t.Fatalf("search = %+v, %v", got, err)
	}
}
