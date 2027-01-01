package readahead

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// resumes is how many times in a row a download that gets no further is taken
// up again where it broke off.
const resumes = 8

// slowResumes is how often reopening is tried while the cloud asks to slow down.
const slowResumes = 60

var resumeWait = time.Second

// resume is a download that goes on from where it was cut: a long one is often
// dropped by the cloud or the network before its last byte.
type resume struct {
	ctx        context.Context
	p          provider.Provider
	key, etag  string
	rc         io.ReadCloser
	from, size int64 // the bytes wanted: size of them, starting at from
	done       int64
	tries      int
	at         int64 // done when it last broke off
}

// Resume wraps rc, the size bytes of key starting at from.
func Resume(ctx context.Context, p provider.Provider, key, etag string, rc io.ReadCloser, from, size int64) io.ReadCloser {
	return &resume{ctx: ctx, p: p, key: key, etag: etag, rc: rc, from: from, size: size}
}

func (r *resume) Read(b []byte) (int, error) {
	n, err := r.rc.Read(b)
	r.done += int64(n)
	if err != nil && r.done >= r.size {
		return n, io.EOF // every byte is here, however the connection ended
	}
	if err == nil {
		return n, nil
	}
	if !r.again() {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return n, err
	}
	return n, nil
}

// again opens the rest of the file, if it is still the same file.
func (r *resume) again() bool {
	if r.done > r.at {
		r.tries, r.at = 0, r.done
	}
	var asked time.Duration // what the cloud asked to be left alone for
	for slowed := 0; r.tries < resumes; {
		r.tries++
		select {
		case <-r.ctx.Done():
			return false
		case <-time.After(max(time.Duration(r.tries)*resumeWait, asked)):
		}
		rc, o, err := r.p.Get(r.ctx, r.key, &provider.Range{Offset: r.from + r.done, Length: r.size - r.done})
		var rl *provider.RateLimitedError
		if errors.As(err, &rl) && slowed < slowResumes { // not a failed attempt
			slowed++
			r.tries--
			asked = min(rl.RetryAfter, 5*time.Minute)
			continue
		}
		if err != nil {
			continue
		}
		if r.etag != "" && o.ETag != "" && o.ETag != r.etag {
			rc.Close()
			return false
		}
		r.rc.Close()
		r.rc = rc
		return true
	}
	return false
}

func (r *resume) Close() error { return r.rc.Close() }
