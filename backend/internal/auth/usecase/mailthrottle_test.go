package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// fakeMailCounter counts in memory per key, with one window that the test ends by hand.
type fakeMailCounter struct {
	counts map[string]int
	err    error
}

func (c *fakeMailCounter) Hit(_ context.Context, key string, _ time.Duration) (int, time.Duration, error) {
	if c.err != nil {
		return 0, 0, c.err
	}
	c.counts[key]++
	return c.counts[key], time.Hour, nil
}

// throttledEnv is newEnv with the NFR-8.4 mail counter.
func throttledEnv() (*env, *fakeMailCounter) {
	e := newEnv()
	counter := &fakeMailCounter{counts: map[string]int{}}
	logger := slog.New(slog.NewTextHandler(e.logs, nil))
	e.svc = New(e.store, e.hasher, e.mailer, fakeSigner{}, e.attempts,
		Config{AppBaseURL: "https://rs.example/", Mails: counter}, e.clock.now, logger)
	return e, counter
}

// NFR-8.4: at most 3 verification emails to one address an hour; the 4th request answers
// the same and sends nothing, and the last link sent keeps working.
func TestResendVerificationMailLimitPerAddress(t *testing.T) {
	e, counter := throttledEnv()
	registered(t, e, "ada@example.org") // the registration's own email is not counted
	for i := range MailsPerAddress {
		if err := e.svc.ResendVerification(context.Background(), "ada@example.org", "198.51.100.1"); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	if got := len(e.mailer.sent); got != 1+MailsPerAddress {
		t.Fatalf("sent %d, want %d", got, 1+MailsPerAddress)
	}
	last := tokenFromLink(e.mailer.sent[len(e.mailer.sent)-1].Link)

	// From another sender too: the limit is the target's.
	if err := e.svc.ResendVerification(context.Background(), "ADA@example.org", "198.51.100.2"); err != nil {
		t.Fatalf("over the limit: error = %v, want nil (the same answer)", err)
	}
	if got := len(e.mailer.sent); got != 1+MailsPerAddress {
		t.Errorf("over the limit: sent %d, want still %d", got, 1+MailsPerAddress)
	}
	if err := e.svc.VerifyEmail(context.Background(), last); err != nil {
		t.Errorf("the last link sent stopped working: %v", err)
	}
	if counter.counts["to:ada@example.org"] != MailsPerAddress+1 {
		t.Errorf("counts = %v; want the normalized address counted", counter.counts)
	}
	if strings.Contains(e.logs.String(), "ada@example.org") {
		t.Errorf("the log names the address:\n%s", e.logs)
	}
}

// NFR-8.4: at most 3 reset emails to one address an hour, with the FR-2.4 answer.
func TestRequestPasswordResetMailLimitPerAddress(t *testing.T) {
	e, _ := throttledEnv()
	verifiedUser(t, e, "ada@example.org")
	for i := range MailsPerAddress + 2 {
		if err := e.svc.RequestPasswordReset(context.Background(), "ada@example.org", ""); err != nil {
			t.Fatalf("request %d: error = %v, want nil", i+1, err)
		}
	}
	if got := len(e.mailer.resets); got != MailsPerAddress {
		t.Errorf("sent %d reset emails, want %d", got, MailsPerAddress)
	}
	// The last link sent still works: a refused request makes no new token.
	last := tokenFromLink(e.mailer.resets[len(e.mailer.resets)-1].Link)
	if err := e.svc.ResetPassword(context.Background(), last, "new-password1"); err != nil {
		t.Errorf("the last link sent stopped working: %v", err)
	}
}

// NFR-8.4: one client address may ask for at most 10 emails an hour, whatever the targets,
// and over that the target's own count is not used up.
func TestMailLimitPerSender(t *testing.T) {
	e, counter := throttledEnv()
	var targets []string
	for i := range MailsPerSender + 1 {
		email := "user" + string(rune('a'+i)) + "@example.org"
		verifiedUser(t, e, email)
		targets = append(targets, email)
	}
	for _, email := range targets {
		if err := e.svc.RequestPasswordReset(context.Background(), email, "198.51.100.1"); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(e.mailer.resets); got != MailsPerSender {
		t.Fatalf("sent %d, want %d", got, MailsPerSender)
	}
	lastTarget := targets[len(targets)-1]
	if counter.counts["to:"+lastTarget] != 0 {
		t.Errorf("the refused request used up the target's count: %v", counter.counts)
	}
	// Another sender may still mail that address.
	if err := e.svc.RequestPasswordReset(context.Background(), lastTarget, "198.51.100.9"); err != nil {
		t.Fatal(err)
	}
	if got := len(e.mailer.resets); got != MailsPerSender+1 {
		t.Errorf("another sender: sent %d, want %d", got, MailsPerSender+1)
	}
}

// Unknown and verified addresses send nothing and count nothing.
func TestMailLimitCountsOnlyEmailsThatGo(t *testing.T) {
	e, counter := throttledEnv()
	verifiedUser(t, e, "ada@example.org")
	_ = e.svc.ResendVerification(context.Background(), "ada@example.org", "198.51.100.1") // verified
	_ = e.svc.ResendVerification(context.Background(), "nobody@example.org", "198.51.100.1")
	_ = e.svc.RequestPasswordReset(context.Background(), "nobody@example.org", "198.51.100.1")
	if len(counter.counts) != 0 {
		t.Errorf("counts = %v, want none", counter.counts)
	}
}

// A counter that fails lets the email go (fail open) and logs why.
func TestMailLimitFailsOpen(t *testing.T) {
	e, counter := throttledEnv()
	verifiedUser(t, e, "ada@example.org")
	counter.err = errors.New("redis down")
	if err := e.svc.RequestPasswordReset(context.Background(), "ada@example.org", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	if len(e.mailer.resets) != 1 {
		t.Errorf("sent %d, want 1", len(e.mailer.resets))
	}
	if !strings.Contains(e.logs.String(), "mail limit unavailable") {
		t.Errorf("not logged:\n%s", e.logs)
	}
}
