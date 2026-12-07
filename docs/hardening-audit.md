# Hardening audit (slice 29, chunk 29.1)

Audit of 6 December 2026, branch `slice-29-hardening` at commit `c9b1da0` (clean tree).
Nothing was changed in this chunk except this file. Every number below was measured on that
date on the development laptop; the commands to reproduce each are given with it.

**Status updates.** Fixes made later are marked inline where the audit names the problem:
**29.2:** for chunk 29.2 (tests and coverage, 6 December 2026), **29.3:** for chunk 29.3
(security, 6 December 2026). The audit's own text and numbers are left as they were measured.

Sources read: `docs/SRS.md`, `docs/decisions.md`, `docs/evaluation.md`, `docs/openapi.yaml`, the
code, the tests and the CI workflows. Checks run: Go unit and integration tests with coverage,
frontend (Jest), sync (`node:test`) and compile worker coverage, `make lint`, `make test-db`,
`make test-ai`, `govulncheck`, `npm audit`, `pip-audit`, and read-only queries on the development
database and the GitHub API.

## Summary

- **Requirements:** 171 IDs in the SRS (122 FR, 30 AI, 19 NFR). 159 are done (one of them by
  design, with no test), 6 partial and 6 not started. Every functional and AI Must is built,
  except FR-17.1's production setup and FR-17.8, which waits for outside sign-in. The other Must
  gaps are about deployment and operations: HTTPS (NFR-5), branch protection (NFR-7),
  encryption at rest and retention (NFR-13) and backups (NFR-14).
- **A live bug found:** the `messages_body_trimmed` CHECK (migration 000015) refuses every message
  whose text starts or ends with the letter "v" ("v2 is ready", "see you in Nov"), because
  PostgreSQL reads `\v` in `E' \t\n\r\f\v'` as the letter `v`. Recorded as "found, not fixed" in
  decisions.md on 2026-11-08 and still present (checked on the test database:
  `btrim('Nov', E' \t\n\r\f\v')` gives `No`). It breaks FR-16.1 for ordinary text.
  **29.2: fixed** by migration 000049 (decisions.md 2026-12-06).
- **Coverage (NFR-11.2, 70% of lines):** met. Business logic (the 30 `usecase` and `domain`
  packages): **88.6%** of statements with unit and integration tests, **76.5%** with unit tests
  alone. Weakest: the feed and its attachments (`social/usecase`, 31.5% by unit tests) and the
  venue import (`event/usecase/sync.go`, 17.4% by unit tests). CI does not measure it.
  **29.2:** 88.3% by unit tests and 90.3% with integration tests; CI measures both and fails under
  70% (`make cover`, `make cover-integration`; section 2).
- **Security:** access control is consistently enforced and well tested. Gaps: no rate limit
  per address on register, login and reset (NFR-8.3, and reset and resend mail can be sent to
  any address without limit), no security headers on the web pages, no default size cap on JSON
  bodies, 13 reachable Go standard library vulnerabilities (fixed in Go 1.26.9), one moderate
  Next.js advisory set in a production dependency, no vulnerability scan in CI, and `main` is
  not protected.
  **29.3:** all closed except branch protection (the owner's action in GitHub): per-address
  limits and a mail limit (NFR-8.4, new), headers on every page and API answer, a 1 MiB body
  cap, Go 1.26.11, Next.js 16.4.6, scans in CI and Dependabot (section 6, chunk 29.3).
- **Capacity:** every NFR-1 number is one client calling the usecase in sequence; no test puts
  many users on the HTTP API at once. NFR-12 is measured against a fake API.
- **Open items:** Bangla search (P@10 0.670 against 0.925 English), venue coverage (114 open
  deadline venues, 13 of 20 fields with none), the language model provider and its free tier
  (SRS 8.2), hosting, the retention jobs promised for "slice 29A", Bangla compiles.

## 1. Requirements status

Status: **done** (built, and a test or measurement exists), **partial** (built in part, or built
but a required part is missing or unverifiable here), **not started**, **deferred by decision**.
No requirement is deferred by a recorded decision; FR-17.5 to FR-17.8 are "planned, not
scheduled" in the SRS itself. "Implemented" names the main files (paths under `backend/` unless
they start with `web:` for `frontend/src/`, or name another folder); "Tested" names the main
tests. The mapping was built by searching code and tests for each ID
(`git grep` with a word boundary) and checking the results by hand; a test that does not cite
its ID was found by name.

**Counts**

| Priority | Done | Partial | Not started | Total |
| --- | ---: | ---: | ---: | ---: |
| Must | 109 (one by design) | 4 | 2 (NFR-14, FR-17.8) | 115 (**29.4:** NFR-14 partial: 109 done, 5 partial, 1 not started) |
| Should | 47 | 1 (NFR-12) | 4 (FR-17.5, 17.6, 17.7, NFR-8.3) | 52 (**29.3:** NFR-8.3 done; NFR-8.4 added, done: 49 of 53. **29.4:** NFR-12 done: 50 of 53; FR-17.5 to 17.7 not started, proposed as slice 30A) |
| Could | 3 | 1 (FR-15.4) | 0 | 4 (**29.4:** FR-15.4 done in the API: 4 of 4) |
| **All** | **159** | **6** | **6** | **171** |

**Must items not done**

| ID | Status | What is missing |
| --- | --- | --- |
| NFR-5 | partial | HTTPS. Hashing is done (Argon2id, SHA-256 of every token). No reverse proxy, TLS or HSTS configuration exists in the repository (hosting is open, SRS 8.2); cookies are `Secure` only when `APP_BASE_URL` is https **Slice 6 (2026-12-08):** Caddy ends TLS for every page, the API, both WebSockets and storage with Let's Encrypt certificates and redirects http (`deploy/Caddyfile`); `APP_BASE_URL` is https, so cookies are `Secure` and HSTS is sent; `make prod-check` checks HSTS and the redirect. Live certificate not verified until the server runs |
| NFR-7 | partial | `main` has no branch protection and no ruleset (GitHub API, 6 Dec 2026; the repository is public), so CI does not stop a merge. Firefox is never tested: the browser scripts use Playwright's Chromium only **29.4:** Firefox done: the three browser scripts take `E2E_BROWSER=firefox` and passed in Chrome 154 and Firefox 157; CI job `e2e` runs both nightly and by hand. Branch protection is still the owner's action |
| NFR-13 | partial | Encryption at rest is left to the host and not configured or checked here (no server-side encryption setting on the bucket); the SRS 7 retention of message versions ("purge job: slice 29A") is not built, so old versions are kept for ever **29.4:** the message-version purge is built (hourly, with deleted messages' attachments and the report rule); encryption at rest still depends on hosting **Slice 6 (2026-12-08):** at rest: Oracle Cloud's default AES-256 volume encryption (database, bucket, backups), off-site copies through rclone `crypt`; the bucket stays private behind an app key limited to it (`docs/decisions.md`). The message-version purge is still open |
| NFR-14 | not started | No backup job, script, restore test or document **29.4: partial:** `make backup` and `make restore-test` built and run (128 MB, restored in 17 s, every table count matched); daily and monthly scheduling and the off-site copy wait for hosting (`docs/deploy.md`, Backups) **Slice 6 (2026-12-08):** scheduled on the server: `scholartie-backup.timer` daily (7 daily, 12 monthly kept), `scholartie-restore-test.timer` monthly, a backup before every deploy's migrations, an optional encrypted off-site copy (rclone); `make prod-check` runs backup and restore-test against the production compose. Off-site copy needs the owner's `rclone config` |
| FR-17.1 | partial | The code is ready (`SMTP_TLS`, production refuses `none`, `docs/email-delivery.md`); no provider is chosen (SRS 8.2) and no domain has SPF, DKIM and DMARC |
| FR-17.8 | not started | Nothing to enforce until FR-17.5 or FR-17.6 exists |

**Open Should and Could items**

| ID | Priority | Status | What is missing |
| --- | --- | --- | --- |
| NFR-8.3 | Should | not started | 10 requests a minute per address on register, login and reset. **29.3: done** |
| NFR-12 | Should | partial | Measured with a fake API (`make sync-load`); the real API and PostgreSQL under 40 editors are not **29.4: done:** `make sync-load real=1` against the real API, PostgreSQL and sync server: update p95 5 ms, save max 4.28 s, nothing lost (`docs/performance.md`) |
| FR-17.5 | Should | not started | Google sign-in. **SRS conflict:** SRS 8.1 still lists "Login through Google or ORCID" as out of scope for 1.0, while FR-17.5 and FR-17.6 are Should. Needs a decision before any work. **29.2: conflict settled**: 8.1 no longer lists it (decisions.md 2026-12-06); still not started |
| FR-17.6 | Should | not started | ORCID sign-in (same conflict) |
| FR-17.7 | Should | not started | ORCID profile import (needs FR-17.6) |
| FR-15.4 | Could | partial | `GET /admin/ai/embeddings` shows queued and failed embedding jobs; there are no compile job counts and no "last 24 hours" window **29.4: done (API):** hourly tallies (migration 000051) give `compilesLast24h` and each owner type's `succeededLast24h` and `failedLast24h`; like the rest of AI-1.6 there is no admin page for them |

**Every requirement**

| ID | Priority | Status | Implemented | Tested | Missing or notes |
| --- | --- | --- | --- | --- | --- |
| FR-1.1 | Must | done | `internal/auth/usecase/register.go`, `internal/auth/adapter/http/handler.go` | `TestRegisterSuccess` | — |
| FR-1.2 | Must | done | `internal/auth/adapter/http/handler.go`, `internal/auth/usecase/password.go` | `TestRegisterRefused`, `TestRegisterDuplicateEmailInAnotherCase` | — |
| FR-1.3 | Must | done | `web: features/auth/api.ts`, `internal/auth/adapter/http/handler.go` | `TestVerifyEmail`, `TestVerifyEmailMarksTokenUsed` | — |
| FR-1.4 | Must | done | `internal/auth/adapter/http/handler.go`, `internal/auth/domain/auth.go` | `TestLoginRefused`, `role_test.go` | — |
| FR-1.5 | Should | done | `web: features/auth/resend-form.tsx`, `internal/auth/adapter/http/handler.go` | `TestResendVerification*` (5) | — |
| FR-2.1 | Must | done | `internal/auth/adapter/http/handler.go`, `internal/auth/domain/auth.go` | `TestLoginSuccess`, `accesstoken_test.go` | — |
| FR-2.2 | Must | done | `internal/auth/adapter/http/handler.go`, `internal/auth/domain/auth.go` | `TestLogoutEndsOnlyThatDevice`, `TestLogoutThenRefreshIsRefused` | — |
| FR-2.3 | Must | done | `internal/auth/usecase/reset.go`, `internal/auth/adapter/http/handler.go` | `TestResetPasswordWorksOnce`, `TestResetPasswordExpiry` | — |
| FR-2.4 | Should | done | `internal/auth/adapter/http/handler.go`, `internal/auth/usecase/reset.go` | `TestRequestPasswordResetFailuresLookTheSame` | — |
| FR-2.5 | Must | done | `internal/auth/adapter/http/handler.go`, `internal/auth/domain/ports.go` | `TestResetPasswordRevokesAllSessions`, `TestChangePasswordRevokesOtherSessions` | — |
| FR-2.6 | Should | done | `internal/auth/adapter/http/handler.go`, `internal/auth/domain/auth.go` | `TestChangePassword*` (9) | — |
| FR-2.7 | Should | done | `internal/auth/adapter/http/handler.go`, `internal/auth/usecase/login.go` | `lockout_test.go` (8 tests) | — |
| FR-2.8 | Must | done | `internal/auth/usecase/delete.go`, `internal/auth/adapter/http/handler.go` | `internal/messaging/adapter/postgres/attachments_test.go`, `cmd/api/main_test.go` | — |
| FR-2.9 | Must | done | `internal/auth/adapter/http/handler.go`, `internal/auth/usecase/delete.go` | `cmd/api/project_membership_integration_test.go`, `cmd/api/projects_integration_test.go` | — |
| FR-3.1 | Must | done | `internal/platform/authz/authz.go`, `internal/platform/httpserver/router.go` | `TestEveryRouteRequiresLoginUnlessPublic` | — |
| FR-3.2 | Must | done | `cmd/api/handlers.go`, `cmd/api/projects.go` | `authz` (100% covered), `*RoutesAreGuarded`, role tests per module | — |
| FR-3.3 | Must | done | `internal/platform/httpx/authz.go`, `internal/auth/adapter/http/handler.go` | `TestGuardPlatformRefusesUnknownRoute`, `forbiddenBody` checks | — |
| FR-3.4 | Should | done | `internal/auth/domain/auth.go`, `internal/auth/adapter/http/handler.go` | `cmd/api/moderation_integration_test.go`, `internal/auth/adapter/postgres/store_test.go` | — |
| FR-17.1 | Must | partial | `internal/platform/config/config.go`, `cmd/api/main.go` | `internal/platform/config/config_test.go`, `internal/auth/adapter/smtp/mailer_tls_test.go` | Code ready (`SMTP_TLS`, production refuses `none`, `docs/email-delivery.md`); no provider chosen (SRS 8.2) and no SPF/DKIM/DMARC on a real domain |
| FR-17.2 | Should | done | `Makefile`, `cmd/api/main.go` | `internal/auth/adapter/http/handler_test.go`, `internal/auth/usecase/emailtrust_test.go` | — |
| FR-17.3 | Must | done | `cmd/api/handlers.go`, `internal/platform/accesstoken/accesstoken.go` | `cmd/api/unverified_test.go`, `internal/platform/accesstoken/accesstoken_test.go` | — |
| FR-17.4 | Should | done | `cmd/api/main.go`, `internal/auth/domain/ports.go` | `cmd/api/purge_integration_test.go`, `internal/auth/usecase/emailtrust_test.go` | — |
| FR-17.5 | Should | not started | — | — | Planned, not scheduled (SRS 3.1). SRS 8.1 still lists "Login through Google or ORCID" as out of scope: the SRS contradicts itself. **29.2:** 8.1 no longer lists it |
| FR-17.6 | Should | not started | — | — | As FR-17.5 |
| FR-17.7 | Should | not started | — | — | As FR-17.5 |
| FR-17.8 | Must | not started (no outside sign-in yet) | — | — | Applies once FR-17.5 or FR-17.6 exists; nothing to join today |
| FR-17.9 | Must | done | `internal/auth/usecase/emailtrust.go`, `cmd/api/main.go` | `cmd/api/purge_integration_test.go`, `cmd/seeddev/main_test.go` | — |
| FR-4.1 | Must | done | `internal/profile/adapter/http/handler.go`, `internal/profile/usecase/service.go` | `cmd/api/profile_integration_test.go` | — |
| FR-4.2 | Must | done | `internal/profile/adapter/http/tags.go`, `internal/profile/adapter/postgres/queries.sql` | `cmd/api/projects_test.go`, `internal/profile/adapter/postgres/tags_test.go` | — |
| FR-4.3 | Should | done | `internal/profile/adapter/http/tags.go`, `internal/profile/adapter/postgres/queries.sql` | `internal/profile/adapter/postgres/tags_test.go` | — |
| FR-4.4 | Must | done | `internal/profile/adapter/http/education.go`, `web: features/profile/api.ts` | `internal/profile/adapter/postgres/education_test.go`, `cmd/api/profile_integration_test.go` | — |
| FR-4.5 | Must | done | `internal/profile/adapter/http/handler.go`, `internal/profile/usecase/service.go` | `internal/profile/adapter/http/handler_test.go`, `internal/profile/usecase/education_test.go` | — |
| FR-4.6 | Must | done | `internal/media/adapter/http/handler.go`, `web: features/profile/api.ts` | `cmd/api/media_integration_test.go`, `cmd/api/media_test.go` | — |
| FR-4.7 | Should | done | `internal/profile/domain/profile.go`, `internal/profile/usecase/contact.go` | `internal/profile/adapter/http/contact_test.go`, `internal/profile/adapter/http/handler_test.go` | — |
| FR-4.8 | Must | done | `internal/profile/domain/profile.go`, `internal/profile/adapter/http/experience.go` | `internal/profile/adapter/postgres/experience_test.go`, `internal/profile/adapter/http/experience_test.go` | — |
| FR-4.9 | Should | done | `internal/profile/adapter/http/languages.go`, `internal/profile/domain/profile.go` | `internal/profile/adapter/postgres/languages_test.go`, `internal/profile/adapter/http/languages_test.go` | — |
| FR-5.1 | Must | done | `internal/profile/adapter/http/publications.go`, `internal/profile/domain/profile.go` | `cmd/api/publication_integration_test.go`, `internal/profile/adapter/postgres/publications_test.go` | — |
| FR-5.2 | Must | done | `internal/profile/usecase/doi.go`, `internal/platform/config/config.go` | `cmd/api/media_integration_test.go`, `cmd/api/publication_doi_integration_test.go` | — |
| FR-5.3 | Must | done | `internal/profile/usecase/orcid.go`, `internal/profile/adapter/http/publications_orcid.go` | `internal/profile/adapter/postgres/orcid_test.go`, `cmd/api/media_integration_test.go` | — |
| FR-5.4 | Must | done | `internal/profile/usecase/publications.go`, `internal/profile/adapter/postgres/queries.sql` | `cmd/api/publication_doi_integration_test.go`, `cmd/api/publication_integration_test.go` | — |
| FR-5.5 | Must | done | `internal/profile/adapter/http/publications.go`, `internal/profile/domain/profile.go` | `cmd/api/publication_integration_test.go`, `internal/profile/adapter/http/handler_test.go` | — |
| FR-5.6 | Should | done | `web: features/profile/doi-tab.tsx`, `internal/profile/adapter/http/publications_doi.go` | `cmd/api/publication_doi_integration_test.go`, `cmd/api/publication_orcid_integration_test.go` | — |
| FR-5.7 | Must | done | `cmd/api/handlers.go`, `internal/profile/adapter/http/handler.go` | `cmd/api/publication_integration_test.go`, `internal/profile/adapter/postgres/publications_test.go` | — |
| FR-6.1 | Must | done | `internal/profile/usecase/search.go`, `web: components/app-shell/search-box.tsx` | `cmd/api/connection_status_integration_test.go`, `internal/profile/adapter/http/search_test.go` | — |
| FR-6.2 | Should | done | `internal/profile/adapter/http/search.go`, `internal/profile/adapter/postgres/hybrid.go` | `cmd/api/search_integration_test.go`, `internal/profile/adapter/postgres/search_test.go` | — |
| FR-6.3 | Should | done | `internal/profile/domain/search.go`, `internal/profile/usecase/search.go` | `internal/profile/adapter/postgres/search_test.go`, `internal/profile/adapter/http/search_test.go` | — |
| FR-7.1 | Must | done | `internal/social/adapter/http/handler.go`, `internal/social/usecase/service.go` | `cmd/api/connections_integration_test.go`, `internal/social/adapter/postgres/store_test.go` | — |
| FR-7.2 | Must | done | `internal/social/adapter/http/handler.go`, `internal/social/adapter/postgres/queries.sql` | `internal/social/usecase/service_test.go`, `internal/social/adapter/postgres/store_test.go` | — |
| FR-7.3 | Must | done | `internal/social/adapter/http/handler.go`, `internal/social/usecase/service.go` | `cmd/api/connections_integration_test.go`, `internal/social/adapter/postgres/store_test.go` | — |
| FR-7.4 | Must | done | `internal/social/usecase/service.go`, `internal/social/adapter/http/handler.go` | `cmd/api/connection_status_integration_test.go`, `cmd/api/connections_integration_test.go` | — |
| FR-7.5 | Should | done | `internal/social/adapter/http/handler.go`, `internal/social/usecase/service.go` | `cmd/api/connections_integration_test.go`, `internal/social/adapter/postgres/store_test.go` | — |
| FR-7.6 | Should | done | `internal/social/usecase/service.go`, `internal/social/adapter/http/handler.go` | `internal/social/usecase/service_test.go`, `cmd/api/connections_integration_test.go` | — |
| FR-8.1 | Must | done | `internal/social/usecase/feed.go`, `internal/social/domain/feed.go` | `cmd/api/feed_integration_test.go` | — |
| FR-8.2 | Must | done | `internal/social/usecase/feed.go`, `internal/social/adapter/http/feed.go` | `cmd/api/feed_integration_test.go`, `internal/social/usecase/feed_test.go` | — |
| FR-8.3 | Must | done | `internal/social/adapter/http/feed.go`, `internal/social/domain/feed.go` | `cmd/api/feed_integration_test.go`, `web: features/feed/post-card.test.tsx` | — |
| FR-8.4 | Must | done | `internal/social/usecase/feed.go`, `web: features/feed/api.ts` | `cmd/api/feed_integration_test.go`, `web: features/feed/post-card.test.tsx` | — |
| FR-8.5 | Must | done | `internal/social/adapter/http/feed.go`, `internal/social/usecase/feed.go` | `cmd/api/feed_integration_test.go`, `web: features/feed/post-card.test.tsx` | — |
| FR-8.6 | Should | done | `internal/social/adapter/postgres/queries.sql`, `web: features/feed/user-posts.tsx` | `cmd/api/feed_integration_test.go`, `web: features/feed/pages.test.tsx` | — |
| FR-8.7 | Should | done | `internal/social/adapter/http/attachments.go`, `internal/social/usecase/feed.go` | `cmd/api/postfiles_integration_test.go`, `cmd/api/media_integration_test.go` | — |
| FR-8.8 | Should | done | `cmd/api/postfiles.go`, `internal/media/usecase/posts.go` | `cmd/api/postfiles_integration_test.go`, `cmd/api/media_integration_test.go` | — |
| FR-9.1 | Must | done | `internal/notification/usecase/service.go`, `cmd/api/main.go` | `cmd/api/notifications_integration_test.go`, `internal/notification/usecase/service_test.go` | — |
| FR-9.2 | Must | done | `internal/notification/domain/notification.go`, `internal/project/domain/membership.go` | `cmd/api/project_membership_integration_test.go`, `internal/project/usecase/membership_test.go` | — |
| FR-9.3 | Must | done | `internal/notification/domain/notification.go`, `cmd/api/feed.go` | `cmd/api/feed_integration_test.go`, `internal/notification/usecase/service_test.go` | — |
| FR-9.4 | Should | done | `internal/notification/adapter/http/handler.go`, `internal/notification/usecase/service.go` | `cmd/api/notifications_integration_test.go`, `cmd/api/realtime_integration_test.go` | — |
| FR-9.5 | Must | done | `internal/notification/adapter/http/handler.go`, `internal/notification/usecase/service.go` | `internal/notification/usecase/service_test.go`, `internal/notification/adapter/postgres/store_test.go` | — |
| FR-9.6 | Must | done | `internal/notification/adapter/http/handler.go`, `internal/notification/usecase/service.go` | `cmd/api/notifications_integration_test.go`, `internal/notification/usecase/service_test.go` | — |
| FR-9.7 | Could | done | `internal/notification/domain/notification.go`, `cmd/api/feed.go` | `cmd/api/feed_integration_test.go`, `internal/notification/usecase/service_test.go` | — |
| FR-10.1 | Must | done | `sync/src/server.ts`, `internal/project/adapter/http/handler.go` | `cmd/api/projects_integration_test.go`, `cmd/api/collab_integration_test.go` | — |
| FR-10.2 | Must | done | `internal/assistant/domain/assistant.go`, `internal/assistant/usecase/service.go` | `cmd/api/assistant_integration_test.go`, `cmd/api/compile_integration_test.go` | — |
| FR-10.3 | Must | done | `internal/project/usecase/service.go`, `internal/project/adapter/http/handler.go` | `cmd/api/projects_integration_test.go`, `internal/project/adapter/postgres/store_test.go` | — |
| FR-10.4 | Should | done | `internal/project/adapter/postgres/queries.sql`, `internal/project/usecase/files.go` | `cmd/api/project_files_integration_test.go`, `internal/project/usecase/files_test.go` | — |
| FR-10.5 | Should | done | `internal/project/domain/membership.go`, `internal/project/adapter/http/membership.go` | `cmd/api/project_membership_integration_test.go`, `internal/project/adapter/postgres/membership_test.go` | — |
| FR-10.6 | Should | done | `internal/project/adapter/http/handler.go`, `internal/project/usecase/service.go` | `cmd/api/projects_integration_test.go`, `internal/project/adapter/postgres/store_test.go` | — |
| FR-11.1 | Must | done | `web: features/project/api.ts`, `internal/project/adapter/http/membership.go` | `internal/project/usecase/membership_test.go`, `cmd/api/project_membership_integration_test.go` | — |
| FR-11.2 | Must | done | `internal/project/adapter/http/membership.go`, `web: features/project/api.ts` | `internal/project/usecase/membership_test.go`, `cmd/api/project_membership_integration_test.go` | — |
| FR-11.3 | Should | done | `internal/project/adapter/http/membership.go`, `web: features/project/api.ts` | `internal/project/usecase/membership_test.go`, `web: features/project/membership/project-membership.test.tsx` | — |
| FR-11.4 | Must | done | `internal/project/adapter/http/membership.go`, `internal/project/usecase/membership.go` | `cmd/api/project_membership_integration_test.go`, `internal/project/usecase/membership_test.go` | — |
| FR-11.5 | Must | done | `internal/project/domain/membership.go`, `internal/project/adapter/http/membership.go` | `cmd/api/project_membership_integration_test.go`, `internal/project/usecase/membership_test.go` | — |
| FR-11.6 | Must | done | `internal/project/adapter/http/handler.go`, `internal/project/usecase/service.go` | `cmd/api/project_membership_integration_test.go`, `web: features/project/membership/my-membership.test.tsx` | — |
| FR-12.1 | Must | done | `internal/project/adapter/http/files.go`, `internal/project/usecase/files.go` | `cmd/api/project_files_integration_test.go` | — |
| FR-12.2 | Must | done | `internal/project/domain/files.go`, `cmd/api/main.go` | `cmd/api/project_files_integration_test.go`, `internal/project/usecase/files_test.go` | — |
| FR-12.3 | Must | done | `web: app/(workspace)/projects/[projectId]/workspace/page.tsx`, `web: features/project/workspace/editor/latex-editor.tsx` | `lazy-editor.test.tsx`, `latex-editor.test.tsx` (29.2) | Only `lazy-editor.test.tsx` covers the editor; no test of highlighting, undo/redo or find in `latex-editor.tsx`. **29.2:** `latex-editor.test.tsx` tests line numbers, highlighting, undo and redo, find and replace, Ctrl+S, go to line, fixes, read-only and wrap |
| FR-12.4 | Must | done | `internal/project/domain/collab.go`, `internal/project/usecase/collab.go` | `web: features/project/workspace/collab/session.test.ts`, `web: features/project/workspace/workspace-page.test.tsx` | — |
| FR-12.5 | Must | done | `frontend/scripts/e2e-collab.mjs`, `sync/src/server.ts` | `web: features/project/workspace/workspace-page.test.tsx`, `sync/test/access.test.ts` | — |
| FR-12.6 | Must | done | `cmd/api/handlers.go`, `internal/project/adapter/http/files.go` | `cmd/api/project_files_integration_test.go` | — |
| FR-12.7 | Must | done | `internal/project/usecase/collab.go`, `frontend/scripts/e2e-collab.mjs` | `cmd/api/collab_integration_test.go`, `web: features/project/workspace/collab/session.test.ts` | — |
| FR-12.8 | Should | done | `sync/src/server.ts`, `web: features/project/workspace/collab/fake-hub.ts` | `sync/test/access.test.ts`, `web: features/project/workspace/collab/session.test.ts` | — |
| FR-12.9 | Should | done | `web: features/project/workspace/collab/session.ts`, `sync/src/server.ts` | `web: features/project/workspace/collab/session.test.ts`, `web: features/project/workspace/workspace-page.test.tsx` | — |
| FR-13.1 | Must | done | `web: features/project/workspace/workspace-page.tsx`, `internal/compile/adapter/http/handler.go` | `cmd/api/compile_integration_test.go`, `compile/internal/sandbox/real_test.go` | pdfLaTeX cannot typeset Bangla (open item, decisions 2026-11-23) |
| FR-13.2 | Must | done | `internal/compile/adapter/http/handler.go`, `internal/compile/usecase/service.go` | `cmd/api/compile_integration_test.go`, `internal/compile/usecase/logparse_test.go` | — |
| FR-13.3 | Should | done | `web: features/project/workspace/compile/errors-panel.tsx`, `web: features/project/workspace/workspace-page.tsx` | `web: features/project/workspace/workspace-page.test.tsx` | — |
| FR-13.4 | Must | done | `internal/compile/domain/compile.go`, `internal/compile/adapter/http/handler.go` | `cmd/api/compile_integration_test.go`, `internal/compile/usecase/service_test.go` | — |
| FR-13.5 | Must | done | `compile/internal/sandbox/sandbox.go`, `Makefile` | `compile/internal/sandbox/real_test.go`, `cmd/api/compile_integration_test.go` | — |
| FR-13.6 | Must | done | `internal/compile/adapter/http/handler.go`, `internal/compile/domain/compile.go` | `cmd/api/compile_integration_test.go`, `web: features/project/workspace/workspace-page.test.tsx` | — |
| FR-13.7 | Could | done | `internal/project/domain/files.go`, `internal/project/usecase/compile.go` | `cmd/api/compile_integration_test.go`, `internal/project/usecase/compile_test.go` | — |
| FR-14.1 | Must | done | `internal/event/adapter/http/handler.go`, `internal/event/adapter/postgres/queries.sql` | `cmd/api/venues_integration_test.go`, `internal/event/adapter/postgres/store_test.go` | — |
| FR-14.2 | Must | done | `web: features/event/events-page.tsx`, `web: features/event/venue-filters.tsx` | `internal/event/adapter/postgres/store_test.go` | — |
| FR-14.3 | Must | done | `internal/event/adapter/http/handler.go`, `internal/event/domain/venue.go` | `internal/event/adapter/postgres/store_test.go`, `internal/event/usecase/sync_test.go` | — |
| FR-14.4 | Must | done | `internal/event/adapter/http/handler.go`, `internal/event/usecase/service.go` | `cmd/api/venues_integration_test.go` | — |
| FR-14.5 | Should | done | `internal/event/adapter/http/handler.go`, `internal/platform/config/config.go` | `cmd/api/venues_test.go`, `internal/event/adapter/postgres/sync_store_test.go` | — |
| FR-15.1 | Must | done | `internal/event/usecase/service.go`, `internal/event/adapter/http/handler.go` | `cmd/api/venues_integration_test.go`, `cmd/api/venues_test.go` | — |
| FR-15.2 | Must | done | `internal/social/adapter/http/feed.go`, `internal/social/domain/feed.go` | `cmd/api/feed_integration_test.go`, `cmd/api/postfiles_integration_test.go` | — |
| FR-15.3 | Should | done | `internal/auth/domain/auth.go`, `internal/moderation/adapter/http/handler.go` | `cmd/api/feed_integration_test.go`, `cmd/api/moderation_integration_test.go` | — |
| FR-15.4 | Could | partial | `internal/embedding` (`getEmbeddingStats`) | `TestAdminEmbeddingsEndToEnd` | `GET /admin/ai/embeddings` shows queued and failed embedding jobs; no compile job counts and no "last 24 hours" window **29.4: done (API):** `internal/compile/adapter/postgres/tally_test.go`, `TestClaimFinishReleaseRetry`, `TestAdminEmbeddingsEndToEnd`; no admin page (as AI-1.6) |
| FR-15.5 | Should | done | `internal/moderation/adapter/http/handler.go`, `internal/moderation/usecase/service.go` | `cmd/api/moderation_integration_test.go`, `internal/notification/adapter/http/handler_test.go` | — |
| FR-15.6 | Should | done | `internal/moderation/usecase/service.go`, `internal/messaging/domain/messaging.go` | `internal/moderation/usecase/service_test.go`, `cmd/api/moderation_integration_test.go` | — |
| FR-15.7 | Should | done | `internal/auth/domain/auth.go`, `internal/moderation/usecase/service.go` | `internal/auth/usecase/suspend_test.go`, `cmd/api/moderation_integration_test.go` | — |
| FR-15.8 | Should | done | `internal/moderation/usecase/service.go`, `internal/auth/adapter/smtp/mailer.go` | `cmd/api/moderation_integration_test.go`, `internal/moderation/usecase/service_test.go` | — |
| FR-15.9 | Should | done | `internal/moderation/usecase/service.go`, `cmd/api/handlers.go` | `cmd/api/moderation_integration_test.go` | — |
| FR-15.10 | Should | done | `internal/moderation/usecase/service.go`, `internal/auth/adapter/postgres/queries.sql` | `cmd/api/moderation_integration_test.go`, `cmd/api/feed_integration_test.go` | — |
| FR-15.11 | Should | done | `internal/project/adapter/http/handler.go`, `internal/project/adapter/postgres/queries.sql` | `cmd/api/projects_integration_test.go`, `internal/project/adapter/postgres/store_test.go` | — |
| FR-16.1 | Must | done | `internal/messaging/usecase/service.go`, `internal/messaging/adapter/http/handler.go` | `cmd/api/messaging_integration_test.go`, `cmd/api/realtime_integration_test.go`, `TestMessageTextAtItsEdges` (29.2) | **29.2:** the `\v` trim bug (Summary) fixed by migration 000049 |
| FR-16.2 | Must | done | `internal/messaging/adapter/http/handler.go`, `internal/messaging/usecase/service.go` | `cmd/api/messaging_integration_test.go`, `internal/messaging/usecase/service_test.go` | — |
| FR-16.3 | Must | done | `internal/messaging/adapter/http/handler.go`, `internal/messaging/usecase/service.go` | `cmd/api/groups_integration_test.go`, `cmd/api/messaging_integration_test.go` | — |
| FR-16.4 | Should | done | `internal/messaging/usecase/service.go`, `internal/realtime/usecase/hub.go` | `cmd/api/realtime_integration_test.go`, `internal/messaging/usecase/service_test.go` | — |
| FR-16.5 | Should | done | `internal/messaging/adapter/http/messages.go`, `web: features/messaging/message-list.tsx` | `cmd/api/message_edits_integration_test.go`, `internal/messaging/adapter/http/messages_test.go` | — |
| FR-16.6 | Should | done | `internal/messaging/usecase/groups.go`, `internal/messaging/adapter/http/groups.go` | `cmd/api/groups_integration_test.go`, `internal/messaging/adapter/http/groups_test.go` | — |
| FR-16.7 | Should | done | `cmd/api/main.go`, `internal/messaging/adapter/http/attachments.go` | `internal/messaging/usecase/attachments_test.go`, `cmd/api/attachments_integration_test.go` | — |
| FR-16.8 | Should | done | `internal/messaging/usecase/search.go`, `internal/platform/config/config.go` | `internal/messaging/usecase/search_test.go`, `cmd/api/message_search_integration_test.go` | — |
| FR-16.9 | Must | done | `internal/social/domain/social.go`, `internal/messaging/usecase/reports.go` | `internal/social/usecase/blocks_test.go`, `cmd/api/groups_integration_test.go` | — |
| FR-16.10 | Must | done | `internal/messaging/usecase/service.go`, `internal/platform/config/config.go` | `cmd/api/groups_integration_test.go`, `cmd/api/message_edits_integration_test.go` | — |
| FR-16.11 | Could | done | `cmd/api/digest.go`, `web: features/messaging/api.ts` | `cmd/api/digest_integration_test.go`, `cmd/api/media_integration_test.go` | — |
| AI-1.1 | Must | done | `internal/embedding/domain/embedding.go`, `ai/src/ai_service/document.py` | `ai/tests/test_document.py`, `cmd/api/embeddings_integration_test.go` | — |
| AI-1.2 | Must | done | `internal/embedding/domain/embedding.go` | `cmd/api/projects_integration_test.go`, `internal/embedding/adapter/postgres/store_test.go` | — |
| AI-1.3 | Must | done | `internal/embedding/domain/embedding.go`, `internal/embedding/adapter/postgres/queries.sql` | `internal/embedding/usecase/worker_test.go`, `internal/event/adapter/postgres/store_test.go` | — |
| AI-1.4 | Must | done | `internal/embedding/usecase/worker.go` | `cmd/api/embeddings_integration_test.go`, `internal/embedding/usecase/worker_test.go` | — |
| AI-1.5 | Must | done | `cmd/api/main.go`, `Makefile` | `cmd/api/embeddings_integration_test.go`, `internal/embedding/adapter/postgres/store_test.go` | — |
| AI-1.6 | Should | done | `ai/src/ai_service/config.py`, `cmd/api/handlers.go` | `cmd/api/media_integration_test.go`, `internal/embedding/adapter/postgres/store_test.go` | — |
| AI-2.1 | Must | done | `internal/recommendation/adapter/postgres/queries.sql`, `internal/recommendation/domain/recommendation.go` | `cmd/api/media_integration_test.go`, `cmd/api/project_membership_integration_test.go` | — |
| AI-2.2 | Must | done | `internal/recommendation/adapter/postgres/queries.sql`, `internal/recommendation/domain/recommendation.go` | `internal/platform/config/config_test.go`, `internal/recommendation/usecase/service_test.go` | — |
| AI-2.3 | Must | done | `cmd/recseval/projects.go`, `internal/recommendation/domain/recommendation.go` | `internal/recommendation/adapter/postgres/projects_test.go`, `cmd/api/project_matching_integration_test.go` | — |
| AI-2.4 | Must | done | `internal/recommendation/domain/recommendation.go`, `internal/recommendation/adapter/postgres/queries.sql` | `internal/recommendation/adapter/postgres/sql_test.go`, `internal/recommendation/adapter/postgres/projects_test.go` | — |
| AI-3.1 | Must | done | `cmd/recseval/projects.go`, `cmd/api/project_matching.go` | `internal/recommendation/adapter/postgres/projects_test.go`, `internal/recommendation/usecase/projects_test.go` | — |
| AI-4.1 | Must | done | `internal/recommendation/usecase/service.go`, `web: features/landing/faq.ts` | `internal/recommendation/usecase/service_test.go`, `cmd/api/recommendations_integration_test.go` | — |
| AI-4.2 | Must | done | `internal/recommendation/domain/recommendation.go`, `internal/recommendation/usecase/service.go` | `cmd/api/recommendations_integration_test.go`, `internal/recommendation/adapter/postgres/store_test.go` | — |
| AI-5.1 | Must | done | `cmd/api/main.go`, `internal/profile/adapter/postgres/hybrid.go` | `internal/project/usecase/search_test.go`, `cmd/api/project_matching_integration_test.go` | — |
| AI-5.2 | Must | done | `cmd/recseval/search.go`, `Makefile` | `cmd/api/search_integration_test.go`, `cmd/recseval/search_queries_test.go` | Bangla queries P@10 0.670 against 0.925 English (2026-12-06); open item |
| AI-5.3 | Should | done | `internal/social/adapter/postgres/queries.sql`, `internal/social/usecase/feed.go` | `cmd/api/feed_integration_test.go`, `internal/embedding/usecase/worker_test.go` | — |
| AI-5.4 | Should | done | `internal/profile/usecase/search.go`, `internal/project/usecase/search.go` | `cmd/api/search_integration_test.go`, `internal/profile/usecase/search_hybrid_test.go` | — |
| AI-6.1 | Must | done | `internal/recommendation/adapter/postgres/queries.sql`, `internal/recommendation/usecase/venues.go` | `internal/embedding/usecase/worker_test.go`, `cmd/api/venue_matching_integration_test.go` | Real venue coverage is thin: 114 open deadline venues, 13 of 20 fields have none |
| AI-6.2 | Must | done | `cmd/recseval/venues.go`, `internal/platform/config/config.go` | `internal/recommendation/usecase/venues_test.go` | — |
| AI-6.3 | Must | done | `internal/embedding/usecase/text.go`, `internal/embedding/usecase/worker.go` | `cmd/api/venue_matching_integration_test.go`, `internal/embedding/usecase/worker_test.go` | — |
| AI-6.4 | Must | done | `internal/recommendation/domain/venues.go`, `internal/recommendation/usecase/venues.go` | `cmd/api/venue_matching_integration_test.go`, `internal/recommendation/usecase/venues_test.go` | — |
| AI-7.1 | Must | done | `internal/assistant/domain/assistant.go`, `internal/assistant/usecase/service.go` | `cmd/api/assistant_integration_test.go`, `internal/assistant/usecase/service_test.go` | — |
| AI-7.2 | Must | done | `internal/compile/domain/compile.go`, `internal/assistant/adapter/http/handler.go` | `cmd/api/assistant_integration_test.go`, `internal/compile/usecase/snapshot_test.go` | — |
| AI-7.3 | Should | done | `internal/assistant/domain/assistant.go`, `internal/assistant/usecase/fix.go` | `web: features/project/workspace/workspace-assistant.test.tsx`, `internal/assistant/usecase/service_test.go` | — |
| AI-8.1 | Must | done | `internal/assistant/domain/assistant.go`, `internal/assistant/adapter/http/handler.go` | `cmd/api/assistant_integration_test.go`, `web: features/project/workspace/workspace-assistant.test.tsx` | — |
| AI-8.2 | Must | done | `web: features/assistant/assistant-panel.tsx`, `internal/assistant/adapter/http/handler.go` | `cmd/api/assistant_integration_test.go`, `web: features/project/workspace/workspace-assistant.test.tsx` | — |
| AI-8.3 | Must | done | `internal/assistant/adapter/http/handler.go`, `internal/assistant/usecase/service.go` | `internal/assistant/usecase/service_test.go`, `cmd/api/assistant_integration_test.go` | — |
| AI-8.4 | Must | done | `internal/assistant/domain/assistant.go`, `internal/assistant/usecase/text.go` | `web: workspace-assistant.test.tsx` | Label tested in the client only |
| AI-8.5 | Should | done | `internal/assistant/usecase/service.go`, `internal/assistant/domain/assistant.go` | `internal/assistant/adapter/postgres/store_test.go`, `web: features/project/workspace/workspace-assistant.test.tsx` | — |
| AI-8.6 | Should | done | `internal/assistant/domain/assistant.go`, `internal/assistant/adapter/http/handler.go` | `cmd/api/assistant_integration_test.go`, `internal/assistant/adapter/postgres/store_test.go` | — |
| NFR-1 | Must | done | `internal/recommendation`, `internal/profile/usecase/search.go` | `make eval` (`cmd/recseval`) | Measured one client at a time on the usecase (p95 at most 74 ms); no test with many concurrent users over HTTP **29.4:** HTTP load test `make loadtest`: 200 users, p95 at most 67 ms on recommendations and search; NFR-1 held to 4,000 users (`docs/performance.md`) |
| NFR-2 | Must | done | `sync/src/server.ts` | `make sync-load`, `npm run e2e:collab` | Load test runs on one machine with a fake API (no network, no PostgreSQL) **29.4:** also measured on the real stack (`make sync-load real=1`, p95 5 ms) and in Firefox |
| NFR-3 | Must | done | `compile/` worker and sandbox | `make bench-compile`, `make eval` | — |
| NFR-4 | Must | done | `compile/internal/sandbox/sandbox.go`, `Makefile` | `make test-compile-sandbox` (`compile/internal/sandbox/real_test.go`) | — |
| NFR-5 | Must | partial | `internal/auth/adapter/argon2`, `internal/auth/usecase/token.go` | `argon2/hasher_test.go`, `constraints.sql` | Argon2id and SHA-256 token hashes done; HTTPS is not set up anywhere in the repository (no reverse proxy or TLS config, no HSTS); `Secure` cookies only when `APP_BASE_URL` is https **Slice 6 (2026-12-08):** Caddy ends TLS for every page, the API, both WebSockets and storage with Let's Encrypt certificates and redirects http (`deploy/Caddyfile`); `APP_BASE_URL` is https, so cookies are `Secure` and HSTS is sent; `make prod-check` checks HSTS and the redirect. Live certificate not verified until the server runs |
| NFR-6 | Must | done | `cmd/recseval/eval.go`, `Makefile` | `make eval`, `regress_test.go` | A public test set is still open (SRS 8.2); template numbers are optimistic |
| NFR-7 | Must | partial | `.github/workflows/ci.yml` | CI itself | CI runs on PRs and pushes to main, but `main` has no branch protection or ruleset (GitHub API, 2026-12-06), so a failing change can be merged; Firefox is never tested (Playwright scripts use Chromium only) **29.4:** Firefox tested (`E2E_BROWSER=firefox`, CI job `e2e` nightly); branch protection still open |
| NFR-8.1 | Must | done | sqlc queries, `internal/api/gen/decode.go`, usecase validation | `TestEveryJSONBodyGetsFieldErrors`, sqlc only | No size cap on JSON bodies of routes outside `bodyLimits` (`cmd/api/handlers.go`). **29.3:** 1 MiB default, `TestDefaultBodyLimit` |
| NFR-8.2 | Must | done | `web: features/feed/post-text.tsx`, React text rendering only | `post-text` tests, `feed_test.go` | — |
| NFR-8.3 | Should | not started | — | — | No per-address limit on register, login or reset; only the per-account lockout (FR-2.7). **29.3: done:** `cmd/api/addresslimit.go`, `httpx.ClientAddress`; `TestAddressLimitOnAuthRoutes`, `TestAddressLimitBehindProxy`, `TestAddressLimitWithRedis`, `TestClientAddress` |
| NFR-8.4 | Should | **29.3: done** (added to the SRS in 29.3) | `internal/auth/usecase/mailthrottle.go`, `platform/redis/window.go` | `TestResendVerificationMailLimitPerAddress`, `TestRequestPasswordResetMailLimitPerAddress`, `TestMailLimitPerSender`, `TestWindowsHit` | — |
| NFR-9.1 | Must | done (by design) | Data model (SRS 7) | — | No automated check |
| NFR-9.2 | Must | done | `internal/assistant/domain/assistant.go`, `internal/assistant/usecase/service.go` | `cmd/api/assistant_integration_test.go` | — |
| NFR-10.1 | Must | done | `sync/src/server.ts`, `internal/project/usecase/collab.go` | `cmd/api/collab_integration_test.go`, `sync/test/persistence.test.ts` | — |
| NFR-10.2 | Must | done | `internal/assistant/domain/assistant.go`, `internal/assistant/usecase/service.go` | `cmd/api/assistant_integration_test.go`, `cmd/api/compile_integration_test.go` | — |
| NFR-11.1 | Must | done | `backend/db/migrations`, CI stack job | CI: up, down, empty check, up | — |
| NFR-11.2 | Should | done | `backend/cmd/coverreport`, `make cover`, `make cover-integration` (29.2) | This audit; CI (29.2) | 88.6% with integration tests, 76.5% unit tests alone; not measured or enforced in CI. **29.2:** 90.3% and 88.3%; the backend and stack jobs fail under 70% |
| NFR-12 | Should | partial | `sync/src/server.ts`, `sync/scripts/load.ts` | `make sync-load` | `make sync-load` (10 files x 4 editors) uses a fake API; the real API and PostgreSQL under that load are not measured **29.4: done:** `make sync-load real=1` (real API, tickets, membership, PostgreSQL): update p95 5 ms, save max 4.28 s, nothing lost |
| NFR-13 | Must | partial | `internal/messaging/adapter/postgres/queries.sql`, `internal/messaging/usecase/attachments.go` | `internal/messaging/usecase/attachments_test.go`, `cmd/api/attachments_integration_test.go` | Membership checks, presigned URLs and audited admin reads done; encryption at rest depends on hosting (not configured or verified); message-version purge of SRS 7 (slice 29A) not built **29.4:** message-version purge built (`RunHistoryPurge`, `internal/messaging/adapter/postgres/retention_test.go`); encryption at rest still open **Slice 6 (2026-12-08):** at rest: Oracle Cloud's default AES-256 volume encryption (database, bucket, backups), off-site copies through rclone `crypt`; the bucket stays private behind an app key limited to it (`docs/decisions.md`). The message-version purge is still open |
| NFR-14 | Must | not started | — | — | No backup or restore-test job, script or doc **29.4: partial:** `scripts/backup.sh`, `scripts/restore-test.sh` (`make backup`, `make restore-test`); scheduling waits for hosting **Slice 6 (2026-12-08):** scheduled on the server: `scholartie-backup.timer` daily (7 daily, 12 monthly kept), `scholartie-restore-test.timer` monthly, a backup before every deploy's migrations, an optional encrypted off-site copy (rclone); `make prod-check` runs backup and restore-test against the production compose. Off-site copy needs the owner's `rclone config` |

**Notes left in the code**

- `TODO`, `FIXME`, `XXX`, `HACK`: none (`git grep` over every source file, generated code
  excluded).
- `slice N` mentions: 157 in source and tests (migrations excluded). Almost all are provenance
  labels ("Real-time editing (slice 22)") and need no action. The ones that point at unfinished
  or stale work:

| Where | Note | State |
| --- | --- | --- |
| `backend/db/migrations/000020_message_edits.up.sql:6`, `:33` | Message-version purge "comes in slice 29A" | Not built (SRS 7 retention, NFR-13) |
| `docs/decisions.md` 2026-11-02 | Read notifications older than 90 days deleted "in the production-readiness slice (29A); it is not built yet" | Not built |
| `docs/decisions.md` 2026-11-09 | "Debouncing `unread.changed` goes into slice 29A" (a group message runs up to 49 count queries) | Not built |
| `docs/decisions.md` 2026-11-08, 2026-11-09 | "`\v` trim bug ... still stands" | **29.2: fixed**; both entries now say so |
| `frontend/src/components/coming-soon.tsx` (and its test) | "Stands in for a page whose slice is not built yet" | **29.2: deleted** |
| `frontend/src/components/app-shell/tabs.tsx:10` | "Pages that later slices build may 404 until then" | **29.2: removed** |
| `backend/internal/notification/domain/notification.go:14` | "Later slices add the comment (FR-9.3) and like (FR-9.7) types" | **29.2: corrected** |
| `backend/internal/media/domain/images.go:40` | "Only the profile images are served for now" | **29.2: corrected** (names the other modules' stored files) |
| `frontend/src/features/auth/admin-users.test.tsx:61` | "Read only until slice 27: no suspend action" | **29.2: reworded** |
| `backend/internal/compile/domain/compile.go:54` | "the only engine for now" | Accurate (Bangla compiles, section 5) |

## 2. Coverage (NFR-11.2)

**What counts as "the API server's business logic", and why.** The 30 `usecase` and `domain`
packages under `backend/internal/<module>/`. AGENTS.md puts the business logic in `usecase` and
the entities and rules in `domain`. Left out: `adapter/*` (SQL, HTTP, Redis and outside-service
mapping, tested by the integration tests but not business logic), `internal/platform` (shared
infrastructure; its permission table `authz` is reported apart below), `internal/api/gen` (generated)
and `cmd/` (wiring and development tools). `embedding/domain` has no statements.

**How.** Go has statement coverage, not line coverage; statements are the closest measure and
are used for "lines". Each test binary records coverage of the 30 packages (`-coverpkg`), so a
usecase exercised by an end-to-end test in `cmd/api` counts. Profiles are merged by code block.

```
cd backend
PKGS=$(go list ./internal/... | grep -E '/(usecase|domain)$' | paste -sd, -)
go test -count=1 -coverpkg="$PKGS" -coverprofile=unit.out ./...                    # unit
go test -count=1 -p 1 -tags=integration -coverpkg="$PKGS" -coverprofile=integ.out \
  ./internal/... ./cmd/...                                                           # integration (make test-prepare first; TEST_* settings)
```

Both runs passed (all packages `ok`; integration 74 packages).

| Package (`internal/…`) | Statements | Unit tests | Unit + integration | 29.2: unit | 29.2: unit + integration |
| --- | ---: | ---: | ---: | ---: | ---: |
| assistant/domain | 14 | 85.7% | 85.7% | 85.7% | 85.7% |
| assistant/usecase | 285 | 96.1% | 96.1% | 96.1% | 96.1% |
| auth/domain | 11 | 90.9% | 90.9% | 90.9% | 90.9% |
| auth/usecase | 481 | 91.1% | 92.3% | 91.1% | 92.3% |
| compile/domain | 8 | 12.5% | 12.5% | 12.5% | 12.5% |
| compile/usecase | 452 | 82.7% | 83.8% | 82.7% | 83.8% |
| embedding/usecase | 233 | 88.4% | 89.3% | 88.4% | 89.3% |
| event/domain | 17 | 64.7% | 70.6% | 70.6% | 70.6% |
| event/usecase | 1,195 | 54.4% | 90.5% | 86.0% | 93.0% |
| health/domain | 12 | 100% | 100% | 100% | 100% |
| health/usecase | 12 | 100% | 100% | 100% | 100% |
| media/domain | 2 | 0% | 0% | 0% | 0% |
| media/usecase | 615 | 87.2% | 87.8% | 87.2% | 87.8% |
| messaging/domain | 11 | 54.5% | 54.5% | 54.5% | 54.5% |
| messaging/usecase | 1,384 | 88.1% | 88.9% | 88.1% | 88.9% |
| moderation/domain | 2 | 50.0% | 50.0% | 50.0% | 50.0% |
| moderation/usecase | 193 | 78.2% | 91.7% | 78.2% | 91.7% |
| notification/domain | 12 | 83.3% | 100% | 83.3% | 100% |
| notification/usecase | 183 | 91.8% | 92.3% | 91.8% | 92.3% |
| profile/domain | 43 | 88.4% | 88.4% | 88.4% | 88.4% |
| profile/usecase | 1,022 | 94.4% | 94.9% | 94.4% | 94.9% |
| project/domain | 53 | 11.3% | 75.5% | 81.1% | 81.1% |
| project/usecase | 1,323 | 85.2% | 87.7% | 85.2% | 87.7% |
| realtime/domain | 7 | 0% | 71.4% | 0% | 71.4% |
| realtime/usecase | 317 | 89.0% | 90.5% | 89.6% | 90.5% |
| recommendation/domain | 1 | 100% | 100% | 100% | 100% |
| recommendation/usecase | 371 | 86.8% | 87.6% | 86.8% | 87.6% |
| social/domain | 12 | 50.0% | 50.0% | 50.0% | 50.0% |
| social/usecase | 1,138 | 31.5% | 80.9% | 92.4% | 92.6% |
| **All 30 packages** | **9,409** | **76.5%** | **88.6%** | **88.3%** | **90.3%** |

NFR-11.2 asks for 70%: met either way. It is not measured or enforced in CI.

**29.2:** measured with `make cover` (unit) and `make cover-integration` (unit and integration,
merged block by block) on 6 December 2026, through `backend/cmd/coverreport`, which reports 29
packages because `embedding/domain` has no statements. CI's backend job fails under 70% on the unit
number, the stack job on the combined one; both put the table in the job summary and upload the
profile. The frontend job reports Jest coverage without a threshold. New unit tests: the feed,
attachments and previews (`social/usecase`, 31.5% to 92.4%), the venue service and the import's runs
(`event/usecase`, 54.4% to 86.0%), `project/domain/hybrid.go` (0% to 90.2%).

**Lowest-covered important code** (files of 40 statements or more):

| File (`internal/…`) | Unit | Unit + integration | Why it matters |
| --- | ---: | ---: | --- |
| `social/usecase/feed.go` | 12.1% | 76.2% | Posts, likes, comments, visibility (FR-8): its rules are tested only through the database |
| `social/usecase/attachments.go` | 12.1% | 80.1% | Post attachment limits, quota and life (FR-8.7) |
| `event/usecase/sync.go` | 17.4% | (in 90.5%) | Automatic venue import mapping and upsert (FR-14.5) |
| `event/usecase/service.go` | 25.6% | (in 90.5%) | Venue create, edit, remove rules (FR-15.1) |
| `social/usecase/previews.go` | 43.2% | 81.5% | Link preview queue (FR-8.8) |
| `project/domain/hybrid.go` | 0% | 82.9% | Hybrid project search fusion (AI-5.1), a pure function with no unit test |
| `media/usecase/exif.go` | 71.7% | 71.7% | Metadata stripping (FR-8.7, privacy) |
| `compile/usecase/worker.go` | (in 82.7%) | 78.2% | Compile claim, lease, finish (FR-13.4, FR-13.5) |

Permission and safety code in `internal/platform`, as information: `authz` 100%, `safehttp`
91.1%, `httpx` 79.4% (own package tests).

**Other services, as information**

| Service | Measure | Result | How |
| --- | --- | --- | --- |
| Frontend | lines / statements / branches / functions | 91.1% / 88.3% / 81.4% / 84.2% (153 suites, 1,850 tests) | `npx jest --coverage` |
| Frontend, lowest | lines | `features/profile/api.ts` 21.9%, `features/project/api.ts` 39.4%, `features/feed/api.ts` 64.8% (thin API wrappers that the tests mock) | |
| Sync server | lines / branches / functions | 95.4% / 83.3% / 88.0% (42 tests) | `node --test --experimental-test-coverage` (Redis DB 14) |
| Compile worker | statements | `internal/sandbox` 83.2%, `internal/worker` 80.2%, `cmd/worker` 48.8%, `internal/docker` and `internal/apiclient` 0% (no unit tests; the Docker client is exercised by `make test-compile-sandbox`, not run in this audit) | `go test -cover ./...` |
| AI service | | not measured: `pytest-cov` is not a dependency (91 tests pass) | |

## 3. Security (NFR-8, NFR-13): OWASP ASVS level 1 and Top 10 (2021)

| # | Item | ASVS / Top 10 | Status | Evidence |
| --- | --- | --- | --- | --- |
| 1 | Access control on every endpoint | V4, A01 | **pass**, 3 small test gaps (**29.2: closed**) | See 3.1 |
| 2 | Input validation | V5, A03 | **pass**, one gap | Strict JSON decoding refuses unknown fields and names the field (`TestEveryJSONBodyGetsFieldErrors`); usecases validate lengths and formats; database CHECKs back them (`make test-db` passes). **Gap:** `http.MaxBytesReader` is applied only to the routes in `bodyLimits` (`cmd/api/handlers.go`); every other JSON route reads an unbounded body (only the 15 s read timeout limits it) **29.3:** every route now has a cap, 1 MiB by default (413 `request_too_large`). |
| 3 | SQL parameters | V5.3, A03 | **pass** | All queries are sqlc with parameters. No SQL is built from strings in `internal/`; the only concatenation is `"EXPLAIN (ANALYZE, BUFFERS) " + q` on constant queries in the development tool `cmd/recseval` |
| 4 | XSS / HTML rendering | V5.3, A03, NFR-8.2 | **pass** | No `dangerouslySetInnerHTML`, `innerHTML`, `insertAdjacentHTML`, `eval` or `new Function` in `frontend/src` or `sync/src`; posts, comments and reports render through `PostText` (React text and plain links); emails use `html/template`; PDFs are served with `Content-Security-Policy: sandbox` and `nosniff`, and pdf.js runs with scripts off. Missing defence in depth: no CSP on the app's pages (row 7) **29.3:** the pages now have a nonce CSP. |
| 5 | CSRF and cookies | V3, V4.2, A01 | **pass** | `rs_access` and `rs_refresh` are `HttpOnly`, `SameSite=Lax`, `Secure` under https; the refresh cookie is limited to `/api/v1/auth`; no CORS (same-origin rewrite); every state change is a non-GET method, which Lax keeps cross-site requests from carrying cookies on; the WebSocket checks `Origin` exactly (`internal/realtime/adapter/http/handler.go:89`), the sync server checks its allowed origins |
| 6 | Rate limits (NFR-8.3) | V2.2, V11, A04, A07 | **gap** | Register, login, password reset and resend verification have **no** limit per address. Login has the per-account lockout (FR-2.7, 5 in 15 minutes). Consequences: reset and verification mail can be sent to any address as often as asked (mail bombing, provider reputation); registration says when an address is taken (required by FR-1.2), so addresses can be enumerated at full speed. The API sits behind the Next.js rewrite, so its `RemoteAddr` is the web server's: a per-address limit needs a trusted forwarded-for header. Other limits exist (uploads, search, connection requests, messages, membership, compiles, archive, assistant) and fail open when Redis is down (by decision) **29.3: closed:** 10 a minute per client address on the five routes (429, `Retry-After`), `X-Forwarded-For` believed only from `TRUSTED_PROXIES` (Next.js adds none and forwards a client's own, so it may be trusted only behind an appending proxy, `docs/deploy.md`); verification and reset mail at most 3 an hour per address and 10 per sender address (NFR-8.4). |
| 7 | Security headers | V14.4, A05 | **gap** | `frontend/next.config.ts` sets no headers: no `Content-Security-Policy`, `frame-ancestors` or `X-Frame-Options` (click-jacking), `Referrer-Policy`, `Permissions-Policy` or `Strict-Transport-Security`. The API sets `nosniff` on errors and file responses only **29.3: closed:** pages get `src/proxy.ts`'s nonce policy (no inline scripts), `frame-ancestors 'none'`, `nosniff`, `Referrer-Policy`, `Permissions-Policy`, HSTS under https; every API answer the same headers with `default-src 'none'`; no page is framed by the app, so the PDF answers' policy is `frame-ancestors 'none'` too. Checked in Chrome by `npm run e2e:csp` (production build and `next dev`). |
| 8 | Secrets | V2.10, V6.4, A02 | **pass** | `.env` and `.env.*` are ignored and were never committed; a pattern scan found no keys (Groq, OpenAI, AWS, private keys) in the repository; the config refuses a `JWT_SECRET` under 32 bytes and an `UNSUBSCRIBE_SECRET` equal to it; the assistant key is never logged (decision 2026-12-01); the internal listener needs per-service bearer tokens |
| 9 | Password and token storage (NFR-5) | V2.4, V3, A02, A07 | **pass** | Argon2id (19 MiB, t=2, 16-byte salt; `argon2/hasher_test.go`); one-time and refresh tokens stored as SHA-256 only; refresh rotation with reuse detection (`TestRefreshWithAReusedTokenEndsTheSession`); JWT HS256 only, `exp` required (`TestVerifyRefuses`); unknown email checks a dummy hash (timing) |
| 10 | Dependency vulnerabilities | V14.2, A06 | **gap** | See 3.2. No scan runs in CI **29.3: closed:** scans in CI (`make audit-*`), Dependabot weekly; see 3.2. |
| 11 | File uploads | V12, A04 | **pass** | Type read from content (`sniff`), never from the name; sizes fixed in the presigned POST and by `MaxBytesReader`; ClamAV scans before anyone else can download, infected files deleted at once; private bucket, presigned GETs of 5 to 10 minutes after a permission check; Office files always `Content-Disposition: attachment`; image metadata stripped except Orientation; path rules in the database (no `..`, 8 levels). The ClamAV adapter test skips unless `TEST_CLAMAV_ADDR` is set; the EICAR job runs on pushes to main and nightly only |
| 12 | SSRF (link previews, venue sync) | V5.2.6, V12.6, A10 | **pass**, one hardening | Link previews go through `internal/platform/safehttp` (http/https, ports 80 and 443, resolve once and dial the checked address, private, reserved, metadata, NAT64, 6to4 and mapped IPv6 refused, each redirect checked; 91.1% covered). Venue journal links are checked by `internal/event/adapter/feeds/links.go` with its own guard on the dialled address (https only, 5 redirects). That guard is narrower: any port, and it does not refuse documentation, benchmarking, reserved, NAT64 or 6to4 ranges. OpenAlex, ORCID, the language model and the AI service use fixed hosts from configuration **29.3:** the link checker now dials only port 443 on addresses `safehttp.AddrAllowed` accepts. |
| 13 | Compile sandbox (NFR-4) | V12.3, V14, A04 | **pass** | `compile/internal/sandbox/sandbox.go`: network none, read-only root, non-root user, all capabilities dropped, `no-new-privileges`, 64 processes, 1 GiB memory with no swap, 60 s kill, Landlock limiting reads to the project and TeX Live (the worker refuses to start without it), shell escape off; `make test-compile-sandbox` reads `/etc/passwd`, `/proc/self/environ` and `../` through 10 primitives (nightly CI). Known limits (decisions 2026-11-23): Landlock does not cover `stat` (file existence and size can be learnt); gVisor with Landlock is untested; the worker holds the Docker socket (root on its host), so it must run on its own machine or VM |
| 14 | WebSocket authentication | V3, V4, A01, A07 | **pass** | API socket: access cookie and exact `Origin`; suspension closes the user's sockets; events only to members (`realtime_integration_test.go`). Sync server: one-use, expiring ticket from the API (`TestCollabTickets`), allowed origins, a viewer's edits discarded (`sync/test/access.test.ts`) |
| 15 | Logging of sensitive data | V7.1, A09 | **pass** | The access log has method, path (no query string), status, duration and request ID; a 500 adds its cause. Assistant prompts, answers and keys are never logged; lockout keys in Redis are hashes of the address. No log call names an email, password, token or prompt (search of `slog` and `console` calls) |
| 16 | Transport (HTTPS) | V9, A02, NFR-5, NFR-13 | **gap** | Nothing in the repository sets up TLS for the web client, API, WebSockets or sync server; production SMTP must use TLS (enforced). Depends on hosting (SRS 8.2) **Slice 6:** TLS for all of it in `deploy/Caddyfile` (docs/deploy.md) |
| 17 | Errors reveal nothing | V7.4, FR-3.3 | **pass** | One error shape; recovered panics answer a fixed 500 with no stack; refusals use one body (`forbiddenBody`); non-members get 404 for projects, conversations and posts |
| 18 | Sessions | V3 | **pass** | 15-minute access token, 30-day refresh with rotation; logout ends that device; password reset or change ends all sessions; suspension revokes sessions (the access token lives out its 15 minutes, accepted in decisions 2026-11-05) |
| 19 | Branch protection (NFR-7) | V14.1, A08 | **gap** | `main` has neither branch protection nor a ruleset; the repository is public **29.3:** still open: the owner's action in GitHub (section 6, 29.3 item 10). |

### 3.1 Access control on every endpoint

The contract has 202 operations: 10 public (`security: []`) and 192 that need a session.

- **Visitor:** `TestEveryRouteRequiresLoginUnlessPublic` walks every registered route and checks
  that no token, an expired, a tampered and a garbage token are all refused, so every one of the
  192 has an explicit test of who may not call it.
- **Unverified email (FR-17.3):** `TestUnverifiedSessionGate` and `TestUnverifiedSessionClasses`;
  `TestUnverifiedAllowedListsRealRoutes` keeps the allowlist honest.
- **Platform role:** `guardPlatform` checks every route against `platformGuards`, and refuses a
  request with no matched route (`TestGuardPlatformRefusesUnknownRoute`).
  `TestAdminRoutesAreGuarded` fails when any `/admin/` route lacks a guard; the `authz` table is
  100% covered.
- **Project role** (SRS 2.3, project table), tested end to end with an owner, editor, viewer and
  non-member: compile, log, PDF, archive (`compile_integration_test.go`), assistant
  (`TestAssistantEndToEnd`), files and figures (`TestProjectFileRoles`), collaboration tickets
  (`TestCollabTickets`), membership (`project_membership_integration_test.go`: editor refused on
  invitations, roles, removal and transfer), project edit and delete
  (`projects_integration_test.go`).
- **Own items:** posts, comments and likes (`TestFeedVisibility`, `TestLikesAndComments`),
  messages (`message_edits_integration_test.go`: "edit/delete by another user"), groups
  (`groups_integration_test.go`: member renames, adds, removes), profile entries (owner-scoped
  queries, `education_test.go`, `experience_test.go`, `languages_test.go`), reported conversations
  (`TestNonAdminIsRefused`, `TestAdminReachesOnlyReportedConversations`), the internal listener
  (`TestInternalListener`, `TestListenersSplitTheRoutes`).

**Endpoints with no explicit test of who may not call them** (beyond the visitor and the
structural guard test): an administrator route whose refusal of a researcher is never sent in a
test. Each is still guarded by `platformGuards`, which `TestAdminRoutesAreGuarded` checks.

| Endpoint | Guard | Behavioural refusal test |
| --- | --- | --- |
| `POST /admin/comments/{commentId}/removal` | `authz.RemoveAnyPostOrComment` | none (the post removal has one, `feed_integration_test.go:499`). **29.2:** `TestPostReportsAndRemoval` (post's author and commenter refused, comment kept) |
| `POST /admin/post-reports/{reportId}/resolve` | `authz.RemoveAnyPostOrComment` | none. **29.2:** `TestPostReportsAndRemoval` (reporter and author refused, report stays open) |
| `GET /admin/post-reports/{reportId}` | `authz.RemoveAnyPostOrComment` | none (the list has one, `feed_integration_test.go:417`). **29.2:** `TestPostReportsAndRemoval` (the reporter is refused and sees no text) |

How this list was made: a script listed every operation in `docs/openapi.yaml` and searched the
Go tests for calls with a refusal status nearby. Its output was too noisy to publish (tests
build paths through helpers such as `compilesPath` and `userPath`), so every class above was
checked by reading the tests, and every administrator route (28) was checked one by one. A
non-admin route not named in the bullets above was not checked one by one.

**29.2:** `TestEveryAdminRouteRefusesAResearcher` (`cmd/api/admin_test.go`, unit test, no database)
sends every registered `/admin/` route (28) as a verified researcher through the wired router and
requires the exact 403 body, and checks that an administrator is not refused by the guard, so a new
administration route is tested behaviourally the day it is registered.

### 3.2 Dependency vulnerabilities (6 December 2026)

| Scan | Result |
| --- | --- |
| `govulncheck ./...` in `backend/` | **13 reachable**, all in the Go 1.26.8 standard library and fixed in **Go 1.26.9**: `net/http` (GO-2026-6859, -6617, -6613, -6612, -6611, -6610, -6605, -6603: HTTP/1 and HTTP/2 server crashes, desync, memory and CPU exhaustion), `net/textproto` (GO-2026-6608), `crypto/x509` (GO-2026-6809), `crypto/tls` (GO-2026-6607), `html/template` (GO-2026-6600, -6599, reached from the digest email). Also present but not reached: `golang.org/x/net` v0.60.0 (fixed v0.62.0), `golang.org/x/crypto` v0.58.0, `github.com/klauspost/compress` v1.19.2 (fixed v1.20.2) |
| `govulncheck ./...` in `compile/` | **11 reachable**, the same standard library issues |
| `npm audit --omit=dev` in `frontend/` | **1 moderate**: `next` 16.x (7 advisories, among them cache leaks with `use cache` (this app sets `cacheComponents: true`), an SVG bypass in image optimisation and response injection in self-hosted apps that forward fetched responses). Fixed in 16.5.0, outside the exact pin |
| `npm audit` in `frontend/`, all | 28 (1 critical, 2 high, 25 moderate), all others in development tools: `cross-spawn` (critical, Windows only), `ws` and `zod` (high, via test tooling), Jest, ESLint, minimatch, glob |
| `npm audit --omit=dev` in `sync/` | **0** |
| `npm audit` in `sync/`, all | 9 (1 critical, 8 moderate), all ESLint tooling and `cross-spawn` |
| `pip-audit` on `ai/` (`uv export --locked`) | **0** |

CI builds with the version in `go.mod` (`go 1.26.0`, through `go-version-file`), so it may build
with an older patch release than the laptop; not checked in a CI log.

**29.3 (6 December 2026):** `govulncheck` 1.10.0 in `backend/` and `compile/`: **no
vulnerabilities found** (Go 1.26.11 through the `toolchain` line, which CI follows and now
checks; `golang.org/x/net` 0.63.0, `x/crypto` 0.60.0, `klauspost/compress` 1.20.5). `npm audit
--omit=dev` in `frontend/` (Next.js 16.4.6) and `sync/`: **0**. `pip-audit` on `ai/` **with the
model extra**, which this audit left out: it found 30 advisories in `filelock` 4.2.5 (local
lock-file attacks, through torch and Hugging Face), fixed by `filelock` 4.3.0; now **0**, CPU
torch checked as its PyPI release.

## 4. Performance and capacity

**What exists**

| Requirement | Test | Latest result | What it covers |
| --- | --- | --- | --- |
| NFR-1 | `make bench-recs`, `make bench-search`, inside `make eval` | p95: people 5.0 ms, project lists 8.2 and 2.6 ms, venues 7.4 ms, search 73.5 ms cold and 22.9 ms cached (2026-12-06), against 10,000 sample profiles | The usecase's work, one call after another, from one process. No HTTP, no Next.js proxy, no concurrency |
| NFR-2 | `make sync-load` | update latency p95 3 ms, max 41 ms (2026-11-23) | 10 files × 4 editors on one machine; no network |
| NFR-2 | `npm run e2e:collab` | an edit reaches the others within 1 s | 4 real Chrome editors and a viewer on one file, through the real API and sync server |
| NFR-10.1 | `make sync-load` | save delay p95 3.8 s, max 4.04 s; nothing lost | Stores go to an in-memory fake taking 20 ms, not PostgreSQL |
| NFR-12 | `make sync-load` | 40 editors, all deliveries arrived | Same fake |
| NFR-3 | `make bench-compile`, in `make eval` | slowest 2.68 s (2026-12-06) | One compile at a time on an idle machine |

**What is missing**

**29.4:** the first five items below are closed: `make loadtest` (HTTP, up to 4,000 users), the pool settings, the AI service under concurrency (it is the first limit, at about 2,000 users with 30% new queries), NFR-12 on the real stack and the `unread.changed` debounce. Results in `docs/performance.md`. Concurrent compiles are still not measured.

- **An API load test with many users.** Nothing measures the HTTP API with concurrent signed-in
  users: the feed, search, recommendations, notifications polling (every 60 s per tab, FR-9.4),
  conversations, through the Next.js rewrite. NFR-1 says "with 10,000 profiles", not under
  load, so it is met as written, but no number says how many users one server carries.
- **The PostgreSQL pool is untuned:** pgx's default size (the larger of 4 and the CPU count)
  unless `DATABASE_URL` adds `pool_max_conns`; never measured under load.
- **The AI service under concurrency:** search embeds the query (35 ms on CPU) one request at a
  time; with many users searching at once the cold path queues. Not measured.
- **NFR-12 against the real API and database:** `make sync-load` uses a fake API, so 40 editors'
  stores on PostgreSQL and the API's internal listener are not measured.
- **WebSocket fan-out:** a group message sends `unread.changed` to every other member with one
  count query each (up to 49); not measured.
- **Compiles at once:** `COMPILE_CONCURRENCY` jobs sharing the host's CPUs; not measured.

## 5. Known open items (from decisions.md and the evaluation)

| Item | Since | Where it stands |
| --- | --- | --- |
| **Bangla semantic search bias** (AI-5.2) | 2026-11-16 | Hybrid P@10: Bangla 0.670, English 0.925 (template test split, 2026-12-06). Likely cause, not yet confirmed: the multilingual model puts a Bangla query near Bangla-language profiles of any field (15% of sample profiles have Bangla text). Three candidate fixes in decisions.md (another model; also embedding an English translation; per-language score normalisation fitted on tuning only). Step one, measuring how many wrong top-10 hits are Bangla-language profiles, is not done. The AI judge (not human) gave Bangla P@10 0.600 and English 0.380 on the hand-written queries |
| **Venue coverage** (AI-6, FR-14.5) | 2026-11-24 | Development database: 108 ccf-deadlines and 5 hci-deadlines venues with a deadline ahead, 1 manual, and 855 OpenAlex journals that are rolling and therefore never ranked by AI-6.1 (deadline ahead only). Of 20 research fields, 13 have **no** open venue (climate, public health, materials, agricultural remote sensing, renewable energy, water, development economics, education technology, structural engineering, urban transport, marine fisheries, drug discovery, mental health); 66 are `other`. AI-judged venue P@5 on 10 hand-written projects: 0.240 (not human). Template top-5 accuracy is 1.00 but uses fictional venues. A possible duplicate between the two GitHub sources is removed by hand; a locked venue cannot be unlocked |
| **Language model provider and Groq free tier** (AI-7, AI-8, SRS 8.2) | 2026-12-01 | Still open in SRS 8.2. Development uses Groq (`openai/gpt-oss-120b`). The evaluation paces itself to 8,000 tokens a minute, the free tier it assumes; at about 2,500 tokens a request that is about 3 assistant requests a minute for the whole site, far below 30 a user a day. A production provider must not train on or keep the text, and its name is shown to users. A failure answers `assistant_unavailable` and nothing else breaks (NFR-10.2) |
| **Hosting** (SRS 8.2) | 2026-10-09 | Open: which server, whether it holds the embedding model and TeX Live together. Blocks HTTPS (NFR-5), backups (NFR-14), encryption at rest (NFR-13), the WebSocket reverse proxy (2026-11-06) and `NEXT_PUBLIC_WS_URL`/`NEXT_PUBLIC_SYNC_URL` for production **Decided 2026-12-08:** one Oracle Cloud A1 server, DuckDNS, Caddy (`docs/decisions.md`, `docs/deploy.md`) |
| **Email provider** (FR-17.1, SRS 8.2) | 2026-11-12 | Open; the switch is configuration only **Decided 2026-12-08:** Gmail SMTP with an app password (`docs/email-delivery.md`) |
| **NFR-6 test set** (SRS 8.2) | 2026-12-03 | Partly answered: template split for regression, a human-judged sheet for real text. The sheet has 250 rows no person has judged; the AI judge filled all 30 lists, so no kappa exists yet |
| **Bangla in compiles** (FR-13.1) | 2026-11-23 | pdfLaTeX cannot typeset Bengali; the engine column exists, XeLaTeX with fonts is the noted path; not decided |
| **Retention jobs ("29A")** | 2026-11-02, -08, -09 | Message-version purge (SRS 7, NFR-13), deleted messages' attachments, notifications over 90 days, `unread.changed` debouncing: none built. **29.4: all built** |
| **`\v` trim bug** | 2026-11-08 | Still present (Summary). **29.2: fixed** (migration 000049) |
| **Orphan objects** | 2026-10-21 | A crash between storing an object and committing its row leaves an object no row points at (known gap) |
| **Venue link checker guard** | this audit | Narrower than `safehttp` (section 3, row 12) |

## 6. Prioritised fix list

Each item is sized for one prompt. Order inside a chunk is the order to do them in.
Items marked **(ask)** need a decision or a new dependency first, as AGENTS.md requires.

### Chunk 29.2: tests and coverage

1. **Fix the `\v` trim bug.** New migration replacing `messages_body_trimmed` with a CHECK that
   trims the real vertical tab (`chr(11)`), a `constraints.sql` case for "Nov" and "v2", and an
   integration test that sends and edits such messages. (Bug in a Must, FR-16.1.)
   **Status: done in 29.2.** Migration 000049 (`E' \t\n\r\f\x0B'`; down restores the old CHECK
   `NOT VALID`); 0 of 141 development messages broke it; `constraints.sql` cases and
   `TestMessageTextAtItsEdges` (shown failing at 000048).
2. **Researcher-refusal tests for the 3 untested admin routes** (section 3.1), and one router
   test that sends every `/admin/` route as a researcher and expects 403, so the check becomes
   behavioural for every future route.
   **Status: done in 29.2.** Section 3.1.
3. **Unit tests for `social/usecase/feed.go`** (12% by unit tests): create, edit, delete, links,
   likes, comments and visibility rules with fakes.
   **Status: done in 29.2.** `feed_rules_test.go` with in-memory fakes (`feed_fakes_test.go`).
4. **Unit tests for `social/usecase/attachments.go` and `previews.go`**: limits, quota, expiry,
   preview queue.
   **Status: done in 29.2.** `attachments_rules_test.go`; `social/usecase` 92.4% by unit tests.
5. **Unit tests for `event/usecase/sync.go` and `service.go`**: mapping, upsert, locked and
   removed venues, the 24.1 rules.
   **Status: done in 29.2.** `service_test.go`, `sync_run_test.go`; `event/usecase` 86.0% by
   unit tests.
   `importer.go`'s `Import` is still covered only by the integration tests.
6. **Table test for `project/domain/hybrid.go`** (0% by unit tests).
   **Status: done in 29.2.** `hybrid_test.go`, 90.2% (the ID tie-break cannot be reached).
7. **Coverage in CI (NFR-11.2):** the backend job prints the usecase/domain total from the unit
   tests and fails under 70%; the stack job reports the combined number.
   **Status: done in 29.2.** Both jobs fail under 70% (section 2).
8. **Editor test (FR-12.3):** `latex-editor.tsx` has highlighting, line numbers, undo, redo and
   find.
   **Status: done in 29.2.** `editor/latex-editor.test.tsx` (12 tests).
9. **Tidy stale notes:** delete the unused `ComingSoon` component and its test; correct the four
   stale comments listed in section 1.
   **Status: done in 29.2.** Section 1's table.

### Chunk 29.3: security

1. **Go 1.26.9:** add `toolchain go1.26.9` to `backend/go.mod` and `compile/go.mod` (CI follows
   it), bump `golang.org/x/net`, `golang.org/x/crypto` and `klauspost/compress`; govulncheck must
   then report 0 reachable.
   **Status: done in 29.3.** Go **1.26.11** (the current patch release) in both `go.mod`s, the
   compile worker's and the sandbox's Dockerfiles (digest-pinned), and CI (a step fails on
   another version); govulncheck reports none in either module; `make test-compile-sandbox`
   passes with the rebuilt image.
2. **Client address behind the proxy:** a `TRUSTED_PROXIES` setting and one helper that takes the
   client address from `X-Forwarded-For` only when the direct peer is trusted; tests for
   spoofed headers. (Needed by item 3.)
   **Status: done in 29.3.** `TRUSTED_PROXIES`, `httpx.ClientAddress` (right-most untrusted
   hop); `TestClientAddress` (spoofed, chained, garbled headers). Default empty: Next.js
   forwards a client's own `X-Forwarded-For` unchanged (`docs/deploy.md`).
3. **NFR-8.3:** 10 requests a minute per address on register, login and password reset (request
   and confirm), and resend verification, in Redis like the other limiters; 429 with
   `Retry-After`; tests at 10 and 11.
   **Status: done in 29.3.** `cmd/api/addresslimit.go`; tests at 10 and 11 per route, per
   address, behind the proxy, fail open, and with Redis.
4. **Mail throttle per account (ask):** at most N reset and verification emails per address per
   hour, answered exactly as now so FR-2.4 still holds. Not in the SRS today.
   **Status: done in 29.3** (decided: 3 an hour per address, 10 per sender address, added to the
   SRS as NFR-8.4). Same 202 answers; older links keep working.
5. **Security headers for the web client:** CSP (self, the API's WebSocket and sync origins, the
   storage origin for presigned figure uploads), `frame-ancestors 'self'`, `Referrer-Policy`,
   `X-Content-Type-Options`, `Permissions-Policy`, HSTS in production; `nosniff` on every API
   JSON answer. Check the workspace, PDF viewer and uploads still work.
   **Status: done in 29.3.** Nonce CSP from `src/proxy.ts` (`cacheComponents` off,
   decisions.md), `frame-ancestors 'none'` (no page is framed), API headers on every answer;
   `npm run e2e:csp` passes, and `e2e:collab` and `e2e:figures` check for violations.
6. **Default JSON body cap:** a limit (such as 64 KiB) on every route not in `bodyLimits`, 413
   `request_too_large`, a test.
   **Status: done in 29.3.** 1 MiB (chosen over 64 KiB), 413 `request_too_large`;
   `TestDefaultBodyLimit`, `TestEveryRouteHasABodyLimit`.
7. **Next.js 16.5.0 (ask):** dependency upgrade for the advisories in section 3.2; run the full
   frontend checks and `npm run build`.
   **Status: done in 29.3** with **16.4.6** (decided: the advisories end at 16.4.4); frontend
   lint, type check, tests and `npm run build` pass; `ui:compare` run.
8. **Vulnerability scans in CI:** `govulncheck` in the backend and compile jobs, `npm audit
   --omit=dev --audit-level=moderate` in the frontend and sync jobs, `pip-audit` in the AI job.
   CI job names stay as they are.
   **Status: done in 29.3**, with `--audit-level=high` (decided) and pip-audit including the
   model extra; plus weekly Dependabot (`.github/dependabot.yml`). Job names unchanged.
9. **Venue link checker:** use `safehttp`'s address and port rules in
   `event/adapter/feeds/links.go`, keeping https only.
   **Status: done in 29.3.** Port 443 only and `safehttp.AddrAllowed`; tested on every refused
   range.
10. **Branch protection on `main` (your action in GitHub):** require the CI status checks by the
    names AGENTS.md lists. Claude should not change repository settings.
   **Status: open:** for the owner in GitHub. Not changed by Claude.

### Chunk 29.4: load and Should items

1. **API load test (ask: tool):** a small Go command (`cmd/loadapi`, standard library only, so no
   new dependency) that signs in N sample accounts and runs a mix of feed, search,
   recommendations, notification polling and messaging for a set time, printing p50, p95 and
   errors per route; `make load-api users=100 seconds=60`. Results into `docs/evaluation.md`.
   **Status: done (29.4):** k6 in Docker (asked; pinned by digest) instead of a Go command, `make loadtest`, results in `docs/performance.md` rather than `docs/evaluation.md`. 200 users: 0 errors, NFR-1 p95 at most 67 ms; no error up to 4,000 users; semantic search falls back to keywords from about 2,000 (the AI service on the CPU).
2. **Tune and record the PostgreSQL pool** from that run (`pool_max_conns`), with the numbers.
   **Status: done (29.4):** `DB_MAX_CONNS` 20, `DB_MIN_CONNS` 2, `DB_STATEMENT_TIMEOUT` 30 s, from runs at 8, 20 and 40; two query fixes (post search, project title index 000052); no N+1 found.
3. **NFR-12 on the real stack:** a `make sync-load` option that stores through the real API's
   internal listener and PostgreSQL instead of the fake.
   **Status: done (29.4):** `make sync-load real=1` (sample accounts, real projects, invitations and tickets): update p95 5 ms, save max 4.28 s, nothing lost.
4. **Message-version purge (SRS 7, NFR-13):** the job of migration 000020's comment, including
   deleted messages' attachments and the 30 days after a report is resolved.
   **Status: done (29.4):** `RunHistoryPurge`, hourly, in the API; integration tests for each report case.
5. **Notification retention:** delete read notifications older than 90 days (decision
   2026-11-02).
   **Status: done (29.4):** `RunRetention`, hourly, batches of 500; migration 000050 adds its index.
6. **Debounce `unread.changed`** for group messages (decision 2026-11-09).
   **Status: done (29.4):** 250 ms per user in the API process (`cmd/api/unread.go`, `docs/realtime.md`).
7. **Backups (NFR-14, ask: hosting):** `make backup` (`pg_dump` and a bucket mirror) and
   `make restore-test` into a scratch database with row-count checks, plus a page in
   `docs/deploy.md`. Scheduling waits for hosting.
   **Status: partial (29.4):** both commands built and run (backup 15 s, restore 17 s, counts matched); scheduling and the off-site copy wait for hosting.
8. **FR-15.4 (Could):** compile job counts for the last 24 hours beside the embedding counts.
   **Status: done in the API (29.4):** hourly tallies (migration 000051); no admin page, as for the rest of AI-1.6.
9. **Firefox (NFR-7):** run `npm run e2e:collab` and the figure upload with Playwright's Firefox.
   **Status: done (29.4):** `e2e:collab`, `e2e:figures` and `e2e:csp` passed in Chrome 154 and Firefox 157; CI job `e2e`, nightly and by hand, about 30 runner-minutes a night.
10. **FR-17.5 to FR-17.8 (ask):** first settle the SRS conflict with section 8.1; no work until
    then. **29.2:** conflict settled (8.1 changed); the items themselves are not started.
    **Status: not started (29.4):** proposed as slice 30A, Google and ORCID sign-in (FR-17.5 to 17.8 together), too big to half-build here.

Not on the list, because they need decisions this chunk cannot make: the language model
provider, the email provider and hosting (SRS 8.2), the Bangla search fix (its first step is a
measurement, which fits an AI-quality slice), Bangla compiles.

## 7. What this audit did not do or could not check

- `make test-compile-sandbox` and `make eval` were not run (both are long); their latest
  results are taken from `docs/evaluation.md` (2026-12-06).
- Per-endpoint refusal tests were checked one by one only for administrator routes and the
  classes listed in section 3.1.
- Encryption at rest, TLS and backups cannot be checked without a deployment.
- The Go version CI builds with was not read from a CI log.
- The sync coverage run used Redis DB 14 (not used by development or the other tests) so it
  could run beside the integration tests on DB 15; it emptied DB 14.
