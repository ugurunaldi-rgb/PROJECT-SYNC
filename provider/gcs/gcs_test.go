package gcs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fsouza/fake-gcs-server/fakestorage"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/gcs"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

var n atomic.Int64

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		srv, err := fakestorage.NewServerWithOptions(fakestorage.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Stop)
		bucket := fmt.Sprintf("bucket-%d", n.Add(1))
		srv.CreateBucketWithOpts(fakestorage.CreateBucketOpts{Name: bucket})
		return gcs.New(srv.Client(), bucket, "some/prefix")
	})
}

func TestGenerationPrecondition(t *testing.T) {
	srv, err := fakestorage.NewServerWithOptions(fakestorage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	srv.CreateBucketWithOpts(fakestorage.CreateBucketOpts{Name: "b"})
	s := gcs.New(srv.Client(), "b", "")
	ctx := context.Background()
	o, err := s.Put(ctx, "k", strings.NewReader("v1"), provider.PutMeta{Size: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, "k", strings.NewReader("v2"), provider.PutMeta{Size: 2, IfMatch: "1"}); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("stale generation accepted: %v", err)
	}
	// fake-gcs-server ignores delete preconditions (real GCS enforces them), so only the happy path is checked.
	if err := s.Delete(ctx, "k", o.ETag); err != nil {
		t.Fatal(err)
	}
}
