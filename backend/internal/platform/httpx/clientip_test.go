package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

// NFR-8.3: X-Forwarded-For is believed only from a trusted proxy, read from the right, so a
// client cannot pick the address it is limited by.
func TestClientAddress(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("::1/128"), netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		name    string
		trusted []netip.Prefix
		remote  string
		xff     []string
		want    string
	}{
		{name: "no proxies: the peer", remote: "203.0.113.7:5123", want: "203.0.113.7"},
		{name: "no proxies: header ignored", remote: "203.0.113.7:5123", xff: []string{"198.51.100.1"}, want: "203.0.113.7"},
		{name: "untrusted peer: spoofed header ignored", trusted: trusted, remote: "203.0.113.7:5123", xff: []string{"198.51.100.1"}, want: "203.0.113.7"},
		{name: "trusted peer: the forwarded client", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"198.51.100.1"}, want: "198.51.100.1"},
		{name: "IPv6 loopback peer", trusted: trusted, remote: "[::1]:40000", xff: []string{"2001:db8::5"}, want: "2001:db8::5"},
		{name: "client's own entry on the left is ignored", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"1.1.1.1, 198.51.100.1"}, want: "198.51.100.1"},
		{name: "chain of trusted proxies", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"6.6.6.6, 198.51.100.1, 10.0.0.2"}, want: "198.51.100.1"},
		{name: "several headers", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"6.6.6.6", "198.51.100.1, 10.0.0.2"}, want: "198.51.100.1"},
		{name: "mapped IPv4 is IPv4", trusted: trusted, remote: "[::ffff:127.0.0.1]:40000", xff: []string{"::ffff:198.51.100.1"}, want: "198.51.100.1"},
		{name: "garbage stops at the last vouched address", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"198.51.100.1, not-an-ip, 10.0.0.2"}, want: "10.0.0.2"},
		{name: "garbage only: the proxy", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"unknown"}, want: "127.0.0.1"},
		{name: "trusted peer without header: the peer", trusted: trusted, remote: "127.0.0.1:40000", want: "127.0.0.1"},
		{name: "every hop trusted: the left-most", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"10.0.0.9, 10.0.0.2"}, want: "10.0.0.9"},
		{name: "a port in the header", trusted: trusted, remote: "127.0.0.1:40000", xff: []string{"198.51.100.1:443"}, want: "198.51.100.1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/auth/login", nil)
			r.RemoteAddr = tc.remote
			for _, v := range tc.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			var got netip.Addr
			ClientAddress(tc.trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got, _ = ClientIP(r.Context())
			})).ServeHTTP(httptest.NewRecorder(), r)
			if got.String() != tc.want {
				t.Errorf("ClientIP = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestClientIPWithoutMiddleware(t *testing.T) {
	if _, ok := ClientIP(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil).Context()); ok {
		t.Error("ClientIP found an address no middleware stored")
	}
}
