package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestForwardedFor(t *testing.T) {
	var got string
	h := forwardedFor(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = clientIP(r) }))
	for _, c := range []struct {
		xff  []string
		want string
	}{
		{nil, "10.0.0.9"},
		{[]string{"203.0.113.7"}, "203.0.113.7"},
		{[]string{"1.1.1.1, 198.51.100.2"}, "198.51.100.2"}, // client-supplied first entry ignored
		{[]string{"1.1.1.1", "2001:db8::1"}, "2001:db8::1"},
		{[]string{"garbage"}, "10.0.0.9"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.9:5555"
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != c.want {
			t.Errorf("xff %q: got %q want %q", c.xff, got, c.want)
		}
	}
}
