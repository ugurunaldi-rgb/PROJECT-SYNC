package transfer

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Saved is what a Store keeps of a transfer.
type Saved struct {
	Status  Status
	Copied  int64           // bytes of the files that are complete
	Names   map[string]Name // by wanted destination key
	Crashes int             // how often a process died while running it
}

// Name is the destination key a transfer chose for a file whose copy cannot
// be recognized by its wanted name and size.
type Name struct {
	Key  string
	Done bool
}

// Store keeps transfers outside this process, so that they outlive a restart.
// Request.Org is the tenant they belong to.
type Store interface {
	// Create adds a transfer that runner starts now.
	Create(ctx context.Context, runner string, s Status) error
	// Save records progress and shows that runner is alive. mine is false
	// when the transfer is gone or another runner took it over.
	Save(ctx context.Context, runner string, s Status, copied int64) (mine bool, err error)
	// SetName records the key chosen for the file wanted at key want.
	SetName(ctx context.Context, id, want string, n Name) error
	// Release lets another runner take over runner's unfinished transfers now.
	Release(ctx context.Context, runner string) error
	// Claim gives runner the unfinished transfers that were released or not
	// saved for the time stale (their process died).
	Claim(ctx context.Context, runner string, stale time.Duration) ([]Saved, error)
	// Recent returns the latest n finished transfers, newest first.
	Recent(ctx context.Context, n int) ([]Status, error)
}

const (
	saveEvery  = 3 * time.Second
	staleAfter = 20 * time.Second
	maxCrashes = 5 // a transfer that keeps taking the process down is given up
	storeWait  = 10 * time.Second
)

// ErrStopping: this process is shutting down and starts nothing new.
var ErrStopping = errors.New("the server is restarting; try again in a moment")

// Keeper saves progress to the Store and resumes transfers that were
// interrupted, until ctx ends; then it pauses the running ones for the next
// process. Run it once, for as long as the process serves.
func (m *Manager) Keeper(ctx context.Context) {
	if m.Store == nil {
		<-ctx.Done()
		return
	}
	loaded := false
	tick := time.NewTicker(m.every(saveEvery))
	defer tick.Stop()
	for {
		if !loaded {
			loaded = m.loadRecent(ctx)
		}
		if m.saveAll(ctx) { // first show that our own transfers are alive
			m.claimAll(ctx)
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			m.pause()
			return
		}
	}
}

// every scales the intervals down in tests.
func (m *Manager) every(d time.Duration) time.Duration {
	if m.speed > 1 {
		return d / time.Duration(m.speed)
	}
	return d
}

func (m *Manager) logErr(what string, err error) {
	if err != nil && m.Logf != nil && !errors.Is(err, context.Canceled) {
		m.Logf("transfers: %s: %v", what, err)
	}
}

func (m *Manager) loadRecent(ctx context.Context) bool {
	list, err := m.Store.Recent(ctx, m.keep())
	if err != nil {
		m.logErr("load history", err)
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, st := range list {
		j := &job{st: st, cancel: func() {}, saved: true}
		j.bytes.Store(st.BytesDone)
		m.jobs = append(m.jobs, j)
	}
	m.trim()
	return true
}

// saveAll saves every transfer that has something to save.
func (m *Manager) saveAll(ctx context.Context) (ok bool) {
	m.mu.Lock()
	jobs := append([]*job(nil), m.jobs...)
	m.mu.Unlock()
	ok = true
	for _, j := range jobs {
		if err := m.save(ctx, j); err != nil {
			m.logErr("save progress", err)
			ok = false
		}
	}
	return ok
}

func (m *Manager) save(ctx context.Context, j *job) error {
	j.saveMu.Lock() // an older snapshot must not overwrite the final one
	defer j.saveMu.Unlock()
	if !j.stored.Load() || j.saved {
		return nil
	}
	copied, st := j.copied.Load(), j.snapshot()
	ctx, cancel := context.WithTimeout(ctx, storeWait)
	defer cancel()
	mine, err := m.Store.Save(ctx, m.runner(), st, copied)
	if err != nil {
		return err
	}
	if !mine {
		j.lost.Store(true)
		j.cancel()
	}
	j.saved = !mine || st.Finished != nil
	return nil
}

func (m *Manager) claimAll(ctx context.Context) {
	list, err := m.Store.Claim(ctx, m.runner(), m.every(staleAfter))
	if err != nil {
		m.logErr("resume", err)
		return
	}
	for _, s := range list {
		st := s.Status
		begun := st.State == Copying || st.FilesDone > 0 || s.Copied > 0
		st.State, st.Errors, st.Skipped, st.Current = Listing, nil, 0, ""
		base := context.WithoutCancel(ctx)
		if m.Scope != nil {
			base = m.Scope(base, st.Request.Org)
		}
		run, cancel := context.WithCancel(base)
		j := &job{st: st, cancel: cancel, names: s.Names, resumed: true, begun: begun}
		j.bytes.Store(s.Copied)
		j.copied.Store(s.Copied)
		j.claim.Store(s.Copied)
		j.before.Store(st.FilesDone)
		j.stored.Store(true)
		m.mu.Lock()
		old := m.jobs
		m.jobs = []*job{j}
		for _, o := range old {
			if o.st.ID != st.ID {
				m.jobs = append(m.jobs, o)
			}
		}
		m.mu.Unlock()
		if m.Logf != nil {
			m.Logf("transfer %s resumed: %d/%d files were done", st.ID, st.FilesDone, st.Files)
		}
		m.wg.Add(1)
		if s.Crashes > maxCrashes {
			go func() {
				defer m.wg.Done()
				m.finish(run, j, fmt.Errorf("the server stopped %d times during this transfer", s.Crashes))
			}()
			continue
		}
		go func() {
			defer m.wg.Done()
			m.run(run, j, nil, "")
		}()
	}
}

// pause stops the running transfers without ending them and releases them.
func (m *Manager) pause() {
	m.mu.Lock()
	m.stopping = true
	for _, j := range m.jobs {
		j.cancel()
	}
	m.mu.Unlock()
	idle := make(chan struct{})
	go func() { m.wg.Wait(); close(idle) }()
	select {
	case <-idle:
	case <-time.After(6 * time.Second): // released anyway: this process ends now
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	m.saveAll(ctx)
	m.logErr("release", m.Store.Release(ctx, m.runner()))
}

func (m *Manager) runner() string {
	m.idOnce.Do(func() { m.id = NewID() })
	return m.id
}

// interrupted tells whether j ended because of the process, not the transfer.
func (m *Manager) interrupted(ctx context.Context, j *job) bool {
	if ctx.Err() == nil || j.canceled.Load() {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopping || j.lost.Load()
}

// keyFor picks f's destination key like freeKey, and remembers names that a
// resumed transfer could not recognize as its own.
func (m *Manager) keyFor(ctx context.Context, j *job, dst statter, f file, keep bool) (key string, same bool, err error) {
	j.mu.Lock()
	n, known := j.names[f.dstKey]
	j.mu.Unlock()
	if known { // chosen before the interruption: this name is ours
		o, err := dst.Stat(ctx, n.Key)
		if err == nil {
			return n.Key, n.Done || f.size >= 0 && o.Size == f.size, nil
		}
		if isNotFound(err) {
			err = nil
		}
		return n.Key, false, err
	}
	key, same, err = freeKey(ctx, dst, f, keep)
	if err != nil || same || !j.stored.Load() || key == f.dstKey && f.size >= 0 && !keep {
		return key, same, err
	}
	m.setName(ctx, j, f.dstKey, Name{Key: key})
	return key, false, nil
}

// setName remembers a chosen name. If it cannot be stored the copy goes on:
// at worst a resumed transfer copies this one file again.
func (m *Manager) setName(ctx context.Context, j *job, want string, n Name) {
	m.logErr("save name", m.Store.SetName(ctx, j.st.ID, want, n))
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.names == nil {
		j.names = map[string]Name{}
	}
	j.names[want] = n
}
