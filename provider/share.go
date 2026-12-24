package provider

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"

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

// loose drops what people leave out or mistype when they recall a name:
// accents and the marks between words.
func loose(s string) []rune {
	var out []rune
	for _, r := range norm.NFD.String(FoldName(s)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			out = append(out, r)
		}
	}
	return out
}

// NameSimilar reports whether every word of query is nearly in name. A word of
// five letters may have one slip, one of ten two; a number must be right.
func NameSimilar(name, query string) bool {
	n, words := loose(name), strings.Fields(query)
	found := false
	for _, w := range words {
		q := loose(w)
		if len(q) == 0 {
			continue
		}
		slips := 0
		if slices.ContainsFunc(q, unicode.IsLetter) {
			slips = min(len(q)/5, 2)
		}
		if nearest(q, n) > slips {
			return false
		}
		found = true
	}
	return found
}

// nearest is the fewest slips (a letter wrong, missing, extra, or two swapped)
// between word and any stretch of name.
func nearest(word, name []rune) int {
	prev2, prev, cur := make([]int, len(name)+1), make([]int, len(name)+1), make([]int, len(name)+1)
	for i := 1; i <= len(word); i++ {
		cur[0] = i
		for j := 1; j <= len(name); j++ {
			d := prev[j-1]
			if word[i-1] != name[j-1] {
				d++
			}
			d = min(d, prev[j]+1, cur[j-1]+1)
			if i > 1 && j > 1 && word[i-1] == name[j-2] && word[i-2] == name[j-1] {
				d = min(d, prev2[j-2]+1)
			}
			cur[j] = d
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return slices.Min(prev)
}
