package api

import (
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// Google Drive and OneDrive change a file's version on their own (thumbnails,
// indexing), so the content hash has the last word.
func TestSameAsSent(t *testing.T) {
	sent := receipt{Size: 5, ETag: "v1", HashType: provider.HashMD5, Hash: "abc"}
	obj := func(size int64, etag, md5 string) provider.Object {
		return provider.Object{Size: size, ETag: etag, Hashes: map[provider.HashType]string{provider.HashMD5: md5}}
	}
	for name, c := range map[string]struct {
		o    provider.Object
		same bool
	}{
		"untouched":                    {obj(5, "v1", "abc"), true},
		"new version, same content":    {obj(5, "v2", "abc"), true},
		"new version, other content":   {obj(5, "v2", "xyz"), false},
		"new version, no hash to tell": {provider.Object{Size: 5, ETag: "v2"}, false},
		"other size":                   {obj(6, "v1", "abc"), false},
	} {
		if got := sent.sameAs(c.o); got != c.same {
			t.Errorf("%s: %v", name, got)
		}
	}
}
