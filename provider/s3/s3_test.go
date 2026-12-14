package s3_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/internal/s3fake"
	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
	s3p "github.com/ugurunaldi-rgb/project-sync/provider/s3"
)

var n atomic.Int64

func TestConformance(t *testing.T) {
	providertest.Run(t, func(t *testing.T) provider.Provider {
		bucket := fmt.Sprintf("bucket-%d", n.Add(1))
		return s3p.New(s3fake.Client(t, bucket), bucket, "some/prefix")
	})
}

func TestSSEOptions(t *testing.T) {
	s := new(s3p.Store)
	for _, q := range []string{"", "sse=AES256", "sse=aws:kms", "sse=aws:kms&kms_key=arn:aws:kms:eu-central-1:1:key/x"} {
		v, _ := url.ParseQuery(q)
		if err := s.ApplyQuery(v); err != nil {
			t.Fatalf("%q: %v", q, err)
		}
	}
	for _, q := range []string{"sse=bad", "kms_key=x", "foo=1"} {
		v, _ := url.ParseQuery(q)
		if err := s.ApplyQuery(v); err == nil {
			t.Fatalf("%q accepted", q)
		}
	}
	// Writes still work with SSE-S3 requested (the fake ignores it), and under
	// SSE-KMS no MD5 is claimed from the ETag.
	ctx := context.Background()
	st := s3p.New(s3fake.Client(t, "sse"), "sse", "")
	st.SSE = "aws:kms"
	o, err := st.Put(ctx, "a", strings.NewReader("x"), provider.PutMeta{Size: 1})
	if err != nil || o.Hashes != nil {
		t.Fatalf("put %+v %v", o, err)
	}
}
