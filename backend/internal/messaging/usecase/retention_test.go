package usecase

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/messaging/domain"
)

// The fake keeps no reports, so it applies only the time rule; the report exceptions are SQL
// and tested on the database (adapter/postgres retention_test.go).
func (f *fakeStore) DeleteExpiredVersions(_ context.Context, cutoff time.Time, limit int) (int, error) {
	if f.failPurge != nil {
		return 0, f.failPurge
	}
	f.purgeCutoffs = append(f.purgeCutoffs, cutoff)
	n := 0
	f.versions = slices.DeleteFunc(f.versions, func(v domain.MessageVersion) bool {
		if n < limit && !v.ShownUntil.After(cutoff) {
			n++
			return true
		}
		return false
	})
	return n, nil
}

func (f *fakeStore) DeleteRetiredAttachments(_ context.Context, cutoff time.Time, limit int) (int, error) {
	if f.failPurge != nil {
		return 0, f.failPurge
	}
	f.purgeCutoffs = append(f.purgeCutoffs, cutoff)
	n := min(limit, f.retired)
	f.retired -= n
	return n, nil
}

// SRS 7: replaced texts go 30 days after they stopped being shown, batch by batch; the
// attachments of deleted messages are purged in the same pass with the same cutoff.
func TestPurgeHistory(t *testing.T) {
	h := newHarness()
	cutoff := h.now.Add(-HistoryRetention)
	v := func(id string, until time.Time) domain.MessageVersion {
		return domain.MessageVersion{MessageID: id, Body: "text", ShownFrom: until.Add(-time.Hour), ShownUntil: until, EndedBy: domain.EndedByEdit}
	}
	h.store.versions = []domain.MessageVersion{v("old", cutoff.Add(-time.Hour)), v("exactly", cutoff), v("young", cutoff.Add(time.Second))}
	for range purgeBatch {
		h.store.versions = append(h.store.versions, v("bulk", cutoff.Add(-48*time.Hour)))
	}
	h.store.retired = purgeBatch + 7
	versions, attachments, err := h.svc.PurgeHistory(t.Context())
	if err != nil || versions != purgeBatch+2 || attachments != purgeBatch+7 {
		t.Fatalf("PurgeHistory = %d, %d, %v; want %d, %d", versions, attachments, err, purgeBatch+2, purgeBatch+7)
	}
	if len(h.store.versions) != 1 || h.store.versions[0].MessageID != "young" {
		t.Errorf("kept %+v, want only the young version", h.store.versions)
	}
	for _, c := range h.store.purgeCutoffs {
		if !c.Equal(cutoff) {
			t.Errorf("cutoff %s, want %s (30 days before the clock)", c, cutoff)
		}
	}
	h.store.failPurge = errors.New("boom")
	if _, _, err := h.svc.PurgeHistory(t.Context()); !errors.Is(err, h.store.failPurge) {
		t.Errorf("PurgeHistory error = %v", err)
	}
}

// RunHistoryPurge makes one pass at once, and returns when its context is cancelled.
func TestRunHistoryPurge(t *testing.T) {
	h := newHarness()
	h.store.retired = 3
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	h.svc.RunHistoryPurge(ctx, time.Hour) // returns after the first pass
	if h.store.retired != 0 {
		t.Errorf("%d attachments left after the first pass", h.store.retired)
	}
}
