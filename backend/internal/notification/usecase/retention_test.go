package usecase

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/notification/domain"
)

func (s *fakeStore) DeleteOldRead(_ context.Context, cutoff time.Time, limit int) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	s.lastLim = limit
	n := 0
	s.rows = slices.DeleteFunc(s.rows, func(r *domain.Notification) bool {
		if n < limit && r.ReadAt != nil && !r.CreatedAt.After(cutoff) {
			n++
			return true
		}
		return false
	})
	return n, nil
}

// Decision 2026-11-02: read notifications go 90 days after they were created; unread ones and
// newer read ones stay. The purge loops until a batch comes back short.
func TestPurgeOldRead(t *testing.T) {
	store := newFakeStore()
	svc := New(store)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	read := now.Add(-time.Hour)
	add := func(id string, age time.Duration, isRead bool) {
		n := &domain.Notification{ID: id, RecipientID: "bob", Type: domain.TypeConnectionRequestReceived, CreatedAt: now.Add(-age)}
		if isRead {
			n.ReadAt = &read
		}
		store.rows = append(store.rows, n)
	}
	add("old-read", ReadRetention+time.Hour, true)
	add("exactly-90-days", ReadRetention, true)
	add("old-unread", ReadRetention+time.Hour, false)
	add("new-read", ReadRetention-time.Second, true)
	for i := range purgeBatch + 3 {
		add("bulk"+string(rune('a'+i%26))+string(rune('a'+i/26)), ReadRetention+48*time.Hour, true)
	}
	n, err := svc.PurgeOldRead(t.Context(), now)
	if err != nil || n != purgeBatch+5 {
		t.Fatalf("PurgeOldRead = %d, %v; want %d", n, err, purgeBatch+5)
	}
	var left []string
	for _, r := range store.rows {
		left = append(left, r.ID)
	}
	slices.Sort(left)
	if want := []string{"new-read", "old-unread"}; !slices.Equal(left, want) {
		t.Errorf("kept %v, want %v", left, want)
	}
	if n, err := svc.PurgeOldRead(t.Context(), now); n != 0 || err != nil {
		t.Errorf("second PurgeOldRead = %d, %v", n, err)
	}
	boom := errors.New("boom")
	store.err = boom
	if _, err := svc.PurgeOldRead(t.Context(), now); !errors.Is(err, boom) {
		t.Errorf("PurgeOldRead error = %v, want boom", err)
	}
}

// signalStore tells calls on its channel.
type signalStore struct {
	*fakeStore
	calls chan struct{}
}

func (s signalStore) DeleteOldRead(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	n, err := s.fakeStore.DeleteOldRead(ctx, cutoff, limit)
	select {
	case s.calls <- struct{}{}:
	default: // never block the loop
	}
	return n, err
}

// RunRetention runs at once and then every interval, logs a failure and stops with its
// context. The second call comes after the first pass logged.
func TestRunRetention(t *testing.T) {
	store := signalStore{newFakeStore(), make(chan struct{}, 4)}
	store.err = errors.New("db down")
	var logs bytes.Buffer
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		New(store).RunRetention(ctx, 10*time.Millisecond, time.Now, slog.New(slog.NewTextHandler(&logs, nil)))
		close(done)
	}()
	for range 2 {
		select {
		case <-store.calls:
		case <-time.After(5 * time.Second):
			t.Fatal("RunRetention did not run")
		}
	}
	cancel()
	<-done
	if !bytes.Contains(logs.Bytes(), []byte("purge of old read notifications failed")) {
		t.Errorf("log = %q", logs.String())
	}
}
