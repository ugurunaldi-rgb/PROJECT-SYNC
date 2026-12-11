package s3_test

import (
	"fmt"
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
