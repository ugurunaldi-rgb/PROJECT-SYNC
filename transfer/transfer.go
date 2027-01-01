// Package transfer runs one-shot copies started from the panel's file
// browser: files and folders dragged from one connection onto a folder of
// another. Content streams from source to destination (ADR-0002: no staging
// copies); the moved volume is metered. With a Store, transfers survive a
// restart of the process (resume.go).
package transfer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/internal/readahead"
	"github.com/ugurunaldi-rgb/project-sync/internal/slots"
	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// Opener opens connection conn at browser path p, returning the adapter and
// the path inside it (connections.Manager.OpenAt).
type Opener func(ctx context.Context, conn, p string) (provider.Provider, string, error)

// Item is one dragged file or folder (a browser path of the source connection).
type Item struct {
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
}

type Request struct {
	SrcConn string `json:"source_connection"`
	Items   []Item `json:"items"`
	DstConn string `json:"destination_connection"`
	DstPath string `json:"destination_path"` // folder to drop into
	Lang    string `json:"lang,omitempty"`   // of the mail sent at the end: en (default), tr, es, it, de
	Org     int64  `json:"-"`                // tenant that started it (set by the API)
	// Move removes each original once its copy is seen at the destination.
	Move bool `json:"move,omitempty"`
	// Conflict: what to do with a name that is taken: "" keeps both unless the
	// file there has the same size (then it counts as already there), "both"
	// always keeps both, "skip" or "overwrite".
	Conflict string `json:"conflict,omitempty"`
	// Each answers single files instead: their path as Clashes names it to
	// "skip", "overwrite" or "both".
	Each map[string]string `json:"each,omitempty"`
	Mail *bool             `json:"mail,omitempty"` // mail at the end; nil = as before (yes)
	// Check holds the transfer, copying nothing, if the destination would not
	// take all of it (state Held, Status.Problems).
	Check bool `json:"check,omitempty"`
	// Split sends files larger than the destination accepts in pieces.
	Split bool `json:"split,omitempty"`
	// HideSpace: the person may not learn how full the destination account is
	// (set by the API).
	HideSpace bool `json:"hide_space,omitempty"`
}

// States of a transfer.
const (
	Listing  = "listing"
	Copying  = "copying"
	Done     = "done"
	Partial  = "partial" // finished, some files failed
	Failed   = "failed"
	Canceled = "canceled"
)

// Status is a transfer's progress as the panel shows it.
type Status struct {
	ID        string  `json:"id"`
	Request   Request `json:"request"`
	By        string  `json:"by,omitempty"`
	State     string  `json:"state"`
	Files     int64   `json:"files"`
	FilesDone int64   `json:"files_done"`
	Skipped   int64   `json:"skipped"` // already identical at the destination
	Bytes     int64   `json:"bytes"`   // known total (-1 sizes excluded)
	BytesDone int64   `json:"bytes_done"`
	Current   string  `json:"current,omitempty"`
	// Names are the files that were copied, the first maxNames of them.
	Names  []string `json:"names,omitempty"`
	Errors []string `json:"errors,omitempty"`
	// Problems are the first of ProblemCount things the destination would not take.
	Problems     []Problem  `json:"problems,omitempty"`
	ProblemCount int        `json:"problem_count,omitempty"`
	Started      time.Time  `json:"started"`
	Finished     *time.Time `json:"finished,omitempty"`
}

// maxNames caps the file names kept of one transfer (the count is always right).
const maxNames = 200

// Manager runs transfers in this process and remembers the latest ones.
type Manager struct {
	Open    Opener
	Workers int          // parallel files per transfer (default 16, at most bigFiles big ones)
	Keep    int          // finished transfers remembered (default 50)
	Slots   *slots.Slots // files copied at one time by all transfers together; nil = no limit
	// Limits tells what connection conn accepts; may be nil.
	Limits func(ctx context.Context, conn string) (Limits, error)
	// Meter records what a finished transfer moved (billing); may be nil.
	Meter func(ctx context.Context, bytes, files int64) error
	Logf  func(format string, args ...any)
	// Left returns how many bytes ctx's tenant may still move, and the error
	// to report when a file does not fit; limited is false without a limit.
	// nil = no limits. Running transfers are not in Left yet: the Manager
	// subtracts them.
	Left func(ctx context.Context) (left int64, limited bool, over error, err error)
	// MaxRunning caps a tenant's transfers at one time (0 = no cap); may be nil.
	MaxRunning func(org int64) int
	// Finished is called when a transfer ends (live updates); may be nil.
	Finished func(st Status)
	// Store keeps transfers across restarts (run Keeper too); nil = they end
	// with the process. Scope gives a resumed transfer its tenant's context.
	Store Store
	Scope func(ctx context.Context, org int64) context.Context

	mu       sync.Mutex
	jobs     []*job
	stopping bool

	cool sync.Map // connection -> time.Time it asked to be left alone until

	wg     sync.WaitGroup // running transfers
	idOnce sync.Once
	id     string // names this process in the Store
	speed  int    // tests: divides the waiting times

	claimMu sync.Mutex // one claim at a time, so files cannot share the same rest
}

type job struct {
	mu     sync.Mutex
	st     Status
	bytes  atomic.Int64
	claim  atomic.Int64 // bytes of files copied or being copied (fair use)
	cancel context.CancelFunc

	copied   atomic.Int64    // bytes of the files that are complete
	before   atomic.Int64    // files done before an interruption, not seen again yet
	names    map[string]Name // guarded by mu
	resumed  bool
	begun    bool         // copying had begun before the restart
	cut      atomic.Int64 // bytes of a piece, when files are sent in pieces
	stored   atomic.Bool  // the Store has it
	canceled atomic.Bool  // by the user
	lost     atomic.Bool  // taken over by another process, or deleted
	saveMu   sync.Mutex
	saved    bool // nothing left to save (guarded by saveMu)
}

func (j *job) snapshot() Status {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.st
	s.BytesDone = j.bytes.Load()
	s.Errors = append([]string(nil), j.st.Errors...)
	return s
}

func (j *job) update(f func(*Status)) {
	j.mu.Lock()
	f(&j.st)
	j.mu.Unlock()
}

const (
	maxErrors = 20
	bigFiles  = 4 // big files that one transfer copies at one time
)

func (j *job) fail(key string, err error) {
	j.update(func(s *Status) {
		if len(s.Errors) < maxErrors {
			s.Errors = append(s.Errors, provider.Plain(key+": "+err.Error()))
		}
	})
}

// ErrBadRequest marks requests the caller must fix.
var ErrBadRequest = errors.New("bad transfer request")

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadRequest, fmt.Sprintf(format, a...))
}

// ErrBusy: the tenant already runs as many transfers as allowed.
var ErrBusy = errors.New("too many transfers at once")

func validate(r Request) error {
	switch {
	case r.SrcConn == "" || r.DstConn == "":
		return bad("source and destination connections are required")
	case len(r.Items) == 0:
		return bad("nothing to transfer")
	case len(r.Items) > 1000:
		return bad("at most 1000 items per transfer")
	}
	if r.Move && r.Split {
		return bad("a move cannot be sent in pieces; copy instead")
	}
	if r.Conflict != "" && r.Conflict != "both" && r.Conflict != "skip" && r.Conflict != "overwrite" {
		return bad("conflict: both, skip, overwrite or nothing")
	}
	for _, v := range r.Each {
		if v != "both" && v != "skip" && v != "overwrite" {
			return bad("each: skip, overwrite or both")
		}
	}
	dst := strings.Trim(r.DstPath, "/")
	names := map[string]bool{} // two items of one name would land on each other
	for _, it := range r.Items {
		p := strings.Trim(it.Path, "/")
		if n := strings.ToLower(path.Base(p)); names[n] {
			return bad("two of the items are named %q; transfer them one at a time", path.Base(p))
		} else {
			names[n] = true
		}
		if p == "" {
			return bad("cannot transfer a whole connection; open it and select items")
		}
		if r.SrcConn == r.DstConn && (path.Dir(p) == dst || path.Dir(p) == "." && dst == "") {
			return bad("%q is already in this folder", p)
		}
		if r.SrcConn == r.DstConn && it.Dir && (dst == p || strings.HasPrefix(dst+"/", p+"/")) {
			return bad("cannot copy folder %q into itself", p)
		}
	}
	return nil
}

// maxClashes is how many taken names are worth asking about one by one.
const maxClashes = 100

// Clashes lists the files of r whose names are taken at the destination.
func (m *Manager) Clashes(ctx context.Context, r Request) ([]string, error) {
	if err := validate(r); err != nil {
		return nil, err
	}
	dst, dstRel, err := m.Open(ctx, r.DstConn, r.DstPath)
	if err != nil {
		return nil, fmt.Errorf("destination: %w", err)
	}
	files, err := m.plan(ctx, &job{st: Status{Request: r}, cancel: func() {}}, dst, dstRel)
	if err != nil {
		return nil, err
	}
	// Folders are listed once each; single files are looked up.
	there := map[string]bool{}
	listed := map[string]bool{}
	for _, it := range r.Items {
		if !it.Dir {
			continue
		}
		top := strings.Trim(path.Join(dstRel, path.Base(strings.Trim(it.Path, "/"))), "/")
		for cursor := ""; ; {
			page, err := dst.List(ctx, top+"/", cursor)
			if isNotFound(err) {
				break
			}
			if err != nil {
				return nil, err
			}
			for _, o := range page.Objects {
				there[o.Path] = true
			}
			if cursor = page.NextCursor; cursor == "" {
				break
			}
		}
		listed[top] = true
	}
	inListed := func(key string) bool {
		for d := path.Dir(key); d != "." && d != "/"; d = path.Dir(d) {
			if listed[d] {
				return true
			}
		}
		return false
	}
	out := []string{}
	for _, f := range files {
		taken := there[f.dstKey]
		if !inListed(f.dstKey) {
			switch _, err := dst.Stat(ctx, f.dstKey); {
			case err == nil:
				taken = true
			case !isNotFound(err):
				return nil, err
			}
		}
		if taken {
			out = append(out, f.display)
		}
		if len(out) == maxClashes {
			break
		}
	}
	return out, nil
}

// NewID returns a fresh transfer id.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Start validates r, opens the destination and starts the copy in the background.
func (m *Manager) Start(ctx context.Context, r Request, by string) (Status, error) {
	if err := validate(r); err != nil {
		return Status{}, err
	}
	dst, dstRel, err := m.Open(ctx, r.DstConn, r.DstPath)
	if err != nil {
		return Status{}, fmt.Errorf("destination: %w", err)
	}
	run, cancel := context.WithCancel(context.WithoutCancel(ctx))
	j := &job{st: Status{ID: NewID(), Request: r, By: by, State: Listing, Started: time.Now().UTC()}, cancel: cancel}
	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		cancel()
		return Status{}, ErrStopping
	}
	if same := m.alreadyRunning(r, by); same != nil {
		st := same.snapshot()
		m.mu.Unlock()
		cancel()
		return st, nil
	}
	if m.MaxRunning != nil {
		if limit := m.MaxRunning(r.Org); limit > 0 && m.running(r.Org) >= limit {
			m.mu.Unlock()
			cancel()
			return Status{}, fmt.Errorf("%w: %d transfers are already running; start this one when one of them ends", ErrBusy, limit)
		}
	}
	m.jobs = append([]*job{j}, m.jobs...)
	m.trim()
	m.wg.Add(1)
	m.mu.Unlock()
	if m.Store != nil {
		if err := m.Store.Create(ctx, m.runner(), j.snapshot()); err != nil {
			cancel()
			m.forget(j)
			m.wg.Done()
			return Status{}, fmt.Errorf("save transfer: %w", err)
		}
		j.stored.Store(true)
	}
	go func() {
		defer m.wg.Done()
		m.run(run, j, dst, dstRel)
	}()
	return j.snapshot(), nil
}

func (m *Manager) forget(j *job) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, o := range m.jobs {
		if o == j {
			m.jobs = append(m.jobs[:i:i], m.jobs[i+1:]...)
			return
		}
	}
}

// alreadyRunning returns by's unfinished transfer that asks for exactly what r
// asks for, or nil: a second tap or a repeated request must not copy twice (the
// second copy would only add " (2)" files). Callers hold m.mu.
func (m *Manager) alreadyRunning(r Request, by string) *job {
	for _, j := range m.jobs {
		st := j.snapshot()
		o := st.Request
		if st.Finished == nil && !j.canceled.Load() && st.By == by && o.Org == r.Org && o.SrcConn == r.SrcConn && o.DstConn == r.DstConn &&
			strings.Trim(o.DstPath, "/") == strings.Trim(r.DstPath, "/") && o.Move == r.Move && o.Conflict == r.Conflict &&
			o.Split == r.Split && slices.Equal(o.Items, r.Items) && maps.Equal(o.Each, r.Each) {
			return j
		}
	}
	return nil
}

// running counts org's unfinished transfers. Callers hold m.mu.
func (m *Manager) running(org int64) int {
	n := 0
	for _, j := range m.jobs {
		if st := j.snapshot(); st.Finished == nil && st.Request.Org == org {
			n++
		}
	}
	return n
}

// errLimit ends a transfer that would pass the tenant's limit.
type errLimit struct{ error }

func (e errLimit) Unwrap() error { return e.error }

// take reserves size bytes (negative = unknown) of the tenant's rest for j.
func (m *Manager) take(ctx context.Context, j *job, size int64) error {
	if m.Left == nil {
		return nil
	}
	m.claimMu.Lock()
	defer m.claimMu.Unlock()
	left, limited, over, err := m.Left(ctx)
	if err != nil || !limited {
		return err
	}
	org := j.st.Request.Org
	m.mu.Lock()
	for _, o := range m.jobs {
		if st := o.snapshot(); st.Finished == nil && st.Request.Org == org {
			left -= o.claim.Load()
		}
	}
	m.mu.Unlock()
	if left <= 0 || size > left {
		return errLimit{over}
	}
	j.claim.Add(max(size, 0))
	return nil
}

func (m *Manager) keep() int {
	if m.Keep > 0 {
		return m.Keep
	}
	return 50
}

// trim forgets the oldest finished transfers beyond Keep. Callers hold m.mu.
func (m *Manager) trim() {
	keep := m.keep()
	if len(m.jobs) <= keep {
		return
	}
	out := m.jobs[:0]
	for i, j := range m.jobs {
		if i < keep || j.snapshot().Finished == nil {
			out = append(out, j)
		}
	}
	m.jobs = out
}

// List returns the remembered transfers, newest first.
func (m *Manager) List() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j.snapshot())
	}
	return out
}

// Get returns one transfer.
func (m *Manager) Get(id string) (Status, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.st.ID == id {
			return j.snapshot(), true
		}
	}
	return Status{}, false
}

// Cancel stops a running transfer; files already copied stay.
func (m *Manager) Cancel(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.st.ID == id {
			j.canceled.Store(true)
			j.cancel()
			return true
		}
	}
	return false
}

// file is one object to copy.
type file struct {
	src     provider.Provider
	srcKey  string
	id      string // the source's own, where two files can have one path
	dstKey  string
	size    int64
	display string
	part    *partOf // nil = the whole file
}

// run copies j's files. dst is nil for a resumed transfer: it is opened here.
func (m *Manager) run(ctx context.Context, j *job, dst provider.Provider, dstRel string) {
	files, dst, err := m.prepare(ctx, j, dst, dstRel)
	held := false
	if err == nil {
		files, held, err = m.fit(ctx, j, dst, files)
	}
	if err == nil && !held {
		j.update(func(s *Status) { s.State = Copying })
		m.copyAll(ctx, j, dst, files)
	}
	m.finish(ctx, j, err)
}

// fit holds the transfer (when asked to check first), cuts large files into
// pieces (when asked to) or leaves out the ones that cannot be taken.
func (m *Manager) fit(ctx context.Context, j *job, dst provider.Provider, files []file) ([]file, bool, error) {
	r := j.st.Request
	if m.Limits == nil {
		return files, false, nil
	}
	l, err := m.Limits(ctx, r.DstConn)
	if err != nil { // the copy itself will say what is wrong
		m.logErr("limits", err)
		return files, false, nil
	}
	if r.HideSpace {
		l.FreeKnown = false
	}
	if r.Check && !j.begun {
		if problems, n := check(files, l); n > 0 {
			j.update(func(s *Status) { s.State, s.Problems, s.ProblemCount = Held, problems, n })
			return nil, true, nil
		}
	}
	// Pieces are cut to what every account there takes.
	if cut := l.PieceSize(); r.Split && cut > 0 {
		j.cut.Store(cut)
		if files, err = m.split(ctx, j, dst, files, cut); err != nil {
			return nil, false, err
		}
		j.update(func(s *Status) { s.Files = int64(len(files)) })
		return files, false, nil
	}
	if l.MaxFile <= 0 {
		return files, false, nil
	}
	// Not worth sending: the cloud would refuse it at the end.
	return slices.DeleteFunc(files, func(f file) bool {
		if f.size <= l.MaxFile {
			return false
		}
		j.fail(f.display, TooLarge(l.MaxFile))
		return true
	}), false, nil
}

// prepare lists what to copy. A resumed transfer often starts while the
// server (and its network) is starting too, so it gets a few tries.
func (m *Manager) prepare(ctx context.Context, j *job, dst provider.Provider, dstRel string) (files []file, _ provider.Provider, err error) {
	for a := 1; ; a++ {
		if dst == nil {
			r := j.st.Request
			if dst, dstRel, err = m.Open(ctx, r.DstConn, r.DstPath); err != nil {
				dst, err = nil, fmt.Errorf("destination: %w", err)
			}
		}
		if err == nil {
			files, err = m.plan(ctx, j, dst, dstRel)
		}
		if err == nil || !j.resumed || a == 4 {
			return files, dst, err
		}
		select {
		case <-time.After(m.every(time.Duration(a) * 5 * time.Second)):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

// finish ends j, or leaves it to be resumed when the process is stopping.
func (m *Manager) finish(ctx context.Context, j *job, err error) {
	defer j.cancel()
	if m.interrupted(ctx, j) {
		if j.lost.Load() {
			m.forget(j)
		}
		return
	}
	j.update(func(s *Status) { // a file done before an interruption may have been copied again
		s.FilesDone = max(min(s.FilesDone, s.Files-s.Skipped), 0)
	})
	st := j.snapshot()
	state := Done
	switch {
	case ctx.Err() != nil:
		state = Canceled
	case err != nil:
		state = Failed
		j.fail("", err)
	case st.State == Held:
		state = Held
	case len(st.Errors) > 0 || st.FilesDone+st.Skipped < st.Files:
		state = Partial
	}
	moved := j.bytes.Load()
	if m.Meter != nil && moved > 0 {
		if merr := m.Meter(context.WithoutCancel(ctx), moved, st.FilesDone); merr != nil && m.Logf != nil {
			m.Logf("transfer %s: record usage: %v", st.ID, merr)
		}
	}
	now := time.Now().UTC()
	j.update(func(s *Status) { s.State, s.Finished, s.Current = state, &now, "" })
	if m.Logf != nil {
		m.Logf("transfer %s %s: %d/%d files, %d bytes", st.ID, state, st.FilesDone, st.Files, moved)
	}
	if m.Store != nil { // if this fails, Keeper tries again
		m.logErr("save result", m.save(context.WithoutCancel(ctx), j))
	}
	if m.Finished != nil {
		m.Finished(j.snapshot())
	}
}

// plan lists every dragged item into files with their destination keys.
func (m *Manager) plan(ctx context.Context, j *job, dst provider.Provider, dstRel string) ([]file, error) {
	r := j.st.Request
	var files []file
	for _, it := range r.Items {
		src, rel, err := m.Open(ctx, r.SrcConn, it.Path)
		if err != nil {
			return nil, fmt.Errorf("source %s: %w", it.Path, err)
		}
		// Google documents are copied as what they export to. A move leaves the
		// originals (size unknown, see removeOriginal).
		if e, ok := src.(interface{ ExportNative() }); ok {
			e.ExportNative()
		}
		name := path.Base(strings.Trim(it.Path, "/"))
		target := strings.Trim(path.Join(dstRel, name), "/")
		if !it.Dir {
			o, err := src.Stat(ctx, rel)
			if r.Move && errors.Is(err, provider.ErrNotFound) {
				continue // moved before the transfer was interrupted
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", it.Path, err)
			}
			files = append(files, file{src: src, srcKey: rel, dstKey: target, size: o.Size, display: it.Path})
			continue
		}
		prefix := ""
		if rel != "" {
			prefix = rel + "/"
		}
		objs, err := provider.ListAll(ctx, src, prefix)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", it.Path, err)
		}
		for _, o := range objs {
			sub := strings.TrimPrefix(o.Path, prefix)
			if o.IsDir || sub == "" || strings.HasPrefix(sub, ".cloudsync/") {
				continue
			}
			files = append(files, file{src: src, srcKey: o.Path, id: o.ID, dstKey: target + "/" + sub, size: o.Size,
				display: strings.Trim(it.Path, "/") + "/" + sub})
		}
	}
	files = taken(dst, files)
	sort.Slice(files, func(a, b int) bool { return files[a].display < files[b].display })
	files = m.apart(j, files)
	var total int64
	for _, f := range files {
		if f.size > 0 {
			total += f.size
		}
	}
	j.update(func(s *Status) { s.Files, s.Bytes = int64(len(files)), total })
	return files, nil
}

// apart gives each of two files that would land on one name a name of its own,
// "name (2).ext". Google Drive holds such twins, and many clouds take no notice
// of capitals.
func (m *Manager) apart(j *job, files []file) []file {
	sort.SliceStable(files, func(a, b int) bool {
		return files[a].display < files[b].display || files[a].display == files[b].display && files[a].id < files[b].id
	})
	same := map[string]int{} // how many are read by one path
	for _, f := range files {
		same[f.srcKey]++
	}
	used := map[string]bool{}
	out := files[:0]
	for _, f := range files {
		if same[f.srcKey] > 1 { // by path both would read the same one
			by, ok := f.src.(interface{ ByID(path, id string) string })
			if !ok || f.id == "" {
				if !used[strings.ToLower(f.dstKey)] {
					used[strings.ToLower(f.dstKey)] = true
					out = append(out, f)
				} else {
					j.fail(f.display, errors.New("two files have the same name in the source folder, so one was not copied; rename one and copy again"))
				}
				continue
			}
			f.srcKey = by.ByID(f.srcKey, f.id)
		}
		key, shown := f.dstKey, f.display
		for n := 2; used[strings.ToLower(f.dstKey)]; n++ {
			f.dstKey, f.display = numbered(key, n), numbered(shown, n)
		}
		used[strings.ToLower(f.dstKey)] = true
		out = append(out, f)
	}
	return out
}

// takeBefore reports whether a file found at the destination is one that this
// transfer copied before it was interrupted (already counted in FilesDone).
func (j *job) takeBefore() bool {
	for {
		n := j.before.Load()
		if n <= 0 {
			return false
		}
		if j.before.CompareAndSwap(n, n-1) {
			return true
		}
	}
}

func (m *Manager) copyAll(ctx context.Context, j *job, dst provider.Provider, files []file) {
	workers := m.Workers
	if workers <= 0 {
		workers = 16
	}
	ch := make(chan file)
	share := m.Slots.PerRun(bigFiles)
	full, stop := context.WithCancel(ctx) // ends when the limit is reached
	defer stop()
	var once sync.Once
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range ch {
				j.update(func(s *Status) { s.Current = f.display })
				skipped, err := m.copyFile(ctx, j, dst, f, share)
				var over errLimit
				switch {
				case errors.As(err, &over): // one message, not one per file
					once.Do(func() { j.fail(f.display, over.error) })
					stop()
				case err != nil && ctx.Err() == nil:
					j.fail(f.display, err)
				case err != nil:
				case skipped && j.takeBefore():
				case skipped:
					j.update(func(s *Status) { s.Skipped++ })
				default:
					j.update(func(s *Status) {
						s.FilesDone++
						if len(s.Names) < maxNames {
							s.Names = append(s.Names, f.display)
						}
					})
				}
			}
		}()
	}
	for _, f := range files {
		select {
		case ch <- f:
		case <-full.Done():
		}
		if full.Err() != nil {
			break
		}
	}
	close(ch)
	wg.Wait()
}

// counter adds what is read to the transfer's byte progress.
type counter struct {
	r io.Reader
	n *atomic.Int64
	c int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	c.c += int64(n)
	return n, err
}

// copyFile streams one file. An identical file (same size) at the target is
// skipped; a different one is kept and the copy gets a " (2)" style name.
func (m *Manager) copyFile(ctx context.Context, j *job, dst provider.Provider, f file, s *slots.Slots) (skipped bool, err error) {
	var key string
	var same bool
	var before provider.Object // the original as it is before the copy
	conflict := j.st.Request.Conflict
	if v, ok := j.st.Request.Each[f.display]; ok {
		conflict = v
	}
	if f.part != nil {
		before = f.part.whole
	} else if j.st.Request.Move || conflict == "overwrite" {
		if before, err = f.src.Stat(ctx, f.srcKey); err != nil {
			return false, err
		}
	}
	if f.part != nil {
		if f.part.there {
			return true, nil
		}
		conflict = ""
	}
	asked := patient{m, j.st.Request.DstConn, dst}
	switch conflict {
	case "overwrite":
		key = f.dstKey
		there, serr := asked.Stat(ctx, key)
		if serr != nil && !isNotFound(serr) {
			return false, serr
		}
		if serr == nil && f.part == nil && sameFile(before, there) {
			return true, nil // one account connected twice: nothing to do, and nothing to remove
		}
	case "skip":
		if _, serr := asked.Stat(ctx, f.dstKey); serr == nil {
			return true, nil
		} else if !isNotFound(serr) {
			return false, serr
		}
		key = f.dstKey
	default:
		if f.part != nil { // split chose the names: they belong together
			key = f.dstKey
			break
		}
		if key, same, err = m.keyFor(ctx, j, asked, f, conflict == "both"); err != nil || same {
			return same, err
		}
	}
	if err := m.take(ctx, j, f.size); err != nil {
		return false, err
	}
	var moved int64
	defer func() { // what was reserved becomes what was moved
		if err != nil {
			moved = 0
		}
		j.claim.Add(moved - max(f.size, 0))
	}()
	attempts := tries
	cloud := j.st.Request.DstConn
	for a := 1; ; a++ {
		if serr := m.waitFor(ctx, cloud); serr != nil {
			return false, serr
		}
		release, serr := s.Acquire(ctx, f.size) // not held while waiting for a retry
		if serr != nil {
			return false, serr
		}
		var rc io.ReadCloser
		var o provider.Object
		if f.part != nil {
			rc, o, err = f.src.Get(ctx, f.srcKey, &provider.Range{Offset: f.part.offset, Length: f.size})
			if err == nil {
				rc = readahead.Resume(ctx, f.src, f.srcKey, o.ETag, rc, f.part.offset, f.size)
			}
		} else {
			rc, o, err = readahead.Open(ctx, f.src, f.srcKey)
		}
		fromSource := err != nil // the pause below is then not this cloud's
		if err == nil {
			size := f.size
			if f.part == nil && o.Size >= 0 && o.Size != size {
				size = o.Size
			}
			c := &counter{r: rc, n: &j.bytes}
			var put provider.Object
			put, err = dst.Put(ctx, key, c, provider.PutMeta{Size: size})
			rc.Close()
			if err == nil && f.part != nil { // pieces of two versions would not join
				var now provider.Object
				if now, err = f.src.Stat(ctx, f.srcKey); err == nil && changed(before, now) {
					err = errors.New("the original was changed while it was being copied")
					m.logErr("remove piece", dst.Delete(context.WithoutCancel(ctx), key, ""))
				}
			}
			if err == nil && size >= 0 && put.Size >= 0 && put.Size != size {
				err = fmt.Errorf("size mismatch after upload: %d != %d", put.Size, size)
			}
			if err != nil {
				j.bytes.Add(-c.c) // retried or failed: not moved
			}
			moved = c.c
		}
		release()
		if err == nil {
			j.copied.Add(moved)
			if f.part != nil {
				v := f.part.whole
				ver := fmt.Sprintf("%d/%d/%s/%d", v.Size, v.ModTime.UnixNano(), v.ETag, j.cut.Load())
				m.remember(ctx, j, pieceKey+key+"\x01"+ver, Name{Key: key, Done: true})
			}
			if j.st.Request.Move {
				if err = removeOriginal(ctx, dst, key, f, before); err != nil {
					return false, err
				}
			}
			if f.size < 0 && j.stored.Load() { // its size cannot tell later that it is complete
				m.setName(ctx, j, f.dstKey, Name{Key: key, Done: true})
			}
		}
		var rl *provider.RateLimitedError
		if errors.As(err, &rl) {
			attempts = slowDowns
		}
		if err == nil || a >= attempts || ctx.Err() != nil || !errors.Is(err, provider.ErrRetryable) {
			return false, err
		}
		// longer each time, about three minutes in all before giving up
		wait := min(time.Duration(1<<min(a, 6))*time.Second, time.Minute)
		if rl != nil {
			wait = max(min(wait, time.Minute), rl.RetryAfter)
			if !fromSource {
				m.holdOff(cloud, m.every(wait)) // every transfer into this cloud
			}
		}
		select {
		case <-time.After(m.every(wait)):
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
}

// tries is how often a file is sent before a passing fault (a dropped
// connection, a server's error) is shown to the user.
const tries = 8

// slowDowns is how often one file is tried while its cloud only asks to slow
// down: with waits of up to a minute, about three quarters of an hour.
const slowDowns = 60

// patient asks a cloud what it has, again for as long as it says to slow down:
// Yandex does so for these questions too, not only for uploads.
type patient struct {
	m     *Manager
	cloud string
	p     provider.Provider
}

func (w patient) Stat(ctx context.Context, key string) (o provider.Object, err error) {
	for a := 1; ; a++ {
		if err := w.m.waitFor(ctx, w.cloud); err != nil {
			return o, err
		}
		o, err = w.p.Stat(ctx, key)
		var rl *provider.RateLimitedError
		if !errors.As(err, &rl) || a >= slowDowns {
			return o, err
		}
		w.m.holdOff(w.cloud, w.m.every(max(min(time.Duration(a)*2*time.Second, time.Minute), rl.RetryAfter)))
	}
}

// holdOff keeps all uploads to a cloud back for d.
func (m *Manager) holdOff(cloud string, d time.Duration) {
	until := time.Now().Add(d)
	if old, ok := m.cool.Load(cloud); !ok || old.(time.Time).Before(until) {
		m.cool.Store(cloud, until)
	}
}

// waitFor returns when the cloud may be written to again.
func (m *Manager) waitFor(ctx context.Context, cloud string) error {
	for {
		until, ok := m.cool.Load(cloud)
		if !ok || !time.Now().Before(until.(time.Time)) {
			return nil
		}
		select {
		case <-time.After(time.Until(until.(time.Time))):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// removeOriginal is the second half of a move. The original goes only when the
// copy is at the destination with the same size; files whose size is not known
// (Google Docs, exported as another format) stay.
func removeOriginal(ctx context.Context, dst statter, key string, f file, before provider.Object) error {
	if f.size < 0 {
		return nil
	}
	o, err := dst.Stat(ctx, key)
	if err == nil && o.Size != f.size {
		err = fmt.Errorf("the copy has %d bytes, the original %d", o.Size, f.size)
	}
	if err == nil {
		var now provider.Object
		if now, err = f.src.Stat(ctx, f.srcKey); err == nil && changed(before, now) {
			err = errors.New("it was changed while it was being copied")
		}
		if err == nil {
			err = f.src.Delete(ctx, f.srcKey, now.ETag)
		}
	}
	if err != nil {
		return fmt.Errorf("copied, but the original was not removed: %w", err)
	}
	return nil
}

// changed reports whether a file's content may have changed between two looks.
// A content hash or the time of change says so where there is one; a version
// number (Google Drive) also moves when nothing in the file did.
func changed(a, b provider.Object) bool {
	if a.Size != b.Size || !a.ModTime.Equal(b.ModTime) {
		return true
	}
	for t, h := range a.Hashes {
		if other := b.Hashes[t]; h != "" && other != "" {
			return h != other
		}
	}
	return a.ModTime.IsZero() && a.ETag != b.ETag
}

// sameFile reports whether two looks, through two connections, saw one file.
func sameFile(a, b provider.Object) bool {
	if a.ID != "" && a.ID == b.ID {
		// S3, FTP and their like have only the path as ID, which two clouds
		// share; then size, time and tag must match as well.
		return a.ID != a.Path || a.Size == b.Size && a.ModTime.Equal(b.ModTime) && a.ETag == b.ETag
	}
	return a.ETag != "" && a.ETag == b.ETag && a.Size == b.Size && a.ModTime.Equal(b.ModTime)
}

type statter interface {
	Stat(ctx context.Context, key string) (provider.Object, error)
}

func isNotFound(err error) bool { return errors.Is(err, provider.ErrNotFound) }

// freeKey picks the destination key: f.dstKey if free, "same" if an
// identical-size file is already there (never with keep), else "name (2).ext", "name (3).ext"...
func freeKey(ctx context.Context, dst statter, f file, keep bool) (key string, same bool, err error) {
	dir, base := path.Split(f.dstKey)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 1; n <= 100; n++ {
		key = f.dstKey
		if n > 1 {
			key = fmt.Sprintf("%s%s (%d)%s", dir, stem, n, ext)
		}
		o, err := dst.Stat(ctx, key)
		switch {
		case errors.Is(err, provider.ErrNotFound):
			return key, false, nil
		case err != nil:
			return "", false, err
		case n == 1 && !keep && f.size >= 0 && o.Size == f.size:
			return key, true, nil
		}
	}
	return "", false, errors.New("too many copies with this name at the destination")
}

// FreeKey picks where an upload of size bytes to key goes: key if free,
// same=true if a file of that size is already there, else "name (2).ext"...
func FreeKey(ctx context.Context, dst provider.Provider, key string, size int64) (string, bool, error) {
	return freeKey(ctx, dst, file{dstKey: key, size: size}, false)
}

// taken drops the files whose names dst never accepts (system caches such as
// Thumbs.db): they are not copied, and a move leaves them where they are.
// numbered is "name (n).ext".
func numbered(key string, n int) string {
	ext := path.Ext(key)
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(key, ext), n, ext)
}

func taken(dst provider.Provider, files []file) []file {
	no, ok := dst.(interface{ Refuses(name string) bool })
	if !ok {
		return files
	}
	return slices.DeleteFunc(files, func(f file) bool { return no.Refuses(path.Base(f.dstKey)) })
}
