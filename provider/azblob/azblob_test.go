package azblob_test

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/azblob"
	"github.com/ugurunaldi-rgb/project-sync/provider/providertest"
)

// Azurite's well-known development account (public, not a secret).
const devKey = "Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="

var n atomic.Int64

// Runs against Azurite: set AZURITE_BLOB_URL (e.g. http://127.0.0.1:10000/devstoreaccount1).
func TestConformance(t *testing.T) {
	base := os.Getenv("AZURITE_BLOB_URL")
	if base == "" {
		t.Skip("AZURITE_BLOB_URL not set")
	}
	cs := fmt.Sprintf("DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=%s;BlobEndpoint=%s;", devKey, base)
	providertest.Run(t, func(t *testing.T) provider.Provider {
		name := fmt.Sprintf("c%d-%d", os.Getpid(), n.Add(1))
		cc, err := container.NewClientFromConnectionString(cs, name, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cc.Create(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cc.Delete(context.Background(), nil) })
		return azblob.New(cc, "some/prefix")
	})
}
