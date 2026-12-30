package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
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
	mu := &sync.Mutex{}
	m := &Manager{
		Open: func(_ context.Context, conn, p string) (provider.Provider, string, error) {
			pr, ok := clouds[conn]
			if !ok {
				return nil, "", errors.New("no such connection")
			}
			return pr, strings.Trim(p, "/"), nil
		},
		Meter: func(_ context.Context, bytes, files int64) error {
			mu.Lock() // several transfers count at once
			defer mu.Unlock()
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
	slices.Sort(st.Names)
	if !slices.Equal(st.Names, []string{"Docs/sub/y.txt", "Docs/x.txt"}) { // what was copied, not what was skipped
		t.Fatalf("names = %v", st.Names)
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

// A tenant's rest bounds a transfer: what fits is copied, one error tells why
// the others were not, and files already there cost nothing.
func TestMonthlyLimit(t *testing.T) {
	m, c, metered := setup()
	over := errors.New("limit reached")
	left := int64(7)
	m.Left = func(context.Context) (int64, bool, error, error) { return left - metered[0], true, over, nil }
	for _, n := range []string{"1", "2", "3", "4", "5"} {
		put(t, c["a"], "Docs/"+n, "xxx")
	}
	r := Request{SrcConn: "a", Items: []Item{{Path: "Docs", Dir: true}}, DstConn: "b", Org: 2}
	st, err := m.Start(context.Background(), r, "u")
	if err != nil {
		t.Fatal(err)
	}
	st = wait(t, m, st.ID)
	if st.State != Partial || st.FilesDone != 2 || st.BytesDone != 6 || len(st.Errors) != 1 || !strings.Contains(st.Errors[0], "limit reached") {
		t.Fatalf("limited: %+v", st)
	}
	left = 100 // next month: the rest follows, nothing is copied twice
	st, err = m.Start(context.Background(), r, "u")
	if err != nil {
		t.Fatal(err)
	}
	if st = wait(t, m, st.ID); st.State != Done || st.FilesDone != 3 || st.Skipped != 2 || metered[0] != 15 {
		t.Fatalf("after renewal: %+v, metered %d", st, metered[0])
	}
}

type stuck struct {
	provider.Provider
	free chan struct{}
}

func (s stuck) Stat(ctx context.Context, k string) (provider.Object, error) {
	<-s.free
	return s.Provider.Stat(ctx, k)
}

func TestMaxRunningPerTenant(t *testing.T) {
	m, c, _ := setup()
	m.Meter = nil // the transfers here end side by side; setup's counter is not locked
	put(t, c["a"], "x", "xx")
	s := stuck{c["a"], make(chan struct{})}
	c["a"] = s
	m.MaxRunning = func(org int64) int {
		if org == 1 {
			return 0
		}
		return 1
	}
	n := 0 // each asks for another folder: the same request would get the running one
	start := func(org int64) (Status, error) {
		n++
		return m.Start(context.Background(), Request{SrcConn: "a", Items: []Item{{Path: "x"}}, DstConn: "b", DstPath: fmt.Sprint(n), Org: org}, "u")
	}
	first, err := start(2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := start(2); !errors.Is(err, ErrBusy) {
		t.Fatalf("second transfer: %v", err)
	}
	for _, org := range []int64{3, 1, 1} { // other tenants, and one without a cap
		if _, err := start(org); err != nil {
			t.Fatalf("org %d: %v", org, err)
		}
	}
	close(s.free)
	wait(t, m, first.ID)
	if _, err := start(2); err != nil {
		t.Fatalf("after it ended: %v", err)
	}
}

// Names taken inside a folder are told beforehand, and each can be answered.
func TestClashesAndEach(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "Docs/x.txt", "new x")
	put(t, c["a"], "Docs/y.txt", "new y")
	put(t, c["a"], "Docs/z.txt", "new z")
	put(t, c["b"], "Docs/x.txt", "old")
	put(t, c["b"], "Docs/y.txt", "old")
	r := Request{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "Docs", Dir: true}}}
	got, err := m.Clashes(context.Background(), r)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"Docs/x.txt", "Docs/y.txt"}) {
		t.Fatalf("clashes = %v %v", got, err)
	}
	r.Each = map[string]string{"Docs/x.txt": "overwrite", "Docs/y.txt": "skip"}
	st, err := m.Start(context.Background(), r, "u@example.com")
	if err != nil {
		t.Fatal(err)
	}
	st = wait(t, m, st.ID)
	if st.State != Done || st.FilesDone != 2 || st.Skipped != 1 {
		t.Fatalf("status = %+v", st)
	}
	if x, y := read(t, c["b"], "Docs/x.txt"), read(t, c["b"], "Docs/y.txt"); x != "new x" || y != "old" {
		t.Fatalf("x = %q, y = %q", x, y)
	}
}

// "Keep both" chosen by a person makes a second file, also when the one there
// has the same size; only an unasked copy takes the size for "already there".
func TestKeepBothSameSize(t *testing.T) {
	for _, r := range []Request{
		{Each: map[string]string{"Docs/x.txt": "both"}},
		{Conflict: "both"},
	} {
		m, c, _ := setup()
		put(t, c["a"], "Docs/x.txt", "new")
		put(t, c["b"], "Docs/x.txt", "old")
		r.SrcConn, r.DstConn, r.Items = "a", "b", []Item{{Path: "Docs", Dir: true}}
		st, err := m.Start(context.Background(), r, "u@example.com")
		if err != nil {
			t.Fatal(err)
		}
		st = wait(t, m, st.ID)
		if st.State != Done || st.FilesDone != 1 || st.Skipped != 0 {
			t.Fatalf("status = %+v", st)
		}
		if x, y := read(t, c["b"], "Docs/x.txt"), read(t, c["b"], "Docs/x (2).txt"); x != "old" || y != "new" {
			t.Fatalf("x = %q, x (2) = %q", x, y)
		}
	}
}

// picky refuses a name, the way Dropbox refuses Thumbs.db.
type picky struct{ provider.Provider }

func (picky) Refuses(name string) bool { return name == "Thumbs.db" }

// A file the destination never takes is left out, not counted as a failure,
// and a move leaves it where it is.
func TestRefusedNamesLeftOut(t *testing.T) {
	m, c, _ := setup()
	put(t, c["a"], "Docs/x.txt", "x")
	put(t, c["a"], "Docs/Thumbs.db", "cache")
	open := m.Open
	m.Open = func(ctx context.Context, conn, p string) (provider.Provider, string, error) {
		pr, rel, err := open(ctx, conn, p)
		if conn == "b" && err == nil {
			pr = picky{pr}
		}
		return pr, rel, err
	}
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", Move: true, Items: []Item{{Path: "Docs", Dir: true}}}, "u@example.com")
	if err != nil {
		t.Fatal(err)
	}
	st = wait(t, m, st.ID)
	if st.State != Done || st.Files != 1 || st.FilesDone != 1 {
		t.Fatalf("status = %+v", st)
	}
	if got := read(t, c["a"], "Docs/Thumbs.db"); got != "cache" {
		t.Fatalf("left behind: %q", got)
	}
}

// A second tap or a repeated request while the copy runs gets the running
// transfer back; anything else asked for is a transfer of its own.
func TestSameRequestWhileRunning(t *testing.T) {
	m, c, _ := setup()
	m.Meter = nil
	put(t, c["a"], "x", "xx")
	s := stuck{c["a"], make(chan struct{})}
	c["a"] = s
	start := func(by, to string) Status {
		t.Helper()
		st, err := m.Start(context.Background(), Request{SrcConn: "a", Items: []Item{{Path: "x"}}, DstConn: "b", DstPath: to}, by)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	first := start("u", "f")
	if again := start("u", "/f/"); again.ID != first.ID {
		t.Fatal("the same request started a second transfer")
	}
	other, user := start("u", "g"), start("v", "f")
	if other.ID == first.ID || user.ID == first.ID {
		t.Fatal("another folder or person must get their own transfer")
	}
	close(s.free)
	wait(t, m, first.ID)
	wait(t, m, other.ID)
	wait(t, m, user.ID)
	if after := start("u", "f"); after.ID == first.ID {
		t.Fatal("a finished transfer can be asked for again")
	}
}

// A transfer asked to check first copies nothing when something would not fit,
// and says what; asked to split, it sends pieces that join back to the file.
func TestCheckAndSplit(t *testing.T) {
	m, c, _ := setup()
	m.Limits = func(context.Context, string) (Limits, error) {
		return Limits{MaxFile: 4, Free: 100, FreeKnown: true}, nil
	}
	put(t, c["a"], "d/big.bin", "0123456789")
	put(t, c["a"], "d/small", "ab")
	run := func(r Request) Status {
		t.Helper()
		r.SrcConn, r.DstConn, r.Items = "a", "b", []Item{{Path: "d", Dir: true}}
		st, err := m.Start(context.Background(), r, "u")
		if err != nil {
			t.Fatal(err)
		}
		return wait(t, m, st.ID)
	}
	st := run(Request{Check: true})
	if st.State != Held || st.ProblemCount != 1 || st.Problems[0].Kind != "file_too_big" || st.Problems[0].Path != "d/big.bin" || st.FilesDone != 0 {
		t.Fatalf("held = %+v", st)
	}
	if _, err := c["b"].Stat(context.Background(), "d/small"); err == nil {
		t.Fatal("a held transfer copied a file")
	}
	st = run(Request{}) // without the large one
	if st.State != Partial || st.FilesDone != 1 {
		t.Fatalf("skip = %+v", st)
	}
	joined := func(name string) (s string) {
		for i := 1; i <= 3; i++ {
			s += read(t, c["b"], PartName(name, i))
		}
		return s
	}
	st = run(Request{Split: true})
	if st.State != Done || st.FilesDone+st.Skipped != 4 || joined("d/big.bin") != "0123456789" {
		t.Fatalf("split = %+v", st)
	}
	// The same size is not the same file: pieces of another transfer are never
	// taken for this one's.
	put(t, c["a"], "d/big.bin", "abcdefghij")
	if st = run(Request{Split: true}); st.State != Done || joined("d/big (2).bin") != "abcdefghij" || joined("d/big.bin") != "0123456789" {
		t.Fatalf("second set = %+v", st)
	}
	if st = run(Request{Split: true, Conflict: "skip"}); st.State != Done || joined("d/big.bin") != "0123456789" || st.Skipped != 4 {
		t.Fatalf("skip = %+v", st)
	}
	if _, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "d", Dir: true}}, Move: true, Split: true}, "u"); err == nil {
		t.Fatal("a move in pieces must be refused")
	}
}

func TestCheckLimits(t *testing.T) {
	f := []file{{dstKey: "a/b/" + strings.Repeat("ç", 6), display: "x", size: 3}}
	got, n := check(f, Limits{MaxName: 5, MaxPath: 20, MaxDepth: 1, FreeKnown: true, Free: 2})
	var kinds []string
	for _, p := range got {
		kinds = append(kinds, p.Kind)
	}
	if n != 3 || !slices.Equal(kinds, []string{"name_too_long", "too_deep", "no_space"}) {
		t.Fatalf("problems = %v (%d)", kinds, n)
	}
	if _, n := check(f, Limits{MaxName: 6, InBytes: true}); n != 1 {
		t.Fatal("in bytes the name is twice as long")
	}
}
