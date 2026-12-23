package connections

import (
	"slices"
	"testing"
)

func TestGatherPhotos(t *testing.T) {
	f := func(conn, path string, size int64) File {
		return File{Connection: conn, Entry: Entry{Name: path[max(0, len(path)-len("x.jpg")):], Path: path, Size: size}}
	}
	got, already := Gather([]File{
		f("home", "Photos/a.jpg", 1), // already in the folder
		f("home", "old/o.jpg", 7),    // the target cloud itself is left alone
		f("one", "p/a.jpg", 1),       // already there under this name and size
		f("one", "p/b.JPG", 2),
		f("one", "p/c.txt", 3),
		f("two", "q/b.JPG", 2), // the same photo again
		f("two", "q/v.mp4", 4),
	}, "home", "Photos", 1000)
	if already != 2 || len(got) != 2 {
		t.Fatalf("already %d, sources %+v", already, got)
	}
	if got[0].Connection != "one" || !slices.Equal(got[0].Paths, []string{"p/b.JPG"}) || got[0].Files != 1 || got[0].Bytes != 2 ||
		got[1].Connection != "two" || !slices.Equal(got[1].Paths, []string{"q/v.mp4"}) {
		t.Errorf("sources: %+v", got)
	}
}

func TestGatherKeepsCountingPastTheBatch(t *testing.T) {
	got, _ := Gather([]File{{Connection: "one", Entry: Entry{Name: "a.jpg", Path: "a.jpg", Size: 1}},
		{Connection: "one", Entry: Entry{Name: "b.jpg", Path: "b.jpg", Size: 2}}}, "home", "Photos", 1)
	if len(got) != 1 || got[0].Files != 2 || got[0].Bytes != 3 || len(got[0].Paths) != 1 {
		t.Errorf("sources: %+v", got)
	}
}
