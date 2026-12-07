package httpx

import "net/http"

// Security headers of every API response (SRS 5.3, NFR-8, docs/openapi.yaml).
const (
	// APIPolicy is the Content-Security-Policy of every API answer that sets none of its
	// own: JSON is never a document, so it may load nothing and be framed nowhere. A PDF
	// sets its own sandbox policy, which replaces this one.
	APIPolicy         = "default-src 'none'; frame-ancestors 'none'"
	ReferrerPolicy    = "strict-origin-when-cross-origin"
	PermissionsPolicy = "camera=(), microphone=(), geolocation=()"
	// HSTSPolicy asks browsers to use https for a year; sent only when the site is served
	// over https, never on local http work.
	HSTSPolicy = "max-age=31536000; includeSubDomains"
)

// SecurityHeaders sets nosniff, the referrer and permissions policies and the default
// Content-Security-Policy on every response before the handler runs, so a handler (a PDF,
// a file) can replace the policy; hsts adds Strict-Transport-Security.
func SecurityHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", ReferrerPolicy)
			h.Set("Permissions-Policy", PermissionsPolicy)
			h.Set("Content-Security-Policy", APIPolicy)
			if hsts {
				h.Set("Strict-Transport-Security", HSTSPolicy)
			}
			next.ServeHTTP(w, r)
		})
	}
}
