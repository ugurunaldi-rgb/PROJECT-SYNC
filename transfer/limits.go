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
	Daily       int64 `json:"-"` // bytes a day
	MayMaxFile  int64 `json:"may_max_file,omitempty"` // larger files need a paid plan there
	Free        int64 `json:"free"`
	FreeKnown   bool  `json:"free_known"`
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
}

// PartName is the name of piece n (from 1): "video.mp4.001". 7-Zip opens the
// first one and joins them all, as do "copy /b" and "cat".
func PartName(name string, n int) string { return fmt.Sprintf("%s.%03d", name, n) }

// split replaces every file larger than size by pieces of at most size bytes.
// The pieces of one file keep one name: if any of them is taken by something
// else at the destination, the whole set gets the next free "name (2)".
func split(ctx context.Context, dst statter, files []file, size int64, keep bool, conflict string) ([]file, error) {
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
		dir, base := path.Split(f.dstKey)
		ext := path.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		name := f.dstKey
		for try := 2; conflict != "overwrite" && conflict != "skip"; try++ {
			free := true
			for i := 1; free && i <= n; i++ {
				o, err := dst.Stat(ctx, PartName(name, i))
				switch {
				case isNotFound(err):
				case err != nil:
					return nil, err
				default: // a piece of the same size was sent before an interruption
					free = !keep && o.Size == min(size, whole.Size-int64(i-1)*size)
				}
			}
			if free {
				break
			}
			if try > 100 {
				return nil, errors.New("too many copies with this name at the destination")
			}
			name = fmt.Sprintf("%s%s (%d)%s", dir, stem, try, ext)
		}
		for i := 1; i <= n; i++ {
			off := int64(i-1) * size
			out = append(out, file{src: f.src, srcKey: f.srcKey, dstKey: PartName(name, i), size: min(size, whole.Size-off),
				display: PartName(f.display, i), part: &partOf{off, whole}})
		}
	}
	return out, nil
}
