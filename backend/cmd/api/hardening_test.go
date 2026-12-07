package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/accesstoken"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/authz"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/httpx"
)

// jsonOfSize is a JSON object of exactly n bytes with one string field.
func jsonOfSize(field string, n int) string {
	head, tail := `{"`+field+`":"`, `"}`
	return head + strings.Repeat("a", n-len(head)-len(tail)) + tail
}

func sendJSONAs(t *testing.T, router http.Handler, method, path, body string, role authz.Role) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		token, _, err := accesstoken.New([]byte(testSecret), accessTTL).Sign(okUserID, string(role), true, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", httpx.AccessCookie+"="+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// A JSON route not in bodyLimits refuses a body over 1 MiB with 413 request_too_large and
// reads one of exactly 1 MiB (refused for its content, not its size).
func TestDefaultBodyLimit(t *testing.T) {
	router := testRouter()
	for _, tc := range []struct {
		name, method, path, field string
		role                      authz.Role
	}{
		{"public route", http.MethodPost, "/api/v1/auth/login", "email", ""},
		{"session route", http.MethodPost, "/api/v1/posts", "body", authz.RoleResearcher},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := sendJSONAs(t, router, tc.method, tc.path, jsonOfSize(tc.field, defaultBodyLimit+1), tc.role)
			if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), `"code":"request_too_large"`) {
				t.Errorf("1 MiB + 1: status %d, body %.200s; want 413 request_too_large", rec.Code, rec.Body)
			}
			if rec := sendJSONAs(t, router, tc.method, tc.path, jsonOfSize(tc.field, defaultBodyLimit), tc.role); rec.Code == http.StatusRequestEntityTooLarge {
				t.Errorf("exactly 1 MiB refused as too large")
			}
		})
	}
}

// Every route has a cap: those in bodyLimits their own, every other defaultBodyLimit.
func TestEveryRouteHasABodyLimit(t *testing.T) {
	var read int
	var err error
	h := limitBody(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var b []byte
		b, err = io.ReadAll(r.Body)
		read = len(b)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", bytes.NewReader(make([]byte, 2<<20))))
	if _, ok := errors.AsType[*http.MaxBytesError](err); !ok || read != defaultBodyLimit {
		t.Errorf("read %d bytes, error %v; want %d and a MaxBytesError", read, err, defaultBodyLimit)
	}
}

// Every API answer carries the security headers, whatever its status: a JSON 200, a 404,
// a 413, a 429 and a 401. HSTS only when the site is https.
func TestSecurityHeadersOnEveryAnswer(t *testing.T) {
	for _, hsts := range []bool{false, true} {
		router := httpx.SecurityHeaders(hsts)(limitedRouter(&memCounter{counts: map[string]int{}}, &bytes.Buffer{}))
		answers := map[string]*httptest.ResponseRecorder{
			"200": sendJSONAs(t, router, http.MethodGet, "/api/v1/health", "", ""),
			"404": sendJSONAs(t, router, http.MethodGet, "/api/v1/nope", "", ""),
			"401": sendJSONAs(t, router, http.MethodGet, "/api/v1/auth/me", "", ""),
			"413": sendJSONAs(t, router, http.MethodPost, "/api/v1/auth/login", jsonOfSize("email", defaultBodyLimit+1), ""),
		}
		var limited *httptest.ResponseRecorder
		for range addressLimitPerMinute + 1 {
			limited = postFrom(t, router, "/api/v1/auth/register", "203.0.113.7:5000", "")
		}
		answers["429"] = limited
		for status, rec := range answers {
			if got := strconv.Itoa(rec.Code); got != status {
				t.Errorf("%s: status %s", status, got)
			}
			for k, v := range map[string]string{
				"X-Content-Type-Options":  "nosniff",
				"Referrer-Policy":         "strict-origin-when-cross-origin",
				"Permissions-Policy":      "camera=(), microphone=(), geolocation=()",
				"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
			} {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("hsts=%v %s: %s = %q, want %q", hsts, status, k, got, v)
				}
			}
			if got := rec.Header().Get("Strict-Transport-Security"); (got != "") != hsts {
				t.Errorf("hsts=%v %s: Strict-Transport-Security = %q", hsts, status, got)
			}
		}
	}
}
