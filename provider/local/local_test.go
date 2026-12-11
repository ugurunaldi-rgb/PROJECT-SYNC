package local_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/local"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

func newStore(t *testing.T) *local.Store {
	s, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider { return newStore(t) })
}

func TestRejectsPathEscape(t *testing.T) {
	s := newStore(t)
	_, err := s.Put(context.Background(), "../evil", strings.NewReader("x"), provider.PutMeta{Size: 1})
	if !errors.Is(err, provider.ErrFatal) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeletePrunesEmptyDirs(t *testing.T) {
	root := t.TempDir()
	s, _ := local.New(root)
	ctx := context.Background()
	s.Put(ctx, "a/b/c.txt", strings.NewReader("x"), provider.PutMeta{Size: 1})
	if err := s.Delete(ctx, "a/b/c.txt", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Fatalf("empty dir not pruned: %v", err)
	}
}
