package main

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/httpx"
)

// addressLimitPerMinute is how many requests one client address may send to each route in
// addressLimited in a minute (NFR-8.3).
const addressLimitPerMinute = 10

// addressLimitWindow is the fixed window of the per-address limit.
const addressLimitWindow = time.Minute

// addressLimited are the routes NFR-8.3 limits per client address: registration, login and
// password reset, and the new verification link, which mails too. Each counts on its own.
var addressLimited = map[string]bool{
	"POST /api/v1/auth/register":               true,
	"POST /api/v1/auth/login":                  true,
	"POST /api/v1/auth/password-reset/request": true,
	"POST /api/v1/auth/password-reset/confirm": true,
	"POST /api/v1/auth/resend-verification":    true,
}

// hitCounter counts requests in fixed windows (platform/redis.Windows).
type hitCounter interface {
	Hit(ctx context.Context, key string, window time.Duration) (int, time.Duration, error)
}

// limitAddresses refuses the 11th request in a minute from one client address to a route
// in addressLimited with 429 rate_limited and Retry-After (NFR-8.3). The address is the one
// httpx.ClientAddress stored. When Redis fails, the request goes on (fail open, as the
// login lockout and the other limiters, docs/decisions.md).
func limitAddresses(counter hitCounter, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !addressLimited[r.Pattern] {
				next.ServeHTTP(w, r)
				return
			}
			addr, ok := httpx.ClientIP(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			n, left, err := counter.Hit(r.Context(), r.Pattern+" "+addr.String(), addressLimitWindow)
			if err != nil {
				logger.WarnContext(r.Context(), "address limit unavailable, request allowed", slog.String("error", err.Error()))
				next.ServeHTTP(w, r)
				return
			}
			if n > addressLimitPerMinute {
				seconds := max(1, int(math.Ceil(left.Seconds())))
				w.Header().Set("Retry-After", strconv.Itoa(seconds))
				httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited",
					"Too many requests from your network. Try again in "+strconv.Itoa(seconds)+" seconds.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// withClientLimits puts the client's address in the context (httpx.ClientAddress, which
// believes X-Forwarded-For only from trusted) and applies the per-address limits, around
// the routes' session check inner.
func withClientLimits(trusted []netip.Prefix, counter hitCounter, logger *slog.Logger, inner func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	client := httpx.ClientAddress(trusted)
	limit := limitAddresses(counter, logger)
	return func(next http.Handler) http.Handler { return client(limit(inner(next))) }
}
