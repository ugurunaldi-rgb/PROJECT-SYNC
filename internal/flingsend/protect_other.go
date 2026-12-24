//go:build !windows

package flingsend

// The app ships for Windows only; elsewhere (tests) the file mode protects.
func protect(b []byte) ([]byte, error)   { return b, nil }
func unprotect(b []byte) ([]byte, error) { return b, nil }
