package redis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// windowCallTimeout bounds each call. A caller waits at most this long for Redis and then
// goes on without the limit (fail open, as the login lockout and the other limiters).
const windowCallTimeout = 300 * time.Millisecond

// Windows counts events per key in fixed windows, one Redis counter per key that expires at
// the end of its window. The key is stored as its SHA-256 after prefix, so no address,
// email or IP, is written to Redis in the clear (NFR-8.3, NFR-8.4).
type Windows struct {
	client *goredis.Client
	prefix string
}

// NewWindows returns Windows with a client of their own, made from the shared client's
// address and credentials, that gives up after windowCallTimeout (see
// auth/adapter/redis.New). Close them at shutdown.
func NewWindows(shared *goredis.Client, prefix string) *Windows {
	opts := *shared.Options()
	opts.ContextTimeoutEnabled = true
	opts.PoolSize = 5
	opts.MaxRetries = -1
	opts.DialTimeout = windowCallTimeout
	opts.ReadTimeout = windowCallTimeout
	opts.WriteTimeout = windowCallTimeout
	ApplyDefaults(&opts)
	return &Windows{client: goredis.NewClient(&opts), prefix: prefix}
}

// Close closes the Windows' own client.
func (w *Windows) Close() error { return w.client.Close() }

// Hit adds one event for key and returns how many the current window holds, this one
// included, and the time until the window ends. The first event of a window starts it
// (PEXPIRE NX, in milliseconds).
func (w *Windows) Hit(ctx context.Context, key string, window time.Duration) (int, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, windowCallTimeout)
	defer cancel()
	sum := sha256.Sum256([]byte(key))
	k := w.prefix + hex.EncodeToString(sum[:])
	var (
		incr *goredis.IntCmd
		pttl *goredis.DurationCmd
	)
	_, err := w.client.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		incr = p.Incr(ctx, k)
		p.Do(ctx, "pexpire", k, window.Milliseconds(), "nx")
		pttl = p.PTTL(ctx, k)
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("count %s: %w", w.prefix, err)
	}
	left := pttl.Val()
	if left <= 0 || left > window { // -1 or -2 should not happen inside MULTI; never claim more than a window
		left = window
	}
	return int(incr.Val()), left, nil
}
