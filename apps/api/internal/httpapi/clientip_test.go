package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	for _, c := range []struct {
		name string
		xff  []string
		want string
	}{
		{"straight to Caddy", []string{"198.51.100.4"}, "198.51.100.4"},
		{"behind nginx", []string{"198.51.100.4, 172.20.0.1"}, "198.51.100.4"},
		{"made up by the visitor", []string{"203.0.113.7, 198.51.100.4, 172.20.0.1"}, "198.51.100.4"},
		{"made up, in a header of its own", []string{"203.0.113.7", "198.51.100.4, 172.20.0.1"}, "198.51.100.4"},
		{"made up, not an address", []string{"x, 198.51.100.4, 172.20.0.1"}, "198.51.100.4"},
		{"IPv6", []string{"203.0.113.7, 2001:db8::5, 172.20.0.1"}, "2001:db8::5"},
		{"IPv4 in IPv6", []string{"::ffff:198.51.100.4"}, "198.51.100.4"},
		{"on our own network", []string{"192.168.1.9, 172.20.0.1"}, "192.168.1.9"},
		{"garbage only", []string{"x"}, "192.0.2.1"},
		{"no header", nil, "192.0.2.1"}, // httptest's address
	} {
		r := httptest.NewRequest("GET", "/", nil)
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
