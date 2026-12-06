//go:build integration

package redis_test

import (
	"context"
	"strings"
	"testing"
	"time"

	platformredis "github.com/ARAFATH-SH/researchsphere/backend/internal/platform/redis"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/testenv"
)

// The fixed window behind the per-address limits (NFR-8.3, NFR-8.4): counts per key, ends
// on its own, and stores no key in the clear.
func TestWindowsHit(t *testing.T) {
	client := testenv.Redis(t)
	w := platformredis.NewWindows(client, "test:window:")
	t.Cleanup(func() { _ = w.Close() })
	ctx := t.Context()

	for want := 1; want <= 3; want++ {
		n, left, err := w.Hit(ctx, "198.51.100.1", 200*time.Millisecond)
		if err != nil || n != want || left <= 0 || left > 200*time.Millisecond {
			t.Fatalf("hit %d: n = %d, left = %s, %v", want, n, left, err)
		}
	}
	if n, _, err := w.Hit(ctx, "198.51.100.2", time.Minute); err != nil || n != 1 {
		t.Errorf("another key: n = %d, %v; want 1", n, err)
	}

	keys, err := client.Keys(ctx, "test:window:*").Result()
	if err != nil || len(keys) != 2 {
		t.Fatalf("keys = %v, %v", keys, err)
	}
	for _, k := range keys {
		if strings.Contains(k, "198.51") {
			t.Errorf("key %q holds the address in the clear", k)
		}
	}

	time.Sleep(250 * time.Millisecond)
	if n, _, err := w.Hit(ctx, "198.51.100.1", 200*time.Millisecond); err != nil || n != 1 {
		t.Errorf("after the window: n = %d, %v; want 1", n, err)
	}
}

// A Redis that does not answer gives an error quickly, so the caller can go on.
func TestWindowsHitFailsFast(t *testing.T) {
	client := testenv.Redis(t)
	w := platformredis.NewWindows(client, "test:window:")
	_ = w.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, _, err := w.Hit(ctx, "198.51.100.1", time.Minute); err == nil {
		t.Error("Hit on a closed client succeeded")
	}
}
