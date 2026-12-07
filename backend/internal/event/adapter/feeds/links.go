package feeds

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/event/domain"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/safehttp"
)

// Defaults of a link check.
const (
	DefaultLinkTimeout = 5 * time.Second
	maxRedirects       = 5
	maxProbeBytes      = 64 << 10
)

// LinkConfig sets up a LinkChecker.
type LinkConfig struct {
	Contact string
	Timeout time.Duration
	// AllowPrivate lets checks reach loopback and private addresses: tests only.
	AllowPrivate bool
	// Now is the clock of a check's time; nil means time.Now.
	Now func() time.Time
}

// Links checks that a journal homepage answers over https (docs/decisions.md, 2026-11-24):
// a HEAD request (a GET when HEAD is not allowed) with a short timeout, at most 5 redirects
// that all stay https, only to port 443 on a public address (safehttp's address rules).
type Links struct {
	http      *http.Client
	userAgent string
	now       func() time.Time
}

var _ domain.LinkChecker = (*Links)(nil)

// errNotHTTPS: a redirect left https.
var errNotHTTPS = errors.New("redirect away from https")

// errPrivate: the address is not on the public internet, or the port is not https's.
var errPrivate = errors.New("address is not public")

// dialAllowed says whether a check may connect to address: https's port 443 on an address
// safehttp allows (public unicast only: no private, loopback, link-local, metadata,
// documentation, benchmarking, reserved, NAT64 or 6to4 address that leads to one; slice 29.3).
func dialAllowed(address string) bool {
	ap, err := netip.ParseAddrPort(address)
	return err == nil && ap.Port() == 443 && safehttp.AddrAllowed(ap.Addr())
}

// NewLinks returns a LinkChecker.
func NewLinks(cfg LinkConfig) *Links {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultLinkTimeout
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	dialer := &net.Dialer{Timeout: timeout}
	if !cfg.AllowPrivate {
		// Checked on the address actually dialled, after DNS: a name that resolves to a
		// private address is refused too.
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			if !dialAllowed(address) {
				return errPrivate
			}
			return nil
		}
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		MaxIdleConnsPerHost:   1,
		IdleConnTimeout:       30 * time.Second,
		Proxy:                 nil,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return http.ErrUseLastResponse
			}
			if req.URL.Scheme != "https" {
				return errNotHTTPS
			}
			return nil
		},
	}
	return &Links{http: client, userAgent: UserAgent(cfg.Contact), now: cfg.Now}
}

// Check asks for u. It is OK when an answer comes over https and says the page exists: any
// status below 500 except 404 and 410 (many publishers answer 403 to anything but a
// browser, and the page is still there for a person). A timeout, a TLS failure, a redirect
// away from https or too many redirects is not OK.
func (l *Links) Check(ctx context.Context, u string) domain.LinkCheck {
	out := domain.LinkCheck{CheckedAt: l.now()}
	if !strings.HasPrefix(u, "https://") {
		return out
	}
	status, err := l.request(ctx, http.MethodHead, u)
	if err == nil && (status == http.StatusMethodNotAllowed || status == http.StatusNotImplemented) {
		status, err = l.request(ctx, http.MethodGet, u)
	}
	if err != nil {
		return out
	}
	out.FinalStatus = status
	out.OK = status < 500 && status != http.StatusNotFound && status != http.StatusGone &&
		status != http.StatusMovedPermanently && status != http.StatusFound &&
		status != http.StatusSeeOther && status != http.StatusTemporaryRedirect && status != http.StatusPermanentRedirect
	return out
}

func (l *Links) request(ctx context.Context, method, u string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", l.userAgent)
	req.Header.Set("Accept", "text/html,*/*;q=0.8")
	resp, err := l.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxProbeBytes))
	if resp.Request != nil && resp.Request.URL.Scheme != "https" {
		return 0, errNotHTTPS
	}
	return resp.StatusCode, nil
}
