package onedrive

import "net/http"

// SetTransport sends the store's requests through rt (tests).
func (s *Store) SetTransport(rt http.RoundTripper) { s.hc = &http.Client{Transport: rt} }
