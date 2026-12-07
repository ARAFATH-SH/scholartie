package main

import (
	"context"
	"sync"
	"time"
)

// unreadWindow is how long unread.changed waits for more changes to the same user's counts
// (decision 2026-11-09; slice 29.4). A burst in a busy group, or a message that changes the
// sender's and every member's counts, costs one count per user per window, counted after the
// request has answered instead of inside it.
const unreadWindow = 250 * time.Millisecond

// unreadCoalescer runs send for a user at most once per window, a window after the first
// change, so the count it reads includes every change committed in the window. The user's
// mark is cleared before send runs, so a change during the count schedules another.
type unreadCoalescer struct {
	window  time.Duration
	after   func(time.Duration, func()) // time.AfterFunc; tests run it by hand
	send    func(ctx context.Context, userID string)
	mu      sync.Mutex
	pending map[string]bool
}

func newUnreadCoalescer(window time.Duration, send func(context.Context, string)) *unreadCoalescer {
	return &unreadCoalescer{window: window, send: send, pending: map[string]bool{},
		after: func(d time.Duration, f func()) { time.AfterFunc(d, f) }}
}

// Notify asks for userID's counts to be sent. ctx gives the send its values (the request ID
// for the log), not its deadline: the request has usually ended by then.
func (c *unreadCoalescer) Notify(ctx context.Context, userID string) {
	c.mu.Lock()
	if c.pending[userID] {
		c.mu.Unlock()
		return
	}
	c.pending[userID] = true
	c.mu.Unlock()
	bg := context.WithoutCancel(ctx)
	c.after(c.window, func() {
		c.mu.Lock()
		delete(c.pending, userID)
		c.mu.Unlock()
		c.send(bg, userID)
	})
}
