package provider

import "testing"

func TestPlain(t *testing.T) {
	for in, want := range map[string]string{
		`deleted 0 of 2: not found: yandex 404 {"error":"DiskNotFoundError","message":"Не удалось"}`:    "deleted 0 of 2: the cloud no longer has this file or folder",
		`a.bin: fatal: box 403 access_denied: {"type":"error"}`:                                         "a.bin: the cloud refused access; connect it again",
		`retryable: yandex 503 <html><body>oops</body></html>`:                                          "the cloud did not answer",
		`googleapi: Error 403: The user's Drive storage quota has been exceeded., storageQuotaExceeded`: "there is not enough space in this cloud",
		"retryable: onedrive 507 {\n\"error\":{}}":                                                      "there is not enough space in this cloud",
		`fatal: dropbox 400 {"error_summary":"path/malformed_path/"}`:                                   "the cloud could not do this",
		"a sync carries deletions from this folder to another, so nothing was removed":                  "a sync carries deletions from this folder to another, so nothing was removed",
		"file not found": "file not found",
		"2 objects failed (first: p/big1.bin: fatal: dropbox 409: path/insufficient_space/)": "2 objects failed (first: p/big1.bin: there is not enough space in this cloud",
		`a.bin: fatal: box 403: storage_limit_exceeded: Account storage limit reached`:       "a.bin: there is not enough space in this cloud",
	} {
		if got := Plain(in); got != want {
			t.Errorf("Plain(%q) = %q, want %q", in, got, want)
		}
	}
}
