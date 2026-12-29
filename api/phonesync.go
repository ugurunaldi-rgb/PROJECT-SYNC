package api

import (
	"context"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// syncKey says where a file of a phone's sync goes. An upload is normally never
// written over another file; a sync writes over the file it sent itself (was =
// the size it sent, -1 = never). Where the destination has another version of
// its own, the newer one keeps the name and the older one is put beside it,
// marked "çakışma" (clash). same: it is there already, nothing to send.
func syncKey(ctx context.Context, dst provider.Provider, key string, size, was int64, changed time.Time) (put string, same bool, err error) {
	there, err := dst.Stat(ctx, key)
	switch {
	case errors.Is(err, provider.ErrNotFound):
		return key, false, nil
	case err != nil:
		return "", false, err
	case was >= 0 && there.Size == was:
		return key, false, nil
	case there.Size == size: // most likely the same file: not sent twice
		return key, true, nil
	}
	ext := path.Ext(path.Base(key))
	if ext == path.Base(key) {
		ext = ""
	}
	beside := strings.TrimSuffix(key, ext) + " (çakışma " + time.Now().UTC().Format("2006-01-02 150405") + ")" + ext
	if there.ModTime.After(changed) {
		return beside, false, nil
	}
	rc, o, err := dst.Get(ctx, key, nil)
	if err != nil {
		return "", false, err
	}
	defer rc.Close()
	if _, err := dst.Put(ctx, beside, rc, provider.PutMeta{Size: o.Size}); err != nil {
		return "", false, err
	}
	return key, false, nil
}
