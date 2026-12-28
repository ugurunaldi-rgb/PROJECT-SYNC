package transfer

import (
	"context"
	"testing"
)

// The same folder sent again from another cloud: no " (2)" for what is already
// there (same name and size), and what is new still arrives.
func TestSameFolderFromAnotherSource(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "T/same.txt", "abc")
	put(t, c["a"], "T/samesize.txt", "new")
	put(t, c["a"], "T/bigger.txt", "longer body")
	put(t, c["a"], "T/fresh.txt", "f")
	put(t, c["b"], "T/same.txt", "abc")
	put(t, c["b"], "T/samesize.txt", "old")
	put(t, c["b"], "T/bigger.txt", "short")
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "T", Dir: true}}}, "u@example.com")
	if err != nil {
		t.Fatal(err)
	}
	wait(t, m, st.ID)
	for key, want := range map[string]string{
		"T/fresh.txt": "f", "T/samesize.txt": "old", // same name and size counts as the same file
		"T/bigger.txt": "short", "T/bigger (2).txt": "longer body",
	} {
		if got := read(t, c["b"], key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, key := range []string{"T/same (2).txt", "T/samesize (2).txt"} {
		if _, err := c["b"].Stat(context.Background(), key); err == nil {
			t.Errorf("%s was made", key)
		}
	}
}
