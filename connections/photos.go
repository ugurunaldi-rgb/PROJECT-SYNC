package connections

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/provider"
)

var photoExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".heic": true, ".heif": true, ".gif": true,
	".webp": true, ".bmp": true, ".tif": true, ".tiff": true, ".dng": true, ".cr2": true, ".nef": true, ".arw": true,
	".mp4": true, ".mov": true, ".m4v": true, ".avi": true, ".3gp": true, ".mkv": true}

// Source is one cloud's photos and videos that are not yet in the target folder.
type Source struct {
	Connection string   `json:"connection"`
	Files      int      `json:"files"`
	Bytes      int64    `json:"bytes"`
	Paths      []string `json:"paths"` // the first batch of them
	Items      []Entry  `json:"items"` // the same ones, to show and choose from
}

// Gather picks the photos and videos to copy into folder of connection to, by
// source cloud. The target cloud's own files are left where they are. A file
// with the name and size of one in the folder, or of one already picked, is
// counted in already instead.
func Gather(files []File, to, folder string, batch int) (out []Source, already int) {
	folder = strings.Trim(folder, "/")
	files = slices.Clone(files)
	slices.SortFunc(files, byPlace)
	key := func(f File) string { return provider.FoldName(f.Name) + "/" + strconv.FormatInt(f.Size, 10) }
	there := map[string]bool{}
	for _, f := range files {
		if f.Connection == to && (folder == "" || strings.HasPrefix(f.Path, folder+"/")) {
			there[key(f)] = true
		}
	}
	by := map[string]*Source{}
	for _, f := range files {
		if f.Connection == to || f.Size <= 0 || !photoExt[strings.ToLower(path.Ext(f.Name))] {
			continue
		}
		if there[key(f)] {
			already++
			continue
		}
		there[key(f)] = true
		s := by[f.Connection]
		if s == nil {
			s = &Source{Connection: f.Connection}
			by[f.Connection] = s
		}
		s.Files, s.Bytes = s.Files+1, s.Bytes+f.Size
		if len(s.Paths) < batch {
			s.Paths = append(s.Paths, f.Path)
			s.Items = append(s.Items, f.Entry)
		}
	}
	for _, s := range by {
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b Source) int { return cmp.Compare(a.Connection, b.Connection) })
	return out, already
}
