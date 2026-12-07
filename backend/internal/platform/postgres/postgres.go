// Package postgres opens the shared PostgreSQL connection pool.
package postgres

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool returns a pool for databaseURL with pgx's defaults, for the commands. It does not
// connect until first used, so the server starts while the database is down; the health
// check reports it. The parse error is not wrapped because it may quote the URL, which can
// contain a password.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return NewPoolWith(ctx, databaseURL, PoolSettings{})
}

// PoolSettings size the API server's pool (DB_MAX_CONNS, DB_MIN_CONNS, DB_STATEMENT_TIMEOUT;
// docs/performance.md). A zero field keeps pgx's default, and a setting the URL names itself
// (pool_max_conns, pool_min_conns, statement_timeout) wins over the field.
type PoolSettings struct {
	MaxConns         int32
	MinConns         int32
	StatementTimeout time.Duration
}

// NewPoolWith returns a pool for databaseURL with s applied; see NewPool.
func NewPoolWith(ctx context.Context, databaseURL string, s PoolSettings) (*pgxpool.Pool, error) {
	cfg, err := poolConfig(databaseURL, s)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("DATABASE_URL is not accepted by the PostgreSQL driver")
	}
	return pool, nil
}

func poolConfig(databaseURL string, s PoolSettings) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("DATABASE_URL is not accepted by the PostgreSQL driver")
	}
	named := urlParams(databaseURL)
	if s.MaxConns > 0 && !named["pool_max_conns"] {
		cfg.MaxConns = s.MaxConns
	}
	if s.MinConns > 0 && !named["pool_min_conns"] {
		cfg.MinConns = min(s.MinConns, cfg.MaxConns)
	}
	if s.StatementTimeout > 0 && !named["statement_timeout"] {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(s.StatementTimeout.Milliseconds(), 10)
	}
	return cfg, nil
}

// urlParams names the query parameters of a postgres:// URL; a key=value connection string
// has none here (its settings are not looked at).
func urlParams(databaseURL string) map[string]bool {
	out := map[string]bool{}
	u, err := url.Parse(databaseURL)
	if err != nil {
		return out
	}
	for k := range u.Query() {
		out[k] = true
	}
	return out
}
