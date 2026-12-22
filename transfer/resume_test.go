package transfer

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// memStore is a Store shared by the "processes" of a test.
type memStore struct {
	mu   sync.Mutex
	rows map[string]*memRow
}

type memRow struct {
	s      Saved
	runner string
	beat   time.Time
}

func newStore() *memStore { return &memStore{rows: map[string]*memRow{}} }

func (s *memStore) Create(_ context.Context, runner string, st Status) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[st.ID] = &memRow{s: Saved{Status: st, Names: map[string]Name{}}, runner: runner, beat: time.Now()}
	return nil
}

func (s *memStore) Save(_ context.Context, runner string, st Status, copied int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rows[st.ID]
	if r == nil || r.runner != runner {
		return false, nil
	}
	r.s.Status, r.s.Copied, r.beat = st, copied, time.Now()
	return true, nil
}

func (s *memStore) SetName(_ context.Context, id, want string, n Name) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[id].s.Names[want] = n
	return nil
}

func (s *memStore) Release(_ context.Context, runner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.runner == runner && r.s.Status.Finished == nil {
			r.beat = time.Time{}
		}
	}
	return nil
}

func (s *memStore) Claim(_ context.Context, runner string, stale time.Duration) (out []Saved, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.s.Status.Finished == nil && time.Since(r.beat) > stale {
			if !r.beat.IsZero() {
				r.s.Crashes++
			}
			r.runner, r.beat = runner, time.Now()
			c := r.s
			c.Names = map[string]Name{}
			for k, v := range r.s.Names {
				c.Names[k] = v
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *memStore) Recent(context.Context, int) (out []Status, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.s.Status.Finished != nil {
			out = append(out, r.s.Status)
		}
	}
	return out, nil
}

// gate lets n uploads through and holds the others until their ctx ends.
type gate struct {
	provider.Provider
	mu   sync.Mutex
	n    int
	held chan string
	puts []string
}

func (g *gate) Put(ctx context.Context, key string, r io.Reader, meta provider.PutMeta) (provider.Object, error) {
	g.mu.Lock()
	g.n--
	hold := g.n < 0
	if !hold {
		g.puts = append(g.puts, key)
	}
	g.mu.Unlock()
	if hold {
		g.held <- key
		<-ctx.Done()
		return provider.Object{}, ctx.Err()
	}
	return g.Provider.Put(ctx, key, r, meta)
}

// noSize hides sizes, like Google Docs do.
type noSize struct{ provider.Provider }

func (p noSize) Stat(ctx context.Context, k string) (provider.Object, error) {
	o, err := p.Provider.Stat(ctx, k)
	o.Size = -1
	return o, err
}

func (p noSize) Get(ctx context.Context, k string, r *provider.Range) (io.ReadCloser, provider.Object, error) {
	rc, o, err := p.Provider.Get(ctx, k, r)
	o.Size = -1
	return rc, o, err
}

// process is one server process: a Manager with its Keeper.
func process(t *testing.T, store Store, c map[string]provider.Provider, metered *[2]int64) (m *Manager, stop func()) {
	m, own, _ := setup()
	for k := range own {
		own[k] = c[k]
	}
	m.Store, m.Workers, m.speed = store, 1, 100
	m.Meter = func(_ context.Context, b, f int64) error { metered[0] += b; metered[1] += f; return nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.Keeper(ctx) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return m, stop
}

// waitFor is wait for a transfer that another process started.
func waitFor(t *testing.T, m *Manager, id string) Status {
	t.Helper()
	for range 400 {
		if _, ok := m.Get(id); ok {
			return wait(t, m, id)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("transfer was not resumed")
	return Status{}
}

// A restart in the middle of a transfer: the next process finishes it, copies
// nothing twice (renamed files and files without a size included) and meters
// the volume once.
func TestResumeAfterRestart(t *testing.T) {
	_, c, _ := setup()
	put(t, c["a"], "D/1.txt", "one")
	put(t, c["a"], "D/2.txt", "two2")
	put(t, c["a"], "D/3.txt", "three")
	put(t, c["a"], "D/4.txt", "four44")
	put(t, c["b"], "D/1.txt", "other content")
	put(t, c["b"], "D/4.txt", "another content")

	g := &gate{Provider: c["b"], n: 2, held: make(chan string, 9)}
	c["b"] = g
	store, metered := newStore(), &[2]int64{}

	m1, stop := process(t, store, c, metered)
	st, err := m1.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", Org: 7,
		Items: []Item{{Path: "D", Dir: true}}}, "u")
	if err != nil {
		t.Fatal(err)
	}
	if k := <-g.held; k != "D/3.txt" {
		t.Fatalf("held %s", k)
	}
	stop()
	if got, _ := m1.Get(st.ID); got.Finished != nil || metered[0] != 0 {
		t.Fatalf("a restart ended the transfer: %+v, metered %v", got, metered)
	}
	if _, err := m1.Start(context.Background(), st.Request, "u"); err != ErrStopping {
		t.Fatalf("start while stopping: %v", err)
	}

	g.mu.Lock()
	g.n = 100
	g.mu.Unlock()
	m2, stop2 := process(t, store, c, metered)
	end := waitFor(t, m2, st.ID)
	stop2()
	if end.State != Done || end.Files != 4 || end.FilesDone != 4 || end.Skipped != 0 || end.BytesDone != 18 || end.By != "u" || end.Request.Org != 7 {
		t.Fatalf("status = %+v", end)
	}
	if want := "D/1 (2).txt D/2.txt D/3.txt D/4 (2).txt"; strings.Join(g.puts, " ") != want {
		t.Fatalf("uploads = %v, want %s", g.puts, want)
	}
	if metered[0] != 18 || metered[1] != 4 {
		t.Fatalf("metered = %v", metered)
	}
	if store.rows[st.ID].s.Status.State != Done || store.rows[st.ID].s.Crashes != 0 {
		t.Fatalf("stored = %+v", store.rows[st.ID].s)
	}
}

// Files without a known size are recognized by the stored name.
func TestResumeUnknownSize(t *testing.T) {
	_, c, _ := setup()
	put(t, c["a"], "D/1", "one")
	put(t, c["a"], "D/2", "two")
	c["a"] = unsized{c["a"]}
	g := &gate{Provider: c["b"], n: 1, held: make(chan string, 9)}
	c["b"] = g
	store, metered := newStore(), &[2]int64{}
	m1, stop := process(t, store, c, metered)
	st, err := m1.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "D", Dir: true}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	<-g.held
	stop()
	g.mu.Lock()
	g.n = 100
	g.mu.Unlock()
	m2, stop2 := process(t, store, c, metered)
	end := waitFor(t, m2, st.ID)
	stop2()
	if end.State != Done || end.FilesDone != 2 || strings.Join(g.puts, " ") != "D/1 D/2" || metered[0] != 6 {
		t.Fatalf("status = %+v, uploads %v, metered %v", end, g.puts, metered)
	}
}

// unsized also hides sizes in listings.
type unsized struct{ provider.Provider }

func (p unsized) List(ctx context.Context, prefix, tok string) (provider.Page, error) {
	pg, err := p.Provider.List(ctx, prefix, tok)
	for i := range pg.Objects {
		pg.Objects[i].Size = -1
	}
	return pg, err
}

func (p unsized) Get(ctx context.Context, k string, r *provider.Range) (io.ReadCloser, provider.Object, error) {
	return noSize{p.Provider}.Get(ctx, k, r)
}

// A process that hangs (or lost the database) and one that took its transfer
// over: the first one lets go and meters nothing.
func TestLostTransferStops(t *testing.T) {
	_, c, _ := setup()
	put(t, c["a"], "x", "xx")
	g := &gate{Provider: c["b"], held: make(chan string, 9)}
	c["b"] = g
	store, metered := newStore(), &[2]int64{}
	m, _ := process(t, store, c, metered)
	st, err := m.Start(context.Background(), Request{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "x"}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	<-g.held
	store.mu.Lock()
	store.rows[st.ID].runner, store.rows[st.ID].beat = "someone else", time.Now().Add(time.Hour)
	store.mu.Unlock()
	for range 400 {
		if _, ok := m.Get(st.ID); !ok {
			store.mu.Lock()
			defer store.mu.Unlock()
			if store.rows[st.ID].s.Status.Finished != nil || metered[0] != 0 {
				t.Fatal("a lost transfer was ended")
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("a lost transfer went on")
}

// The user's cancel is final, and a transfer that keeps killing the process
// is given up.
func TestCancelAndCrashLoop(t *testing.T) {
	_, c, _ := setup()
	put(t, c["a"], "x", "xx")
	g := &gate{Provider: c["b"], held: make(chan string, 9)}
	c["b"] = g
	store, metered := newStore(), &[2]int64{}
	m, stop := process(t, store, c, metered)
	r := Request{SrcConn: "a", DstConn: "b", Items: []Item{{Path: "x"}}}
	st, err := m.Start(context.Background(), r, "")
	if err != nil {
		t.Fatal(err)
	}
	<-g.held
	m.Cancel(st.ID)
	if end := wait(t, m, st.ID); end.State != Canceled {
		t.Fatalf("canceled: %+v", end)
	}
	stop()

	old := Status{ID: "crashy", Request: r, State: Copying, Started: time.Now()}
	_ = store.Create(context.Background(), "dead", old)
	store.rows["crashy"].beat, store.rows["crashy"].s.Crashes = time.Now().Add(-time.Hour), maxCrashes
	m2, stop2 := process(t, store, c, metered)
	end := waitFor(t, m2, "crashy")
	stop2()
	if end.State != Failed || len(end.Errors) != 1 || !strings.Contains(end.Errors[0], "server stopped") {
		t.Fatalf("crash loop: %+v", end)
	}
	if got, ok := m2.Get(st.ID); !ok || got.State != Canceled {
		t.Fatalf("history after a restart: %+v %v", got, ok)
	}
}
