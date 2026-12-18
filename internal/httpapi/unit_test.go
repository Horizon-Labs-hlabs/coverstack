package httpapi

import (
	"net/http/httptest"
	"net/netip"
	"testing"

	"coverstack/internal/config"
)

func TestClientIP(t *testing.T) {
	s := &Server{cfg: &config.Config{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}}
	for _, tc := range []struct{ remote, xff, want string }{
		{"203.0.113.9:1", "1.1.1.1", "203.0.113.9"}, // not a proxy: header is ignored
		{"10.0.0.2:1", "1.1.1.1, 203.0.113.7", "203.0.113.7"},
		{"10.0.0.2:1", "203.0.113.7, 10.0.0.3", "203.0.113.7"},
		{"10.0.0.2:1", "garbage", "10.0.0.2"},
		{"[::ffff:10.0.0.2]:1", "2001:db8::1", "2001:db8::1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		r.Header.Set("X-Forwarded-For", tc.xff)
		if got := s.clientIP(r); got != tc.want {
			t.Errorf("%s via %q: %s, want %s", tc.remote, tc.xff, got, tc.want)
		}
	}
}

func TestCleanFilename(t *testing.T) {
	for in, want := range map[string]string{"Police.pdf": "Police.pdf", "../../x.pdf": "x.pdf", "a\r\nb\u202e.pdf": "ab.pdf", " .. ": "dokument", "\xff": "dokument"} {
		if got := cleanFilename(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
