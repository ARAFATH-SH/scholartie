package usecase

import (
	"context"
	"log/slog"
	"time"
)

// HistoryRetention is how long replaced and deleted texts, and deleted messages' attachments,
// are kept (SRS 7, retention; decisions 2026-11-08 and 2026-11-09): 30 days after they stopped
// being shown, or 30 days after a report of their conversation made while or after they were
// shown is resolved, and as long as it is open.
const HistoryRetention = 30 * 24 * time.Hour

// PurgeHistory deletes, batch by batch, the message versions and the deleted messages'
// attachments past HistoryRetention, and returns how many of each.
func (s *Service) PurgeHistory(ctx context.Context) (versions, attachments int, err error) {
	cutoff := s.now().Add(-HistoryRetention)
	for {
		n, err := s.store.DeleteExpiredVersions(ctx, cutoff, purgeBatch)
		versions += n
		if err != nil {
			return versions, attachments, err
		}
		if n < purgeBatch {
			break
		}
	}
	for {
		n, err := s.store.DeleteRetiredAttachments(ctx, cutoff, purgeBatch)
		attachments += n
		if err != nil || n < purgeBatch {
			return versions, attachments, err
		}
	}
}

// RunHistoryPurge calls PurgeHistory now and then every interval until ctx is cancelled.
// Errors are logged; the next pass tries again.
func (s *Service) RunHistoryPurge(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		v, a, err := s.PurgeHistory(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			s.logger.ErrorContext(ctx, "purge of message history failed", slog.Any("error", err))
		case v > 0 || a > 0:
			s.logger.InfoContext(ctx, "deleted message history past retention", slog.Int("versions", v), slog.Int("attachments", a))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
