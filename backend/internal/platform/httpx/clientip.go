package httpx

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type clientIPKey struct{}

// ClientAddress stores the client's address in the request context (ClientIP), for the
// per-address limits (NFR-8.3, NFR-8.4). The address is the direct peer's, unless the peer
// is one of trusted: then it is the right-most X-Forwarded-For address that is not itself
// trusted, so a client cannot choose its address by sending the header itself.
// Next.js adds no X-Forwarded-For of its own and passes the client's on unchanged, so it
// may be trusted only behind a reverse proxy that appends the client's address.
func ClientAddress(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a := clientIP(r, trusted); a.IsValid() {
				r = r.WithContext(context.WithValue(r.Context(), clientIPKey{}, a))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP returns the address ClientAddress stored, and false when there is none.
func ClientIP(ctx context.Context) (netip.Addr, bool) {
	a, ok := ctx.Value(clientIPKey{}).(netip.Addr)
	return a, ok
}

// clientIP finds the client's address; the zero Addr when even the peer's is unreadable.
func clientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	peer := parseAddr(r.RemoteAddr)
	if !peer.IsValid() || !isTrusted(peer, trusted) {
		return peer
	}
	// Every X-Forwarded-For header, in order, read from the right: each trusted hop
	// appended the address it got the request from.
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	client := peer
	for i := len(hops) - 1; i >= 0; i-- {
		a := parseAddr(hops[i])
		if !a.IsValid() {
			// A garbled entry was written by the hop before the trusted one, or by the
			// client: stop at the last address a trusted hop vouched for.
			return client
		}
		client = a
		if !isTrusted(a, trusted) {
			return a
		}
	}
	return client
}

// parseAddr reads an address with or without a port ("1.2.3.4", "1.2.3.4:5",
// "[::1]:5", "::1"), as an IPv4 address when it is IPv4-mapped. Zones are refused.
func parseAddr(s string) netip.Addr {
	s = strings.TrimSpace(s)
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" {
		return netip.Addr{}
	}
	return a.Unmap()
}

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
