package transfer

import (
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

func TestChanged(t *testing.T) {
	at := time.Unix(1000, 0)
	a := provider.Object{Size: 1, ModTime: at, ETag: "1", Hashes: map[provider.HashType]string{"md5": "x"}}
	b := a
	b.ETag = "2" // Drive raises the version without the file changing
	if changed(a, b) {
		t.Error("a new version number alone")
	}
	b.Hashes = map[provider.HashType]string{"md5": "y"}
	if !changed(a, b) {
		t.Error("new content, same size and time")
	}
	c, d := provider.Object{Size: 1, ETag: "1"}, provider.Object{Size: 1, ETag: "2"}
	if !changed(c, d) {
		t.Error("nothing but the version to go by")
	}
}
