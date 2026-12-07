# Performance and capacity

This is the capacity record of slice 29, chunk 29.4: the HTTP load test of the real API
(`make loadtest`), the database pool settings and the reasons for them, the query fixes it led
to, and the real-time editing load test against the real API and sync server
(`make sync-load real=1`). AI quality and the per-request NFR-1 benchmarks without load stay in
`docs/evaluation.md`.

Every run's raw results are in `docs/performance/`: `results-<date>-<profile>[-<tag>].md` (the
tables below), `.json` (k6's full summary) and `-queries.txt` (the top 30 statements from
`pg_stat_statements` for the run, with calls per HTTP request).

## The machine

All runs on 2026-12-07, on one development laptop, everything on the same host:

| | |
| --- | --- |
| CPU | 11th Gen Intel Core i5-1135G7, 4 cores, 8 threads, 2.4 GHz base |
| Memory | 15 GB |
| OS | Linux 7.0.0-44 (Ubuntu), Docker 29.8.1 |
| PostgreSQL | 16.15 in Docker (`max_connections` 100, `shared_buffers` 128 MB, defaults otherwise) |
| AI service | intfloat/multilingual-e5-base on the CPU, in Docker |
| Load generator | k6 v2.4.0 in Docker, **on the same machine**, so it takes CPU from the API under heavy load |
| Code | branch `slice-29-hardening` on top of 596ee1a, with this chunk's changes |

**Data:** 10,000 sample profiles (`make sample-data n=10000 projects=1 posts=1 wait=1`), all
embedded; 12,050 accepted connections; 1,004 projects; about 15,160 posts, all embedded; about
1,900 messages.

A single small server with a separate database would do better than this laptop on the same
workload, because here the load generator, the API, PostgreSQL, Redis and the AI service share
4 cores.

## How to rerun

1. `make up`, `make migrate`, then
   `make sample-data n=10000 projects=1 posts=1 wait=1` with the API running (the first time
   it embeds about 25,000 owners, which takes a while on a CPU).
2. Start the API with the load test's address setting:
   `TRUSTED_PROXIES=127.0.0.1/32 make api`. Each virtual user sends its own
   `X-Forwarded-For`, so the sign-in limit of 10 a minute per address (NFR-8.3) holds for each
   user as it would behind a real proxy. Nothing in the API is switched off.
3. `make ai-up` (search embeds new queries).
4. `make loadtest` (target: 200 users for 5 minutes) or `make loadtest profile=stress`
   (100, 200, 300, 400, 600 users) or a custom stress, for example
   `make loadtest profile=stress steps=1000,2000,3000,4000 ramp=60 tag=break`. `cold=0.3` (the
   default) makes 30% of searches a fresh two-word query that the API's query-vector cache has
   not seen; `cold=0` uses single words only, which are almost always cached.
5. For the editing load: `make sync` too, then `make sync-load real=1`.

`make loadtest` refuses unless `APP_ENV=development`. It sends real direct messages between
sample accounts; `make sample-purge` removes them with the accounts.

**What a virtual user does:** signs in once as its own sample account, then repeats, with 3 to 8
seconds of think time: it polls both unread counts every time, and picks one of: home feed
(25%), a profile (15%), connections (14%), people recommendations (10%), project
recommendations (5%), people search (8%), project search (4%), post search (4%), notifications
(5%), conversations (5%), a direct message to a connection (5%). On a 401 it refreshes once.

## Results

### Target: 200 users (NFR-1)

`make loadtest tag=tuned`: 200 users ramped over 2 minutes, held 5 minutes, 30% fresh search
queries, with every change of this chunk and the default pool (20). **0 errors, 0 rate limited,
43,247 requests, 89.7 requests/s.** NFR-1 (p95 under 2 s for recommendations and search) holds
with a wide margin.

| Route | p50 | p95 | p99 | max |
| --- | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1.2 ms | 3.7 ms | 6.1 ms | 8.8 ms |
| GET /recommendations/projects | 1.9 ms | 12.3 ms | 14.7 ms | 21.0 ms |
| GET /search/people | 20.9 ms | 67.0 ms | 96.4 ms | 128.5 ms |
| GET /search/projects | 12.1 ms | 64.5 ms | 90.3 ms | 100.5 ms |
| GET /search/posts | 5.0 ms | 50.2 ms | 66.1 ms | 113.6 ms |
| POST /auth/login | 29.3 ms | 42.8 ms | 49.6 ms | 54.6 ms |
| GET /feed | 1.2 ms | 3.1 ms | 4.4 ms | 14.8 ms |
| GET /profiles/{id} | 1.5 ms | 3.7 ms | 5.1 ms | 9.0 ms |
| POST /messages/direct | 5.1 ms | 7.8 ms | 9.6 ms | 14.2 ms |
| GET /notifications/unread-count | 0.8 ms | 1.5 ms | 1.6 ms | 9.0 ms |
| GET /messages/unread-count | 0.9 ms | 1.8 ms | 2.0 ms | 6.1 ms |
| **all routes** | 1.1 ms | 9.7 ms | 52.5 ms | 128.5 ms |

The first run of the chunk (`target-baseline`: same profile, before any fix, single cached
words only) had post search at p50 106 ms and p95 248 ms, project search p95 107 ms (max 1.2 s),
and p99 over all routes 99.5 ms. See "Fixes" below.

### Stress: where it breaks

`make loadtest profile=stress` with pool sizes 8, 20 and 40 (single cached words, before the
title index): **no errors and no breaking point up to 600 users** (about 350 requests/s). At 600
users the API used about 14% of one core and the load average stayed near 1. NFR-1 p95 stayed
under 50 ms at every step and every pool size.

`steps=1000,2000,3000,4000 ramp=60` with pool 20 and 30% fresh queries (`stress-break-pool20`),
**0 errors throughout** (876,666 requests; 1,156 requests/s on average over the run, about 1,870 in the last step):

| Users | Requests/s | p50 | p95 | p99 | Search p95 | Recommendations p95 | Profile p95 |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1,000 | about 470 | 0.7 ms | 20 ms | 70 ms | 100 to 130 ms | 6 to 16 ms | 5 ms |
| 2,000 | about 1,010 | 1.3 ms | 35 ms | 1.51 s | 1.51 to 1.56 s | 12 to 28 ms | 16 ms |
| 3,000 | about 1,520 | 4.4 ms | 196 ms | 1.54 s | 1.55 to 1.69 s | 218 to 273 ms | 1.18 s |
| 4,000 | about 1,870 | 240 ms | 1.68 s | 3.13 s | 1.81 to 1.93 s | 0.90 to 1.04 s | 4.17 s |

What breaks, in order:

1. **Semantic search, from about 2,000 users.** The AI service embeds fresh queries on the
   CPU; at 2,000 users that is about 16 a second, more than it keeps up with. Each search waits
   at most 1.5 s for the AI service (`SEARCH_AI_TIMEOUT`) and then answers by keyword, so search
   p95 settles just above 1.5 s instead of growing: NFR-1 still holds, but some answers lose
   their meaning-based ranking (the log says "searching by keyword until it is back"). A real
   deployment past about 1,000 concurrent users needs a faster embedding host (more cores or
   a GPU) or a second AI instance.
2. **The machine, from about 3,000 users.** Load average rose to 30 on 8 threads (PostgreSQL
   up to 4.7 cores, the AI service about 2, the API about 2, k6 the rest). Everything queues for
   CPU; the slowest routes were the profile page (p95 4.2 s at 4,000) and sending a message (3.5
   s), which run the most statements. No request failed and no limit was hit.
3. **Not the pool.** With 20 connections, at most 11 were active and 9 idle in a transaction at
   4,000 users, so requests never waited for a connection.

So on this laptop: **comfortable to about 1,000 concurrent users** (more than 5 times the
200 of the target), NFR-1 kept by the search fallback up to 4,000, and the AI service is the
first part to scale.

## Database pool

Settings (`internal/platform/config`, `internal/platform/postgres`, `.env.example`):

| Setting | Default | Why |
| --- | --- | --- |
| `DB_MAX_CONNS` | 20 | 8 (pgx's default here, the CPU count) had the longest tails at 100 to 600 users (p99 of people search 57 ms against 32 ms); 40 was no better than 20; 4,000 users never used more than 20. 20 leaves room under PostgreSQL's 100 for the sync server's and the compile worker's calls (through the API), migrations and a second API instance |
| `DB_MIN_CONNS` | 2 | Keeps two connections warm, so the first requests after a quiet spell do not pay for a connection |
| `DB_STATEMENT_TIMEOUT` | 30 s | Server-side `statement_timeout`, so a runaway query cannot hold a connection forever. Above the 15 s HTTP write timeout, because the background jobs (embedding, retention, venue import) share the pool and may run longer |

A value in `DATABASE_URL` (`pool_max_conns`, `pool_min_conns`, `statement_timeout`) wins over
the setting. The commands (`seedsample`, `recseval` and the others) keep pgx's defaults.

**Redis:** no change. The shared client and the limiters' own clients (pool 5, 300 ms timeout,
failing open) logged no timeout and no fail-open in any run, up to 4,000 users and about 1,870
requests/s; nothing was rate limited. If a limiter ever times out under load it lets requests
through, so watch for that warning in production.

## Fixes the load test led to

- **Semantic post search** (`SemanticPostIDs`): it used the HNSW index with a selective
  filter (the viewer and their connections), which had to walk many index entries to find the
  few visible posts: 111 ms on average, the largest database cost of the baseline, and it could
  miss visible posts once a scan hit the iterative-scan limit. It now collects the viewer's
  visible posts first and ranks them exactly: post search p50 106 ms to 5 ms under load, and
  correct however few posts are visible (`TestSearchPosts` keeps 150 closer, invisible posts in
  the way). `post_embeddings_hnsw_idx` is unused now and kept; dropping it is a later choice.
- **Project title matches** (`StrongTitleMatches`): it folded every project's title on each
  search (about 10 ms at 1,000 projects, 38 ms under the break load, and growing with the
  table). Migration 000052 adds the expression index `projects_folded_title_idx`; the lookup is
  0.01 ms. PostgreSQL keeps planning it per call, so the optional prefix still uses the index.
- **`unread.changed`** is coalesced per user for 250 ms (`docs/realtime.md`).

**N+1:** none. The calls per request in `-queries.txt` match the mix: for example
`CountUnreadMessages` runs once per unread poll plus once for each side of a sent message, and
each search runs a fixed set of statements whatever the page size.

**Left as they are:** the people search's "does any name contain the query" check
(`AnyVisibleNameContains`) costs about 6 ms with a pattern no name contains (28 ms under the
break load); it is the largest database cost left and a candidate if people search grows.

## Real-time editing on the real stack (NFR-2, NFR-10.1, NFR-12)

`make sync-load real=1` after the target run, with the API and `make sync` running: 40 sample
accounts signed in, 10 owners created a project each through the public API and invited 3
editors who accepted, every connection took a real collab ticket (`POST .../collab-ticket`), and
each of the 40 editors typed 5 times a second for 60 seconds. Saves were seen by reading the file
through the public API every 250 ms, so a save delay is measured to within 250 ms.

| | Result | Target |
| --- | --- | --- |
| Edits | 11,964 | |
| Update latency p50 / p95 / p99 / max | 2 / 5 / 7 / 14 ms (35,892 deliveries, all expected) | p95 under 1 s (NFR-2) |
| Save delay p50 / p95 / max | 2,181 / 3,982 / 4,284 ms | every edit within 5 s (NFR-10.1) |
| Lost edits, diverged files | 0, 0 | none (NFR-12) |

**PASS.** The save delay follows the sync server's debounce: it stores 2 s after the last edit
and at the latest 4 s after the first (`maxDebounceMs`), and the real store plus the 250 ms poll
add up to 0.3 s. The in-memory run (`docs/evaluation.md`) had a maximum of 4.04 s, so the real
API and PostgreSQL add little. The 10 projects were deleted at the end.

## Browsers (NFR-7)

The three end-to-end scripts ran on 2026-12-07 against `make web` with the real API and sync
server, in Chrome 154 and Firefox 157 (Playwright's build): `e2e:collab`, `e2e:figures` and
`e2e:csp` passed in both. `e2e:csp`'s PDF step was skipped in both (no compile worker running).
`e2e:collab` measured edit-to-other-editor p95 at 50 ms in Chrome and 74 ms in Firefox.

The first Firefox run of `e2e:collab` failed: the four editors all typed at the end of the
file, at the same character, where concurrent inserts can interleave (one editor's newline
before another's line, its text after), which is how collaborative text works and not a lost
edit (all five copies were identical). The script now gives each editor a line of its own and
checks the exact length of the merged text, so a lost keystroke fails it.

CI runs both browsers nightly and by hand (`E2E (chrome)`, `E2E (firefox)`, about 15 minutes
each), not on pull requests.
