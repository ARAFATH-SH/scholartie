package usecase

import (
	"context"
	"log/slog"
	"time"
)

// Retention of read notifications (decision 2026-11-02; slice 29, chunk 29.4): a read
// notification created more than ReadRetention ago is deleted. Unread ones are kept.
const (
	ReadRetention = 90 * 24 * time.Hour
	purgeBatch    = 500
)

// PurgeOldRead deletes, batch by batch, the read notifications created ReadRetention or more
// before now, and returns how many.
func (s *Service) PurgeOldRead(ctx context.Context, now time.Time) (int, error) {
	cutoff := now.Add(-ReadRetention)
	total := 0
	for {
		n, err := s.store.DeleteOldRead(ctx, cutoff, purgeBatch)
		total += n
		if err != nil || n < purgeBatch {
			return total, err
		}
	}
}

// RunRetention calls PurgeOldRead now and then every interval until ctx is cancelled. Errors
// are logged; the next pass tries again.
func (s *Service) RunRetention(ctx context.Context, interval time.Duration, now func() time.Time, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		n, err := s.PurgeOldRead(ctx, now())
		switch {
		case err != nil && ctx.Err() == nil:
			logger.ErrorContext(ctx, "purge of old read notifications failed", slog.Any("error", err))
		case n > 0:
			logger.InfoContext(ctx, "deleted old read notifications", slog.Int("count", n))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
