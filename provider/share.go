package provider

import (
	"context"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// Searcher is optionally implemented by adapters whose cloud can find files
// by name itself. It returns files and folders under dir ("" = everything)
// whose name contains name (see NameContains), at most limit of them.
type Searcher interface {
	Search(ctx context.Context, dir, name string, limit int) ([]Object, error)
}

// Link is a download link that works without an account.
type Link struct {
	URL string
	// ID names the link for CloseLink; "" = nothing to close: the link ends
	// by itself, or the item was already public before we were asked.
	ID string
	// Expires is set when the cloud ends the link itself.
	Expires time.Time
}

// Linker is optionally implemented by adapters that can share a file or
// folder with anyone who has the link. until is when the caller will close
// the link; clouds that end links themselves use it (or the nearest they allow).
type Linker interface {
	CreateLink(ctx context.Context, path string, dir bool, until time.Time) (Link, error)
	// CloseLink ends a link; ErrNotFound means it is already gone.
	CloseLink(ctx context.Context, id string) error
}

var foldTurkish = strings.NewReplacer("İ", "i", "I", "i", "ı", "i")

// FoldName brings names that a person would call the same to one form: upper
// and lower case, the Turkish i's, and accents stored in two ways.
func FoldName(s string) string {
	return strings.ToLower(foldTurkish.Replace(norm.NFC.String(s)))
}

// NameContains reports whether every word of query occurs in name.
func NameContains(name, query string) bool {
	name = FoldName(name)
	for _, w := range strings.Fields(FoldName(query)) {
		if !strings.Contains(name, w) {
			return false
		}
	}
	return true
}
