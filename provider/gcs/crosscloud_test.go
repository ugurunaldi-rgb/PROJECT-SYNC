package gcs_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fsouza/fake-gcs-server/fakestorage"

	"github.com/ugurunaldi-rgb/project-sync/internal/s3fake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/gcs"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
	"github.com/ugurunaldi-rgb/project-sync/syncer"
)

// MVP scenario: S3 -> GCS incremental sync, second run copies nothing.
func TestS3ToGCS(t *testing.T) {
	ctx := context.Background()
	src := s3p.New(s3fake.Client(t, "src"), "src", "data")
	srv, err := fakestorage.NewServerWithOptions(fakestorage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	srv.CreateBucketWithOpts(fakestorage.CreateBucketOpts{Name: "dst"})
	dst := gcs.New(srv.Client(), "dst", "backup")

	for _, k := range []string{"a.txt", "dir/b.txt"} {
		if _, err := src.Put(ctx, k, strings.NewReader("body-"+k), provider.PutMeta{Size: -1}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := syncer.Run(ctx, src, dst, syncer.Options{Workers: 2})
	if err != nil || !res.OK() || len(res.Copied) != 2 {
		t.Fatalf("first run: copied=%v err=%v errs=%v", res.Copied, err, res.Errors)
	}
	got, _ := dst.Stat(ctx, "dir/b.txt")
	want, _ := src.Stat(ctx, "dir/b.txt")
	if !provider.SameContent(got, want) {
		t.Fatalf("content differs: %+v vs %+v", got, want)
	}
	res, err = syncer.Run(ctx, src, dst, syncer.Options{})
	if err != nil || len(res.Copied) != 0 {
		t.Fatalf("second run copied %v, err %v", res.Copied, err)
	}
}
