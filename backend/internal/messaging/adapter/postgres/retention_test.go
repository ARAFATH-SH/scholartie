//go:build integration

package postgres

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/messaging/domain"
)

const days = 24 * time.Hour

// oldVersion sends a message, edits it, and dates the replaced text: shown from 60 days ago
// until `until` ago.
func oldVersion(t *testing.T, s *Store, pool *pgxpool.Pool, c, sender string, until time.Duration) string {
	t.Helper()
	m := add(t, s, c, sender, "first words")
	if _, err := s.EditMessage(t.Context(), m.ID, "second words"); err != nil {
		t.Fatalf("EditMessage: %v", err)
	}
	exec(t, pool, "UPDATE messages SET created_at = now() - interval '60 days' WHERE id = $1", m.ID)
	exec(t, pool, `UPDATE message_versions SET shown_from = now() - interval '60 days',
	               shown_until = now() - make_interval(secs => $2) WHERE message_id = $1`, m.ID, until.Seconds())
	return m.ID
}

// dateReport sets a report's time and, when resolvedAgo is not negative, resolves it then.
func dateReport(t *testing.T, pool *pgxpool.Pool, id string, createdAgo, resolvedAgo time.Duration) {
	t.Helper()
	exec(t, pool, "UPDATE message_reports SET created_at = now() - make_interval(secs => $2) WHERE id = $1", id, createdAgo.Seconds())
	if resolvedAgo >= 0 {
		exec(t, pool, `UPDATE message_reports SET resolved_at = now() - make_interval(secs => $2), outcome = 'dismissed'
		               WHERE id = $1`, id, resolvedAgo.Seconds())
	}
}

// SRS 7 and decision 2026-11-08: a replaced text goes 30 days after it stopped being shown,
// unless its conversation was reported while or after it was shown; then it stays while the
// report is open and for 30 days after it is resolved.
func TestDeleteExpiredVersions(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := t.Context()
	ada, bob := newUser(t, pool, "Ada"), newUser(t, pool, "Bob")
	conv := func() string { return create(t, s, ada, newUser(t, pool, "Other"), domain.StateActive, nil).ID }

	plain := create(t, s, ada, bob, domain.StateActive, nil).ID
	expired := oldVersion(t, s, pool, plain, ada, 31*days)
	young := oldVersion(t, s, pool, plain, ada, 29*days)

	openReport := conv()
	keptOpen := oldVersion(t, s, pool, openReport, ada, 31*days)
	dateReport(t, pool, newReportAbout(t, s, openReport, ada, nil), 50*days, -1)

	resolvedLongAgo := conv()
	goneResolved := oldVersion(t, s, pool, resolvedLongAgo, ada, 31*days)
	dateReport(t, pool, newReportAbout(t, s, resolvedLongAgo, ada, nil), 50*days, 31*days)

	resolvedLately := conv()
	keptResolved := oldVersion(t, s, pool, resolvedLately, ada, 31*days)
	dateReport(t, pool, newReportAbout(t, s, resolvedLately, ada, nil), 50*days, 10*days)

	reportedBefore := conv() // the report came before the text was shown: it does not hold it
	goneBefore := oldVersion(t, s, pool, reportedBefore, ada, 31*days)
	dateReport(t, pool, newReportAbout(t, s, reportedBefore, ada, nil), 70*days, -1)

	n, err := s.DeleteExpiredVersions(ctx, time.Now().Add(-30*days), 100)
	if err != nil || n != 3 {
		t.Fatalf("DeleteExpiredVersions = %d, %v; want 3", n, err)
	}
	for id, want := range map[string]int{expired: 0, young: 1, keptOpen: 1, goneResolved: 0, keptResolved: 1, goneBefore: 0} {
		if got := len(versionsOf(t, pool, id)); got != want {
			t.Errorf("message %s keeps %d versions, want %d", id, got, want)
		}
	}
	// A batch limit holds, and a second pass finds nothing more.
	if n, err := s.DeleteExpiredVersions(ctx, time.Now().Add(-30*days), 100); n != 0 || err != nil {
		t.Errorf("second pass = %d, %v", n, err)
	}
}

// SRS 7: a deleted message's attachments follow its text's rule; the stored file goes with
// the row and its object is queued for deletion.
func TestDeleteRetiredAttachments(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := t.Context()
	ada, bob := newUser(t, pool, "Ada"), newUser(t, pool, "Bob")
	deletedAgo := func(c string, ago time.Duration) string {
		id := newAttachment(t, s, c, ada, "a.pdf")
		m := sendWith(t, s, pool, c, ada, id)
		if _, err := s.DeleteMessage(ctx, m.ID); err != nil {
			t.Fatalf("DeleteMessage: %v", err)
		}
		exec(t, pool, `UPDATE messages SET created_at = now() - interval '60 days',
		               deleted_at = now() - make_interval(secs => $2) WHERE id = $1`, m.ID, ago.Seconds())
		return id
	}
	c := create(t, s, ada, bob, domain.StateActive, nil).ID
	old := deletedAgo(c, 31*days)
	recent := deletedAgo(c, 10*days)
	live := newAttachment(t, s, c, ada, "live.pdf")
	sendWith(t, s, pool, c, ada, live)
	exec(t, pool, "UPDATE messages SET created_at = now() - interval '60 days' WHERE has_attachments AND deleted_at IS NULL")

	reported := create(t, s, ada, newUser(t, pool, "Cy"), domain.StateActive, nil).ID
	held := deletedAgo(reported, 31*days)
	dateReport(t, pool, newReportAbout(t, s, reported, ada, nil), 40*days, -1)

	n, err := s.DeleteRetiredAttachments(ctx, time.Now().Add(-30*days), 100)
	if err != nil || n != 1 {
		t.Fatalf("DeleteRetiredAttachments = %d, %v; want 1", n, err)
	}
	for id, want := range map[string]int{old: 0, recent: 1, live: 1, held: 1} {
		var rows, files int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM message_attachments WHERE file_id = $1),
		                                     (SELECT count(*) FROM stored_files WHERE id = $1)`, id).Scan(&rows, &files); err != nil {
			t.Fatal(err)
		}
		if rows != want || files != want {
			t.Errorf("attachment %s: %d rows and %d stored files, want %d", id, rows, files, want)
		}
	}
	var queued int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM storage_deletions WHERE object_key LIKE '%' || $1", old).Scan(&queued); err != nil || queued != 1 {
		t.Errorf("queued objects of the purged attachment = %d, %v", queued, err)
	}
}
