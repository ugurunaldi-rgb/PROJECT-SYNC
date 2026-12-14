package transfer

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
	"github.com/ugurunaldi-rgb/project-sync/provider/memory"
)

func put(t *testing.T, p provider.Provider, key, body string) {
	t.Helper()
	if _, err := p.Put(context.Background(), key, strings.NewReader(body), provider.PutMeta{Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p provider.Provider, key string) string {
	t.Helper()
	rc, _, err := p.Get(context.Background(), key, nil)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func wait(t *testing.T, m *Manager, id string) Status {
	t.Helper()
	for range 500 {
		if st, _ := m.Get(id); st.Finished != nil {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("transfer did not finish")
	return Status{}
}

func setup() (*Manager, map[string]provider.Provider, *[2]int64) {
	clouds := map[string]provider.Provider{"a": memory.New(), "b": memory.New()}
	metered := &[2]int64{}
	m := &Manager{
		Open: func(_ context.Context, conn, p string) (provider.Provider, string, error) {
			pr, ok := clouds[conn]
			if !ok {
				return nil, "", errors.New("no such connection")
			}
			return pr, strings.Trim(p, "/"), nil
		},
		Meter: func(_ context.Context, bytes, files int64) error {
			metered[0], metered[1] = metered[0]+bytes, metered[1]+files
			return nil
		},
	}
	return m, clouds, metered
}

func TestCopyFolderAndFile(t *testing.T) {
	m, c, metered := setup()
	put(t, c["a"], "Docs/x.txt", "xx")
	put(t, c["a"], "Docs/sub/y.txt", "yyy")
	put(t, c["a"], "Docs/.cloudsync/manifest.json", "{}")
	put(t, c["a"], "solo.bin", "12345")
	put(t, c["b"], "Backup/solo.bin", "other") // same size: treated as identical
	put(t, c["b"], "Backup/Docs/x.txt", "different")

	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", DstPath: "Backup",
		Items: []Item{{Path: "Docs", Dir: true}, {Path: "solo.bin"}}}, "u@example.com")
	if err != nil {
		t.Fatal(err)
	}
	st = wait(t, m, st.ID)
	if st.State != Done || st.Files != 3 || st.FilesDone != 2 || st.Skipped != 1 || st.BytesDone != 5 || st.Bytes != 10 {
		t.Fatalf("status = %+v", st)
	}
	if got := read(t, c["b"], "Backup/Docs/sub/y.txt"); got != "yyy" {
		t.Fatalf("y = %q", got)
	}
	if got := read(t, c["b"], "Backup/Docs/x (2).txt"); got != "xx" {
		t.Fatalf("renamed copy = %q", got)
	}
	if got := read(t, c["b"], "Backup/Docs/x.txt"); got != "different" {
		t.Fatal("existing file was overwritten")
	}
	if _, err := c["b"].Stat(context.Background(), "Backup/Docs/.cloudsync/manifest.json"); !errors.Is(err, provider.ErrNotFound) {
		t.Fatal("sync bookkeeping was copied")
	}
	if metered[0] != 5 || metered[1] != 2 {
		t.Fatalf("metered = %v", metered)
	}
}

func TestValidate(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "D/f", "1")
	for _, r := range []Request{
		{SrcConn: "a", DstConn: "b"},
		{SrcConn: "a", DstConn: "a", DstPath: "D/in", Items: []Item{{Path: "D", Dir: true}}},
		{SrcConn: "a", DstConn: "a", DstPath: "D", Items: []Item{{Path: "D/f"}}},
		{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "/"}}},
	} {
		if _, err := m.Start(context.Background(), r, ""); !errors.Is(err, ErrBadRequest) {
			t.Errorf("%+v: err = %v", r, err)
		}
	}
	if _, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "zz", Items: []Item{{Path: "D/f"}}}, ""); err == nil {
		t.Error("unknown destination accepted")
	}
}

func TestMissingSourceFails(t *testing.T) {
	m, _, metered := setup()
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "nope.txt"}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	st = wait(t, m, st.ID)
	if st.State != Failed || len(st.Errors) != 1 || metered[0] != 0 {
		t.Fatalf("status = %+v", st)
	}
	if len(m.List()) != 1 {
		t.Fatal("list")
	}
}
