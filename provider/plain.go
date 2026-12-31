package provider

import (
	"regexp"
	"strings"
)

var (
	// a cloud's own answer: JSON, a web page, or Google's client's wording
	rawAnswer = regexp.MustCompile(`(?i)\{\s*"|<\?xml|<html|<!doctype|<error>|googleapi:`)
	// where in a message the cloud's part begins
	cloudPart = regexp.MustCompile(`(?:(?:not found|retryable|fatal|rate limited|conflict|unsupported)[^:]*: )*(?:googleapi|yandex|box|dropbox|onedrive|gdrive|drive|graph|webdav|s3|azblob|gcs)\b`)
	httpCode  = regexp.MustCompile(`\b[1-5]\d\d\b`)
	// how the clouds say they are full
	noSpace = regexp.MustCompile(`(?i)insufficient[_ ]?(?:space|storage)|storage[_ ]?quota|quotaLimitReached|storage_limit_exceeded|\b507\b`)
)

// NoSpace reports whether err says the cloud has no room left.
func NoSpace(err error) bool { return noSpace.MatchString(err.Error()) }

// Plain is msg fit to be shown to a person: where it carries a cloud's own
// answer, that part is replaced by a sentence of ours. What came before it,
// such as a file's name, stays.
func Plain(msg string) string {
	raw, at := rawAnswer.FindStringIndex(msg), cloudPart.FindStringIndex(msg)
	// a short "full" answer carries no JSON or page, only the cloud's code
	if raw == nil && at != nil && noSpace.MatchString(msg[at[0]:]) {
		raw = at
	}
	if raw == nil {
		return msg
	}
	start := raw[0]
	if at != nil && at[0] < start {
		start = at[0]
	}
	rest := msg[start:]
	low := strings.ToLower(rest)
	code := httpCode.FindString(rest)
	said := "the cloud could not do this"
	switch {
	case noSpace.MatchString(rest) || strings.Contains(low, "quota"):
		said = "there is not enough space in this cloud"
	case code == "404":
		said = "the cloud no longer has this file or folder"
	case code == "401" || code == "403":
		said = "the cloud refused access; connect it again"
	case code == "429" || code == "423" || strings.HasPrefix(code, "5"):
		said = "the cloud did not answer"
	}
	return msg[:start] + said
}
