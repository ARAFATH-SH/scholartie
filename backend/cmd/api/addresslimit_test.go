package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/httpserver"
)

// memCounter is an in-memory fixed window counter with one window the test ends by hand.
type memCounter struct {
	mu     sync.Mutex
	counts map[string]int
	err    error
}

func (c *memCounter) Hit(_ context.Context, key string, _ time.Duration) (int, time.Duration, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return 0, 0, c.err
	}
	c.counts[key]++
	return c.counts[key], 42*time.Second + 300*time.Millisecond, nil
}

// limitedRouter is the wired router behind the per-address limit, with 127.0.0.1 as the
// trusted proxy (the Next.js server in development).
func limitedRouter(counter hitCounter, logs *bytes.Buffer) http.Handler {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	return testRouterWith(withClientLimits(trusted, counter, slog.New(slog.NewTextHandler(logs, nil)), testSessionAuth()))
}

// authBodies are valid bodies for the limited routes; the fakes accept them.
var authBodies = map[string]string{ //nolint:gosec // test bodies, not credentials
	"/api/v1/auth/register":               `{"fullName":"Ada","email":"ada@example.org","password":"password1"}`,
	"/api/v1/auth/login":                  `{"email":"ada@example.org","password":"password1"}`,
	"/api/v1/auth/password-reset/request": `{"email":"ada@example.org"}`,
	"/api/v1/auth/password-reset/confirm": `{"token":"t","newPassword":"password1"}`,
	"/api/v1/auth/resend-verification":    `{"email":"ada@example.org"}`,
}

func postFrom(t *testing.T, router http.Handler, path, peer, forwarded string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(authBodies[path]))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = peer
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// NFR-8.3: register, login and password reset (request and confirm), and resend
// verification each accept 10 requests a minute from one address; the 11th gets 429
// rate_limited with Retry-After.
func TestAddressLimitOnAuthRoutes(t *testing.T) {
	for path := range authBodies {
		t.Run(path, func(t *testing.T) {
			router := limitedRouter(&memCounter{counts: map[string]int{}}, &bytes.Buffer{})
			for i := 1; i <= addressLimitPerMinute; i++ {
				if rec := postFrom(t, router, path, "203.0.113.7:5000", ""); rec.Code == http.StatusTooManyRequests {
					t.Fatalf("request %d refused: %s", i, rec.Body)
				}
			}
			rec := postFrom(t, router, path, "203.0.113.7:5000", "")
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("request 11: status = %d, want 429; body %s", rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Retry-After"); got != "43" {
				t.Errorf("Retry-After = %q, want 43 (rounded up)", got)
			}
			if !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
				t.Errorf("body = %s", rec.Body)
			}
			// Another address is not limited.
			if rec := postFrom(t, router, path, "203.0.113.8:5000", ""); rec.Code == http.StatusTooManyRequests {
				t.Errorf("another address refused: %s", rec.Body)
			}
		})
	}
}

// Each route counts on its own, and other routes are never counted.
func TestAddressLimitCountsPerRoute(t *testing.T) {
	counter := &memCounter{counts: map[string]int{}}
	router := limitedRouter(counter, &bytes.Buffer{})
	for range addressLimitPerMinute + 1 {
		postFrom(t, router, "/api/v1/auth/login", "203.0.113.7:5000", "")
	}
	if rec := postFrom(t, router, "/api/v1/auth/register", "203.0.113.7:5000", ""); rec.Code == http.StatusTooManyRequests {
		t.Errorf("register refused after 11 logins: %s", rec.Body)
	}
	for range addressLimitPerMinute + 5 {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/health", nil)
		req.RemoteAddr = "203.0.113.7:5000"
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("health: %d", rec.Code)
		}
	}
	for k := range counter.counts {
		if !strings.Contains(k, "/auth/") {
			t.Errorf("counted %q", k)
		}
	}
}

// Behind the trusted proxy, clients are told apart by X-Forwarded-For; from anyone else
// the header is ignored, so changing it does not escape the limit.
func TestAddressLimitBehindProxy(t *testing.T) {
	router := limitedRouter(&memCounter{counts: map[string]int{}}, &bytes.Buffer{})
	const path = "/api/v1/auth/login"
	for i := range addressLimitPerMinute {
		postFrom(t, router, path, "127.0.0.1:40000", "198.51.100.1")
		// A direct client spoofing a new address each time.
		postFrom(t, router, path, "203.0.113.7:5000", "198.51.100."+strconv.Itoa(10+i))
	}
	if rec := postFrom(t, router, path, "127.0.0.1:40000", "198.51.100.1"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("forwarded client's 11th: status = %d, want 429", rec.Code)
	}
	if rec := postFrom(t, router, path, "127.0.0.1:40000", "198.51.100.2"); rec.Code == http.StatusTooManyRequests {
		t.Errorf("another forwarded client refused")
	}
	if rec := postFrom(t, router, path, "203.0.113.7:5000", "198.51.100.99"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("spoofing client's 11th: status = %d, want 429", rec.Code)
	}
}

// When Redis fails, requests go on (fail open) and the failure is logged.
func TestAddressLimitFailsOpen(t *testing.T) {
	var logs bytes.Buffer
	router := limitedRouter(&memCounter{counts: map[string]int{}, err: errors.New("redis down")}, &logs)
	for range addressLimitPerMinute + 1 {
		if rec := postFrom(t, router, "/api/v1/auth/login", "203.0.113.7:5000", ""); rec.Code == http.StatusTooManyRequests {
			t.Fatal("refused while the counter is down")
		}
	}
	if !strings.Contains(logs.String(), "address limit unavailable") {
		t.Errorf("not logged:\n%s", logs.String())
	}
}

// Every route the limit names is a real route.
func TestAddressLimitedRoutesExist(t *testing.T) {
	routes := map[string]bool{}
	for _, r := range httpserver.Routes() {
		routes[r] = true
	}
	for p := range addressLimited {
		if !routes[p] {
			t.Errorf("addressLimited names %q, which is not a route", p)
		}
	}
}
