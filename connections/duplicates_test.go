package connections

import (
	"testing"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

func TestGroupDuplicates(t *testing.T) {
	f := func(conn, path string, size int64, md5 string) File {
		x := File{Connection: conn, Entry: Entry{Name: path, Path: path, Size: size}}
		if md5 != "" {
			x.Hashes = map[provider.HashType]string{provider.HashMD5: md5}
		}
		return x
	}
	got := Duplicates([]File{
		f("a", "same.jpg", 10, "1"), f("b", "renamed.jpg", 10, "1"), // shared hash: certain
		f("a", "Tatil.jpg", 20, ""), f("b", "tatil.jpg", 20, "9"), // nothing to compare: likely
		f("a", "x.jpg", 30, "2"), f("b", "x.jpg", 30, "3"), // hashes differ
		f("a", "p.jpg", 40, ""), f("b", "q.jpg", 40, ""), // other name, nothing to compare
		f("a", "empty", 0, "4"), f("b", "empty", 0, "4"),
	})
	if len(got) != 2 {
		t.Fatalf("groups: %+v", got)
	}
	// the most space first
	if got[0].Size != 20 || got[0].Sure || len(got[0].Files) != 2 || got[1].Size != 10 || !got[1].Sure || len(got[1].Files) != 2 {
		t.Errorf("groups: %+v", got)
	}
}
