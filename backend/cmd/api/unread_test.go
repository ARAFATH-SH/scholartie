package main

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
)

// Decision 2026-11-09: unread.changed is sent once per user per window, after the window, and a
// change after the mark is cleared schedules another.
func TestUnreadCoalescer(t *testing.T) {
	var (
		mu      sync.Mutex
		sent    []string
		waiting []func()
		delays  []time.Duration
	)
	c := newUnreadCoalescer(unreadWindow, func(_ context.Context, userID string) {
		mu.Lock()
		sent = append(sent, userID)
		mu.Unlock()
	})
	c.after = func(d time.Duration, f func()) { delays = append(delays, d); waiting = append(waiting, f) }
	ctx, cancel := context.WithCancel(t.Context())
	for range 49 {
		c.Notify(ctx, "ada")
	}
	c.Notify(ctx, "bob")
	cancel() // the request ends before the window does
	if len(waiting) != 2 || len(sent) != 0 {
		t.Fatalf("scheduled %d sends and sent %v; want 2 scheduled, none sent yet", len(waiting), sent)
	}
	for _, d := range delays {
		if d != unreadWindow {
			t.Errorf("delay %s, want %s", d, unreadWindow)
		}
	}
	waiting[0]()
	c.Notify(ctx, "ada") // after ada's send: a new window
	waiting[1]()
	if len(waiting) != 3 {
		t.Fatalf("a change after the send scheduled %d windows in all, want 3", len(waiting))
	}
	waiting[2]()
	if want := []string{"ada", "bob", "ada"}; !slices.Equal(sent, want) {
		t.Errorf("sent %v, want %v", sent, want)
	}
}

// The send's context keeps the request's values but not its cancellation.
func TestUnreadCoalescerContext(t *testing.T) {
	type key struct{}
	got := make(chan context.Context, 1)
	c := newUnreadCoalescer(time.Millisecond, func(ctx context.Context, _ string) { got <- ctx })
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), key{}, "req-1"))
	c.Notify(ctx, "ada")
	cancel()
	select {
	case sctx := <-got:
		if sctx.Err() != nil || sctx.Value(key{}) != "req-1" {
			t.Errorf("send context: err %v, value %v", sctx.Err(), sctx.Value(key{}))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("never sent")
	}
}
