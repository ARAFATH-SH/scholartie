package usecase

import (
	"context"
	"log/slog"
	"time"
)

// NFR-8.4: at most MailsPerAddress verification and password reset emails to one address,
// and MailsPerSender asked for from one client address, in each MailWindow. The first
// verification email of a registration is not counted: registration is limited per address
// already (NFR-8.3) and makes a new account each time.
const (
	MailsPerAddress = 3
	MailsPerSender  = 10
	MailWindow      = time.Hour
)

// mayMail counts an email to the address to, asked for from the client address from (empty
// when unknown), and reports whether it may be sent. The sender is counted first, so a
// sender over its limit does not use up the target's. Over a limit the caller sends nothing
// and answers as if it had sent, so the reply never shows whether an address is registered
// (FR-1.5, FR-2.4). When the counter fails, the email goes (fail open), as the login lockout.
func (s *Service) mayMail(ctx context.Context, kind, to, from string) bool {
	if s.cfg.Mails == nil {
		return true
	}
	if from != "" {
		n, _, err := s.cfg.Mails.Hit(ctx, "from:"+from, MailWindow)
		if err != nil {
			s.logger.WarnContext(ctx, "mail limit unavailable, email sent", slog.String("error", err.Error()))
			return true
		}
		if n > MailsPerSender {
			s.logger.InfoContext(ctx, kind+" email not sent: sender over its hourly limit")
			return false
		}
	}
	n, _, err := s.cfg.Mails.Hit(ctx, "to:"+to, MailWindow)
	if err != nil {
		s.logger.WarnContext(ctx, "mail limit unavailable, email sent", slog.String("error", err.Error()))
		return true
	}
	if n > MailsPerAddress {
		s.logger.InfoContext(ctx, kind+" email not sent: address over its hourly limit")
		return false
	}
	return true
}
