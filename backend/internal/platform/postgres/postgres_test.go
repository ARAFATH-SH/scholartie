package postgres

import (
	"strings"
	"testing"
	"time"
)

// The pool settings apply unless the URL names its own, and a zero setting keeps pgx's default.
func TestPoolConfig(t *testing.T) {
	const base = "postgres://u:secret@localhost:5433/db" //nolint:gosec // test value, not a credential
	set := PoolSettings{MaxConns: 24, MinConns: 4, StatementTimeout: 30 * time.Second}
	tests := []struct {
		name          string
		url           string
		s             PoolSettings
		max, min      int32
		timeout       string
		keepsDefaults bool
	}{
		{name: "settings", url: base, s: set, max: 24, min: 4, timeout: "30000"},
		{name: "URL wins", url: base + "?pool_max_conns=7&pool_min_conns=1&statement_timeout=5000", s: set, max: 7, min: 1, timeout: "5000"},
		{name: "min above max", url: base + "?pool_max_conns=3", s: set, max: 3, min: 3, timeout: "30000"},
		{name: "zero keeps defaults", url: base, keepsDefaults: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := poolConfig(tt.url, tt.s)
			if err != nil {
				t.Fatal(err)
			}
			if tt.keepsDefaults {
				if cfg.MaxConns < 4 || cfg.MinConns != 0 || cfg.ConnConfig.RuntimeParams["statement_timeout"] != "" {
					t.Errorf("defaults changed: max %d, min %d, timeout %q", cfg.MaxConns, cfg.MinConns, cfg.ConnConfig.RuntimeParams["statement_timeout"])
				}
				return
			}
			if cfg.MaxConns != tt.max || cfg.MinConns != tt.min || cfg.ConnConfig.RuntimeParams["statement_timeout"] != tt.timeout {
				t.Errorf("max %d, min %d, timeout %q; want %d, %d, %q", cfg.MaxConns, cfg.MinConns,
					cfg.ConnConfig.RuntimeParams["statement_timeout"], tt.max, tt.min, tt.timeout)
			}
		})
	}
	if _, err := poolConfig("postgres://u:secret@localhost:notaport/db", set); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("bad URL: %v", err)
	}
}
