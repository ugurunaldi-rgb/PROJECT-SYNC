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

// Where a file's ID is only its path, two clouds share it: they are the same
// file only when everything else matches too.
func TestSameFile(t *testing.T) {
	at := time.Unix(1000, 0)
	a := provider.Object{ID: "d/x", Path: "d/x", Size: 3, ModTime: at}
	if !sameFile(a, a) {
		t.Error("one cloud connected twice")
	}
	b := a
	b.Size = 5
	if sameFile(a, b) {
		t.Error("two clouds, different sizes")
	}
	b = a
	b.ModTime = at.Add(time.Second)
	if sameFile(a, b) {
		t.Error("two clouds, written at different times")
	}
	c, d := provider.Object{ID: "abc", Path: "x", Size: 3}, provider.Object{ID: "abc", Path: "y", Size: 3}
	if !sameFile(c, d) {
		t.Error("an ID of the cloud's own says so")
	}
}
