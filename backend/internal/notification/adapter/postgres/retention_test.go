//go:build integration

package postgres

import (
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/testenv"
)

// Decision 2026-11-02: read notifications created 90 days ago or more are deleted, oldest
// first and a batch at a time; unread ones and newer read ones stay.
func TestDeleteOldRead(t *testing.T) {
	pool := testenv.DB(t)
	ctx := t.Context()
	s := NewStore(pool)
	var user string
	if err := pool.QueryRow(ctx, "INSERT INTO users (email, password_hash, email_verified_at) VALUES ($1, 'hash', now()) RETURNING id",
		testenv.Email(t)).Scan(&user); err != nil {
		t.Fatal(err)
	}
	put := func(ageDays int, read bool) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO notifications (user_id, type, entity_id, created_at, read_at)
			VALUES ($1, 'account_warning', gen_random_uuid(), now() - make_interval(days => $2), CASE WHEN $3 THEN now() END)
			RETURNING id`, user, ageDays, read).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	oldest, old := put(120, true), put(91, true)
	oldUnread, recentRead, recentUnread := put(91, false), put(89, true), put(1, false)

	cutoff := time.Now().Add(-90 * 24 * time.Hour)
	n, err := s.DeleteOldRead(ctx, cutoff, 1)
	if err != nil || n != 1 {
		t.Fatalf("DeleteOldRead(limit 1) = %d, %v", n, err)
	}
	exists := func(id string) bool {
		var ok bool
		if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM notifications WHERE id = $1)", id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if exists(oldest) || !exists(old) {
		t.Error("the first batch of one did not take the oldest")
	}
	if n, err := s.DeleteOldRead(ctx, cutoff, 100); err != nil || n != 1 {
		t.Fatalf("DeleteOldRead = %d, %v; want 1", n, err)
	}
	for id, want := range map[string]bool{old: false, oldUnread: true, recentRead: true, recentUnread: true} {
		if exists(id) != want {
			t.Errorf("notification %s exists = %v, want %v", id, !want, want)
		}
	}
}
