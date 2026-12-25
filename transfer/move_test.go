package transfer

import (
	"context"
	"testing"
)

func exists(t *testing.T, m *Manager, conn, key string) bool {
	t.Helper()
	p, _, err := m.Open(context.Background(), conn, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Stat(context.Background(), key)
	return err == nil
}

// Move removes only what was copied and seen at the destination.
func TestMove(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "new.txt", "new")
	put(t, c["a"], "there.txt", "mine")
	put(t, c["b"], "Backup/there.txt", "them") // same size: skipped, so not proven to be the same

	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "Backup", Move: true,
		Items: []Item{{Path: "new.txt"}, {Path: "there.txt"}}}, "u@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done {
		t.Fatalf("state %s: %v", st.State, st.Errors)
	}
	if got := read(t, c["b"], "Backup/new.txt"); got != "new" {
		t.Fatalf("destination: %q", got)
	}
	if exists(t, m, "a", "new.txt") {
		t.Error("the moved original is still at the source")
	}
	if !exists(t, m, "a", "there.txt") {
		t.Error("a skipped original was removed")
	}
}

func TestSameName(t *testing.T) {
	for conflict, want := range map[string]struct{ old, second string }{
		"":          {"old", "new content"},
		"skip":      {"old", ""},
		"overwrite": {"new content", ""},
	} {
		m, c, _ := setup()
		put(t, c["a"], "f.txt", "new content")
		put(t, c["b"], "d/f.txt", "old")
		st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "d", Conflict: conflict,
			Items: []Item{{Path: "f.txt"}}}, "u@example.com")
		if err != nil {
			t.Fatal(err)
		}
		wait(t, m, st.ID)
		if got := read(t, c["b"], "d/f.txt"); got != want.old {
			t.Errorf("%q: the file there is %q, want %q", conflict, got, want.old)
		}
		if has := exists(t, m, "b", "d/f (2).txt"); has != (want.second != "") {
			t.Errorf("%q: second file exists = %v", conflict, has)
		}
	}
}
