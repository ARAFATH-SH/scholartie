//go:build integration

package main

import (
	"bytes"
	"net/http"
	"testing"

	platformredis "github.com/ARAFATH-SH/researchsphere/backend/internal/platform/redis"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/testenv"
)

// NFR-8.3 with the Redis counter run uses: the 11th login in a minute from one address gets
// 429 with Retry-After of at most a minute, and the counter is stored under a hash.
func TestAddressLimitWithRedis(t *testing.T) {
	client := testenv.Redis(t)
	windows := platformredis.NewWindows(client, "ratelimit:address:")
	t.Cleanup(func() { _ = windows.Close() })
	router := limitedRouter(windows, &bytes.Buffer{})

	for i := 1; i <= addressLimitPerMinute; i++ {
		if rec := postFrom(t, router, "/api/v1/auth/login", "127.0.0.1:40000", "198.51.100.1"); rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d refused", i)
		}
	}
	rec := postFrom(t, router, "/api/v1/auth/login", "127.0.0.1:40000", "198.51.100.1")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request 11: status = %d, want 429", rec.Code)
	}
	if ra := rec.Header().Get("Retry-After"); ra == "" || len(ra) > 2 {
		t.Errorf("Retry-After = %q, want 1 to 60 seconds", ra)
	}
	keys, err := client.Keys(t.Context(), "ratelimit:address:*").Result()
	if err != nil || len(keys) != 1 || bytes.Contains([]byte(keys[0]), []byte("198.51")) {
		t.Errorf("keys = %v, %v; want one hashed key", keys, err)
	}
}
