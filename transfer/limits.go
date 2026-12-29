package transfer

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

// Limits is what a destination accepts; 0 = no known limit. Where the numbers
// come from is told beside them (connections/limits.go).
type Limits struct {
	MaxFile     int64 `json:"max_file,omitempty"`
	MaxName     int   `json:"-"`
	MaxPath     int   `json:"-"`
	InBytes     bool  `json:"-"` // names and paths are counted in bytes, not characters
	MaxDepth    int   `json:"-"` // folders inside each other
	FolderItems int   `json:"-"`
	Daily       int64 `json:"-"`                      // bytes a day
	MayMaxFile  int64 `json:"may_max_file,omitempty"` // larger files need a paid plan there
	Free        int64 `json:"free"`
	FreeKnown   bool  `json:"free_known"`
}

// PieceSize is the size files are cut to when sent in pieces; 0 = not needed.
func (l Limits) PieceSize() int64 {
	if l.MayMaxFile > 0 { // what every account there takes, also an unpaid one
		return l.MayMaxFile
	}
	return l.MaxFile
}

// Problem is one thing of a transfer the destination would not take.
type Problem struct {
	// file_too_big, needs_plan, name_too_long, path_too_long, too_deep,
	// folder_full, no_space or daily_limit.
	Kind  string `json:"kind"`
	Path  string `json:"path,omitempty"`
	Size  int64  `json:"size,omitempty"`
	Limit int64  `json:"limit"`
}

// Held is the state of a transfer asked to check first that found problems:
// nothing was copied.
const Held = "held"

// maxProblems is how many are worth naming.
const maxProblems = 20

// check names what of files the destination would not take, and counts all.
func check(files []file, l Limits) (out []Problem, n int) {
	add := func(p Problem) {
		if n++; len(out) < maxProblems {
			out = append(out, p)
		}
	}
	length := func(s string) int {
		if l.InBytes {
			return len(s)
		}
		return utf8.RuneCountInString(s)
	}
	var total int64
	folders := map[string]int{}
	for _, f := range files {
		total += max(f.size, 0)
		folders[path.Dir(f.dstKey)]++
		switch {
		case l.MaxFile > 0 && f.size > l.MaxFile:
			add(Problem{Kind: "file_too_big", Path: f.display, Size: f.size, Limit: l.MaxFile})
		case l.MayMaxFile > 0 && f.size > l.MayMaxFile:
			add(Problem{Kind: "needs_plan", Path: f.display, Size: f.size, Limit: l.MayMaxFile})
		}
		longest := 0
		for _, seg := range strings.Split(f.dstKey, "/") {
			longest = max(longest, length(seg))
		}
		if l.MaxName > 0 && longest > l.MaxName {
			add(Problem{Kind: "name_too_long", Path: f.display, Size: int64(longest), Limit: int64(l.MaxName)})
		}
		if l.MaxPath > 0 && length(f.dstKey) > l.MaxPath {
			add(Problem{Kind: "path_too_long", Path: f.display, Size: int64(length(f.dstKey)), Limit: int64(l.MaxPath)})
		}
		if d := strings.Count(f.dstKey, "/"); l.MaxDepth > 0 && d > l.MaxDepth {
			add(Problem{Kind: "too_deep", Path: f.display, Size: int64(d), Limit: int64(l.MaxDepth)})
		}
	}
	for dir, items := range folders {
		if l.FolderItems > 0 && items > l.FolderItems {
			add(Problem{Kind: "folder_full", Path: dir, Size: int64(items), Limit: int64(l.FolderItems)})
		}
	}
	if l.FreeKnown && total > l.Free {
		add(Problem{Kind: "no_space", Size: total, Limit: max(l.Free, 0)})
	}
	if l.Daily > 0 && total > l.Daily {
		add(Problem{Kind: "daily_limit", Size: total, Limit: l.Daily})
	}
	return out, n
}

// partOf marks a file that is one piece of a larger one.
type partOf struct {
	offset int64
	whole  provider.Object // the original as it was when it was cut
	there  bool            // nothing to send: sent by this transfer before, or to be skipped
}

// PartName is the name of piece n (from 1): "video.mp4.001". 7-Zip opens the
// first one and joins them all, as do "copy /b" and "cat".
func PartName(name string, n int) string { return fmt.Sprintf("%s.%03d", name, n) }

// FreeSet returns key, or "name (2).ext" and so on, such that none of its n
// pieces exists at dst: pieces of two files must never stand under one name.
func FreeSet(ctx context.Context, dst statter, key string, n int) (string, error) {
	dir, base := path.Split(key)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	name := key
	for try := 2; try <= 101; try++ {
		taken, err := anyPiece(ctx, dst, name, n)
		if err != nil || !taken {
			return name, err
		}
		name = fmt.Sprintf("%s%s (%d)%s", dir, stem, try, ext)
	}
	return "", errors.New("too many copies with this name at the destination")
}

func anyPiece(ctx context.Context, dst statter, name string, n int) (bool, error) {
	for i := 1; i <= n; i++ {
		switch _, err := dst.Stat(ctx, PartName(name, i)); {
		case err == nil:
			return true, nil
		case !isNotFound(err):
			return false, err
		}
	}
	return false, nil
}

// Keys under which a transfer remembers its pieces, beside the names keyFor keeps.
const (
	setKey   = "\x01set/"   // the name chosen for a file's pieces
	verKey   = "\x01ver/"   // the original they were cut from
	pieceKey = "\x01piece/" // a piece that is complete
)

func (m *Manager) recall(j *job, key string) Name {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.names[key]
}

func (m *Manager) remember(ctx context.Context, j *job, key string, n Name) {
	if j.stored.Load() {
		m.setName(ctx, j, key, n)
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.names == nil {
		j.names = map[string]Name{}
	}
	j.names[key] = n
}

// split replaces every file larger than size by pieces of at most size bytes.
// Pieces found at the destination are never taken for this file's by their
// size: only the ones this transfer remembers sending, from an original that
// has not changed since. Otherwise the set gets a name nothing has, or with
// "skip" the file is left out.
func (m *Manager) split(ctx context.Context, j *job, dst statter, files []file, size int64) ([]file, error) {
	var out []file
	for _, f := range files {
		if f.size <= size {
			out = append(out, f)
			continue
		}
		whole, err := f.src.Stat(ctx, f.srcKey)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.display, err)
		}
		n := int((whole.Size + size - 1) / size)
		ver := fmt.Sprintf("%d/%d/%s/%d", whole.Size, whole.ModTime.UnixNano(), whole.ETag, size)
		name := m.recall(j, setKey+f.dstKey).Key
		ours := name != "" && m.recall(j, verKey+f.dstKey).Key == ver
		skip := false
		if !ours {
			if j.st.Request.Conflict == "skip" {
				name = f.dstKey
				skip, err = anyPiece(ctx, dst, name, n)
			} else {
				name, err = FreeSet(ctx, dst, f.dstKey, n)
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.display, err)
			}
			if !skip {
				m.remember(ctx, j, setKey+f.dstKey, Name{Key: name})
				m.remember(ctx, j, verKey+f.dstKey, Name{Key: ver})
			}
		}
		for i := 1; i <= n; i++ {
			off := int64(i-1) * size
			key := PartName(name, i)
			done := ours && m.recall(j, pieceKey+key+"\x01"+ver).Done
			out = append(out, file{src: f.src, srcKey: f.srcKey, dstKey: key, size: min(size, whole.Size-off),
				display: PartName(f.display, i), part: &partOf{off, whole, done || skip}})
		}
	}
	return out, nil
}

// sizeText writes n bytes as people read them.
func sizeText(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for v >= 1024 && i < len(units)-1 {
		v, i = v/1024, i+1
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + " " + units[i]
}

// TooLarge is what is said of a file the destination takes no file that large.
func TooLarge(limit int64) error {
	return fmt.Errorf("larger than this cloud accepts for one file (%s)", sizeText(limit))
}
