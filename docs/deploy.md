# Deploy checklist

**Setting up the production server for the first time, or updating it?** Read
[Production on Oracle Cloud (one server)](#production-on-oracle-cloud-one-server) below; it
is the whole procedure, step by step. The sections before it are the one-off steps of
particular migrations and the settings they need.

Steps to run by hand when a deployment applies the migrations named below. Each command is
safe to run again: a second run changes nothing. Run them from the repository root with the
environment's `.env` (or its variables) loaded, after `make migrate` has applied the
migrations, and before announcing the release.

| After migration | Run | What it does | Why |
| --- | --- | --- | --- |
| 000028 (embedding pipeline) | `make embed-backfill` | Queues every verified, not suspended profile and every project for its AI embedding once (AI-1.5); the running API embeds them | Profiles and projects saved before the pipeline have no embedding until they change |
| 000035 (project files) | `make backfill-main-tex` | Gives the starting `main.tex` (FR-10.4) to every project that has no file, with its title and its owner's name; prints how many | Projects created before slice 21 have no files; new projects get `main.tex` when they are created |
| 000041 (title-and-abstract embeddings) | `make embed-backfill` | Queues every profile, project and venue once (AI-1.5); the running API's worker gives each project with an abstract its new title-and-abstract vector and skips every embedding whose text and model have not changed | Venue recommendations (AI-6.1) rank by this vector; a project saved before 000041 has none, so its members see `processing` until it is made or the project changes |
| 000043 (feed) | `make embed-backfill` | Queues every live post once, with the other owners (AI-1.5); the triggers of 000043 queue every new or edited post from then on | Post search (AI-5.3) finds a post by meaning only once it has an embedding; posts written before 000043 have none until queued |

## Settings and services for direct figure uploads (from migration 000036)

Figures go from the browser straight to the bucket with a presigned POST (FR-12.2,
`docs/decisions.md` 2026-11-18). Before the release that applies 000036:

- **CORS on the bucket.** The browser POSTs to `S3_ENDPOINT` from the web app's origin, so the
  bucket must allow `POST` from `APP_BASE_URL` (and only from it), with the request header
  `content-type`; no credentials. Locally `make up` sets MinIO's `api cors_allow_origin` to the
  web client's origins (this MinIO build has no per-bucket CORS); AWS S3, R2 and B2 need a CORS
  rule on the bucket, MinIO the same server setting. `make check` checks it locally. `S3_ENDPOINT` must be reachable from
  users' browsers, as presigned downloads already require.
- **clamd's limits.** Production clamd needs `StreamMaxLength` and `MaxFileSize` of at least
  `FIGURE_MAX_BYTES` (210M as in `docker-compose.yml`), `MaxScanSize` 420M and
  `AlertExceedsMax yes`, and `CLAMAV_MAX_BYTES` set to the same stream limit; the API refuses
  to start with `FIGURE_MAX_BYTES` above `CLAMAV_MAX_BYTES`.
- **Limits.** `FIGURE_MAX_BYTES` (default 50M, at most 200M) and `PROJECT_STORAGE_MAX_BYTES`
  (default 500M) are optional.

Migration 000036 needs no command. Its down migration deletes figures over 5 MB, as the old
limit cannot hold them.

## Post attachments and link previews (from migrations 000046 to 000048)

Post attachments (FR-8.7) use the figure upload path, so the bucket's CORS and clamd's limits
above apply as they are; link previews (FR-8.8) make the API fetch web pages (`docs/decisions.md`
2026-12-03). Before the release that applies 000046:

- **Limits.** `POST_IMAGE_MAX_BYTES` (10M), `POST_FILE_MAX_BYTES` (20M), `POST_UPLOAD_BYTES_PER_DAY`
  (200M), `POST_STORAGE_PER_USER_BYTES` (1G) and `POST_UPLOADS_PER_HOUR` (30) are optional; the
  API refuses to start with a file limit above `CLAMAV_MAX_BYTES` or 100M.
- **Outbound HTTP.** The API now connects to public web servers on ports 80 and 443 for previews.
  It refuses private and metadata addresses itself; an egress firewall that allows only those
  ports to the internet is a good second line. With no outbound access, posts just show no cards.

Migrations 000046 to 000048 need no command. 000046's down migration deletes every post
attachment and link preview (their objects are queued for deletion) and gives posts that had
only attachments a placeholder text.

## Real-time editing: the sync server (from migration 000037)

Slice 22 adds the sync server (`sync/`, `docs/sync.md`). Migration 000037 needs no command.
Before the release that applies it:

- **Reverse proxy.** Route `/sync` on the web client's domain to the sync server (port 8091),
  as a WebSocket: pass `Upgrade` and `Connection` through, keep connections open (read timeout
  above 60 s), and do not buffer. With nginx:

  ```nginx
  location /sync {
      proxy_pass http://sync:8091;
      proxy_http_version 1.1;
      proxy_set_header Upgrade $http_upgrade;
      proxy_set_header Connection "upgrade";
      proxy_set_header Host $host;
      proxy_read_timeout 120s;
      proxy_buffering off;
  }
  ```

  The browser then connects to `wss://<domain>/sync`. Keep the `Origin` header as the browser
  sent it: the sync server refuses any origin but `APP_BASE_URL`'s.
- **The API's internal listener.** `INTERNAL_API_ADDR` (default `127.0.0.1:8081`) serves only
  the sync server's operations, with `SYNC_SERVICE_TOKEN`. Bind it to the private network the
  two services share, never to a public interface, and do not route it through the proxy (the
  public port answers 404 for `/api/v1/internal/` anyway).
- **Settings.** `SYNC_SERVICE_TOKEN` (at least 32 characters, different from the other secrets;
  `openssl rand -base64 48`) in both the API and the sync server; the API refuses to start in
  production without it. The sync server also needs `REDIS_URL` (the API's Redis, same database:
  the live marks and the events live there), `API_INTERNAL_URL` (the internal listener,
  `http://<api-host>:8081/api/v1`), `APP_BASE_URL`, `SYNC_HOST=0.0.0.0` in a container and
  `SYNC_PORT` (8091).
- **Stopping.** The sync server stores every open document on SIGTERM before it exits. Give it
  at least 30 s (`stop_grace_period`, Kubernetes' `terminationGracePeriodSeconds`); a hard
  kill loses nothing members' clients still hold, but they must reconnect to send it again.
- **One instance.** Run exactly one sync server for now (`docs/sync.md`, Scaling).

## Compile: the worker and its sandbox (from migration 000038)

Slice 23 adds the compile worker (`compile/`, `docs/compile.md`). Migration 000038 needs no
command. Before the release that applies it:

- **A compile host.** (The first deployment runs the worker on its one server instead, as an
  accepted risk: `docs/decisions.md`, 2026-12-08.) The worker needs a Docker daemon, and whoever uses its socket is root on
  that host. Run the worker on a host of its own that holds nothing else (no database, no
  storage credentials, no other service), with rootless Docker, and with gVisor's `runsc`
  installed when the host allows it (`COMPILE_RUNTIME=runsc`). Never give the API, or any other
  service, the Docker socket. Each compile needs 1 CPU and 1 GB besides the worker's own
  memory: size the host for `COMPILE_CONCURRENCY` compiles (default 2).
- **Landlock on the compile host's kernel (required).** Every compile runs under Landlock, so
  that LaTeX reads only its project and TeX Live (TeX Live 2026 made `openin_any` a no-op,
  `docs/decisions.md`). The kernel must offer **Landlock ABI 8 or later**: built with
  `CONFIG_SECURITY_LANDLOCK=y` and with `landlock` in its active LSMs (`cat
  /sys/kernel/security/lsm`; otherwise add it to the `lsm=` boot parameter). ABI 8 is the one
  that added `LANDLOCK_RESTRICT_SELF_TSYNC`; the kernel's Landlock documentation names no
  release for it, so check the host rather than its version number. Linux 7.0 (Ubuntu
  7.0.0-43) with Docker 29.8.1 and its default seccomp profile reports ABI 8. Check with
  `make check` on the compile host (after `make compile-image`), which runs the sandbox's probe
  and fails when the kernel cannot enforce the rules. **Without it no compile runs**: the
  worker refuses to start ("refusing to start: sandbox: the sandbox cannot enforce its file
  rules …"), and `POST /projects/{id}/compiles` answers 503 `compile_unavailable`. gVisor's
  `runsc` is not known to implement Landlock; with `COMPILE_RUNTIME=runsc` expect the same
  refusal (not verified), and use runc with rootless Docker on a dedicated host instead.
- **The image.** `make compile-image` on the compile host (2.8 GB to pull, about 9 GB on disk),
  or build it once and push it to a private registry; set `COMPILE_IMAGE` to it. The base
  image is pinned by digest in `compile/image/Dockerfile`; a new TeX Live is a change to that
  line, reviewed like code.
- **The API's internal listener.** The worker calls `INTERNAL_API_ADDR` with
  `COMPILE_SERVICE_TOKEN`. When it runs on another host, bind the listener to the private
  network the two share (a VPN such as WireGuard, or a private subnet), never to a public
  interface; the bearer token travels over it in plain HTTP otherwise. Allow the compile host
  nothing else on the network.
- **Settings.** `COMPILE_SERVICE_TOKEN` (at least 32 characters, different from every other
  secret; `openssl rand -base64 48`) in both the API and the worker; the API refuses to start
  in production without it. The worker also needs `COMPILE_API_URL` and `COMPILE_IMAGE`; the
  limits (`COMPILE_MAX_PDF_BYTES`, `COMPILE_MAX_INPUT_BYTES`) should match the API's.
- **Stopping.** On SIGTERM the worker takes no new job and lets running ones finish (at most
  60 s each). Give it 90 s. A worker killed mid-compile leaves a container the next start
  removes; its job fails as `worker_lost` after its 120 s lease.
- **After the Landlock fix: purge older output (once, in every environment that compiled
  before it).** Before Landlock a document could typeset any file the container could read
  (`\input{/etc/passwd}` did), and the API keeps serving the newest successful PDF of every
  project, so such a PDF stays downloadable until it is deleted. When the sandbox image with
  `rs-landlock` is live, take the time it went live (the image's creation time when it was
  built there, `docker image inspect -f '{{.Created}}' $COMPILE_IMAGE`, or the deploy time) and
  run `make purge-compile-output before=<that time>` to list, then the same with `apply=1`. It
  deletes the PDF (row and object) and the log of every compile that started before it and
  keeps the records; those projects show "no PDF" until they compile again. Development ran it
  on 2026-11-23 with `before=2026-11-23T21:10:27+06:00` (`docs/decisions.md`).

## Production settings (ScholarTie)

The product is ScholarTie (renamed from ResearchSphere before the first deployment; the
internal names stay, `docs/decisions.md`, 2026-12-07). Production runs on one Oracle Cloud
server at a DuckDNS name (`docs/decisions.md`, 2026-12-08; this replaces the earlier Azure
note). Every setting is in `.env.prod`, made by `deploy/gen-env.sh` from
`deploy/env.prod.template`; `docker-compose.prod.yml` derives the rest:

| Setting | Value | Note |
| --- | --- | --- |
| `APP_BASE_URL` | `https://<name>.duckdns.org` | From `SITE_DOMAIN`. On the API, the web server and the sync server alike: links in emails, cookies' Secure flag, HSTS and the sync server's allowed origin all follow it |
| `S3_ENDPOINT` / `STORAGE_ORIGIN` | `files.<name>.duckdns.org:443` / `https://files.<name>.duckdns.org` | From `FILES_DOMAIN` |
| `MAIL_FROM` | `ScholarTie <your Gmail address>` | Gmail sends only as the account (`docs/email-delivery.md`) |
| `TRUSTED_PROXIES` | Caddy's and the web server's fixed addresses | Set in `docker-compose.prod.yml` |

## Client addresses behind proxies (slice 29.3)

The per-address limits (NFR-8.3: 10 requests a minute on register, login, password reset and
resend verification; NFR-8.4: verification and reset emails per sender) need the client's
real address. Set `TRUSTED_PROXIES` on the API to the networks of the proxies you run in front
of it, and only those:

- The Next.js server forwards `/api/v1` but adds no `X-Forwarded-For` and passes on a header
  the client sent unchanged. Listing it alone would let any client choose its address.
- So put a reverse proxy (the one that ends TLS, NFR-5) in front of the web server that
  **appends** the client's address (nginx: `proxy_set_header X-Forwarded-For
  $proxy_add_x_forwarded_for;`, Caddy does it by default), and list both that proxy and the
  Next.js server. The API takes the right-most address that is not a listed proxy.
- With `TRUSTED_PROXIES` empty, every request through the web server counts as the web
  server's address: all users then share one limit of 10 a minute. Do not deploy that way.

Also set on the web server: `APP_BASE_URL` (https adds HSTS and `upgrade-insecure-requests` to
the pages) and `STORAGE_ORIGIN`, the scheme, host and port of the presigned storage URLs (the
API's `S3_ENDPOINT`), which the pages' Content-Security-Policy allows for images and uploads.
Without it the policy allows only `http://127.0.0.1:9000` and figures and photos do not load.

## Backups (NFR-14, slice 29.4)

`make backup` writes `backups/<UTC time>/` (git-ignored): `db.dump` (`pg_dump -Fc`, taken in
an exported snapshot), `bucket/` (a mirror of `S3_BUCKET`, with the `mc` client of the pinned
MinIO image) and `manifest.txt` (the migration version and every table's exact row count, read
in the same snapshot, and the number of objects). `make restore-test` restores the newest
backup (or `dir=backups/<time>`) into a scratch database, `researchsphere_restore_test`,
compares the version and every count with the manifest, and drops it, also after a failure. Both
refuse `APP_ENV=production`.

In production (below) they run through `deploy/deploy.sh backup` and `restore-test`, which set
`BACKUP_PRODUCTION=1`: daily at 03:15 by `scholartie-backup.timer` (7 daily backups and the first
of each month for 12 months, in `backups/` beside the code), a restore test on the 2nd of each
month by `scholartie-restore-test.timer`, and a backup before every deploy that migrates. The
off-site copy is set up by hand once ("Off-site copy" below).

## Production on Oracle Cloud (one server)

The whole procedure for the first deployment (`docs/decisions.md`, 2026-12-08): one Oracle Cloud
Always Free server (Ampere A1, arm64, 4 CPUs, 24 GB memory, up to 200 GB disk), the site at
`https://<name>.duckdns.org`, email through Gmail, the writing assistant through Groq. You need
about two hours, most of it waiting for the first build. A temporary Azure server with the same
setup is described in "Azure (temporary)" below, and "Moving to another server" says how to move
from it to Oracle.

**Never paste a password, token or key into a chat, an issue or a commit.** The scripts ask
for them on the server and do not show what you type.

### What runs where

```text
Internet ──80/443──> Caddy ─┬─ <name>.duckdns.org/api/v1/ws ─> API (WebSocket)
 (the only open ports)      ├─ <name>.duckdns.org/api/*     ─> API ─┬─ PostgreSQL, Redis
                            ├─ <name>.duckdns.org/sync      ─> sync │  ClamAV, AI service
                            ├─ <name>.duckdns.org/*         ─> web  │  MinIO (through Caddy)
                            └─ files.<name>.duckdns.org     ─> MinIO│
                                                                    └─ internal listener <─ sync,
                                                                       compile worker ─> Docker
                                                                       (sandboxed compiles)
```

| File | What it is |
| --- | --- |
| `docker-compose.prod.yml` | Every production service, its limits, networks and health checks |
| `deploy/Caddyfile` | HTTPS and the routes above |
| `deploy/env.prod.template` | Every setting, with comments; copied to `.env.prod` by `gen-env.sh` |
| `deploy/server-setup.sh` | First-time setup of the server (run once with sudo) |
| `deploy/gen-env.sh` | Writes `.env.prod` with fresh secrets |
| `deploy/deploy.sh` | Deploy, update, admin, backup, restore test, rollback, logs |
| `deploy/systemd/` | Timers: DuckDNS every 5 minutes, backup daily, restore test monthly |

### 1. Before the server: accounts (by hand)

1. **Oracle Cloud.** Sign up at <https://signup.cloud.oracle.com> (a card is asked for
   identity; Always Free resources are not charged). Pick a home region near your users; it
   cannot be changed, and A1 capacity differs by region.
2. **DuckDNS.** Sign in at <https://www.duckdns.org>, add a name (such as `scholartie`) and
   keep the page open: you need its **token** later (shown at the top; it is a secret).
3. **Gmail app password.** In the Google account that will send the mail: Security, turn on
   **2-Step Verification**, then search "App passwords", create one named ScholarTie and keep
   the 16 letters for step 4. (Use a separate Gmail account for the site if you can.)
4. **Groq** (optional; without it the assistant is off). At <https://console.groq.com>,
   API Keys, create a key and keep it for step 4.
5. **The repository.** The server clones it. If it is private, add a read-only deploy key:
   on the server run `ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519 -N ""`, then add
   `~/.ssh/id_ed25519.pub` in GitHub under the repository's Settings, Deploy keys (read only),
   and clone with the `git@github.com:` address.

### 2. Create the server (by hand, in the Oracle Cloud console)

1. Compute, Instances, **Create instance**.
2. **Image:** Canonical Ubuntu **26.04** (aarch64), or the newest Ubuntu LTS offered. 26.04's
   kernel has Landlock ABI 8, which compiles need (Troubleshooting, "Compiles unavailable").
3. **Shape:** Ampere, `VM.Standard.A1.Flex`, **4 OCPUs, 24 GB**.
4. **Networking:** create a new virtual cloud network with a public subnet, and **assign a
   public IPv4 address**.
5. **SSH keys:** upload your public key (`~/.ssh/id_ed25519.pub` on your computer; make one
   with `ssh-keygen -t ed25519` if you have none).
6. **Boot volume:** set the size to **150 GB** or more (Always Free covers 200 GB in total).
7. Create. "Out of capacity" is common: see Troubleshooting.
8. **Open the ports in Oracle's firewall** (separate from the server's own): Networking,
   Virtual cloud networks, your network, Security Lists, the default list, **Add Ingress
   Rules**: source `0.0.0.0/0`, TCP, destination port `80`; again for TCP `443`; and UDP `443`
   (HTTP/3, optional). Leave port 22 as it is.
9. Copy the instance's **public IP address**.
10. On duckdns.org, put that address in your name's "current ip" box and **update ip**.
    Check from your computer: `ping <name>.duckdns.org` and `ping files.<name>.duckdns.org`
    both show the address (DuckDNS answers for every name under yours).

### 3. First-time setup (on the server)

```bash
ssh ubuntu@<public IP>
sudo apt-get update && sudo apt-get install -y git
git clone https://github.com/ARAFATH-SH/researchsphere.git ~/scholartie   # or the git@ address
cd ~/scholartie
sudo deploy/server-setup.sh
```

`server-setup.sh` installs Docker, opens 80 and 443 in the server's own iptables rules (Oracle's
Ubuntu image blocks them) and keeps that across reboots, adds 4 GB of swap, turns on automatic
security updates (no automatic reboot), and installs the timers. It asks for your DuckDNS name
and **token** (hidden). Then **log out and in again** (`exit`, then `ssh` again), so your user
can use Docker.

Check the kernel for compiles now: `uname -r` and `cat /sys/kernel/security/lsm` (it should list
`landlock`). The real check runs during the deploy.

### 4. Settings (on the server)

```bash
cd ~/scholartie
deploy/gen-env.sh
```

It asks for the DuckDNS name (without `.duckdns.org`), the Gmail address, your contact address
(Let's Encrypt notices and the venue sources' contact), the **Gmail app password** and the
**Groq key** (both hidden; Enter on the Groq one leaves the assistant off). It generates every
other secret and writes `.env.prod` (readable by you only). To look at it: `less .env.prod`. To
change a value: `nano .env.prod`, then deploy again. Keep a copy of `.env.prod` in your password
manager: without it, the backups' MinIO keys and the database password are lost.

### 5. Deploy (on the server)

```bash
deploy/deploy.sh deploy
```

The first run takes 30 to 60 minutes: it builds every image on the server (arm64), including the
TeX Live sandbox (a 2.8 GB download, about 9 GB on disk) and the AI service (whose first start
downloads its 1.1 GB model). Then it:

1. checks the compile sandbox on this kernel (Landlock ABI 8); if the check fails, the compile
   worker stays off and everything else runs;
2. backs up the database (from the second deploy on), then starts everything: the database
   migrations run once, before the API;
3. waits until every service is healthy, then checks `https://<name>.duckdns.org` from the
   outside. Caddy gets the certificates from Let's Encrypt in the first minute.

Open `https://<name>.duckdns.org` in a browser. ClamAV (1 to 3 minutes) and the AI model (first
start: several minutes) load in the background; `deploy/deploy.sh status` shows them.

### 6. The first administrator

There are no seed accounts or sample data in production. Sign up on the site with your own
address, click the link in the verification email, then on the server:

```bash
deploy/deploy.sh admin you@example.org     # or: make prod-admin email=you@example.org
```

It takes effect at your next sign-in. This is the only way to make an administrator.

### 7. Check it works (once, after the first deploy)

- [ ] `deploy/deploy.sh status`: every service `healthy` (compile-worker `running` when on).
- [ ] The site loads with a padlock; `http://` redirects to `https://`.
- [ ] Sign-up email and password-reset email arrive (look in spam the first time).
- [ ] Upload a profile photo and a project figure; both show (storage, CORS, malware scan).
- [ ] Open a project's `main.tex` in two browsers signed in as two members: typing appears in
      the other within a second (sync).
- [ ] Compile `main.tex`, and a document with a bibliography (BibTeX and biber), and open the
      PDF. If compiles answer "unavailable", see Troubleshooting.
- [ ] The writing assistant answers (if a Groq key was given).
- [ ] Messages between two accounts arrive live (the API's WebSocket).
- [ ] `deploy/deploy.sh backup`, then `deploy/deploy.sh restore-test`: "Restore test passed".
- [ ] `systemctl list-timers 'scholartie-*' duckdns.timer` shows the three timers.
- [ ] Administrator: Venues, run the import once (or wait for the daily one) and see venues.

### 8. Update to a new version

```bash
cd ~/scholartie
deploy/deploy.sh deploy
```

It pulls the newest `main` (`git pull --ff-only`), rebuilds what changed, takes a backup, runs
new migrations and restarts. Then run the steps of the table at the top of this file for any
migration it applied that needs one (on a fresh deployment none do: a new database has
nothing to backfill). Run those `make` commands' production form through the API image, for
example `docker compose -f docker-compose.prod.yml --env-file .env.prod run --rm --no-deps
--entrypoint /app/backfillmaintex api` (or `/app/api -embed-backfill`).

### Rollback

Images are tagged with the commit; the live one is in `.deploy-tag`, the one before in
`.deploy-tag.previous`, and both are kept on the server.

- **No new migrations in the bad release:** `deploy/deploy.sh rollback <previous tag>`.
- **The bad release added migrations:** the older code refuses a newer database. Either undo
  them first with the bad release still checked out, `deploy/deploy.sh migrate-down <how many>`
  (read their `.down.sql`: some delete data), then roll back; or restore the backup taken
  before the deploy (Backups, "Restore for real").

Then `git checkout <tag>` so the code matches what runs, and fix forward on `main`.

### Backups

- **Daily** at 03:15 (`scholartie-backup.timer`): `backups/<UTC time>/` with `db.dump`, the
  bucket mirror and `manifest.txt`. 7 days kept; the first backup of each month is kept in
  `backups/monthly/` for 12 months (hard links, no extra space for unchanged files).
- **Monthly restore test** on the 2nd (`scholartie-restore-test.timer`): restores the newest
  backup into a scratch database and compares every table. Check it with
  `systemctl status scholartie-restore-test` and `journalctl -u scholartie-restore-test`.
- **By hand:** `deploy/deploy.sh backup`, `deploy/deploy.sh restore-test [backups/<time>]`.

#### Off-site copy (free)

A backup on the same disk is lost with the server. Copy it elsewhere, **encrypted**, with
[rclone](https://rclone.org) (`sudo apt-get install -y rclone`):

1. `rclone config`: create a remote for the storage you have, such as Google Drive (15 GB
   free; name it `gdrive`), or Oracle Cloud Object Storage (20 GB Always Free; type `s3`,
   provider `Other` with the bucket's S3-compatible endpoint and a Customer Secret Key).
2. `rclone config` again: create a remote of type **`crypt`** named `offsite` on top of it
   (remote `gdrive:scholartie-backups`), with a generated password and salt. **Save both
   passwords in your password manager**: without them the copies cannot be read.
3. Add one line to `.env.prod`: `BACKUP_RCLONE_REMOTE='offsite:'`.
4. `deploy/deploy.sh backup`: it now ends with "copied off-site". Every daily backup is
   synced there (rotation included).

Without rclone, pull copies to your own computer now and then:
`rsync -a ubuntu@<ip>:scholartie/backups/ ~/scholartie-backups/` (they are not encrypted on
your disk; keep them on an encrypted drive).

#### Restore for real

Stop the services that write, restore, and start again (the database's own data is
replaced; take a fresh backup first if the current one may still be useful):

```bash
cd ~/scholartie
c="docker compose -f docker-compose.prod.yml --env-file .env.prod"
$c stop caddy web api sync compile-worker
$c exec -T postgres sh -c 'dropdb -U "$POSTGRES_USER" --force "$POSTGRES_DB" && createdb -U "$POSTGRES_USER" "$POSTGRES_DB"'
$c exec -T postgres sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner --exit-on-error' < backups/<time>/db.dump
set -a; . ./.env.prod; set +a
docker run --rm --network scholartie_backend -v "$PWD/backups/<time>/bucket:/backup:ro" \
  -e MC_HOST_dst="http://$S3_ACCESS_KEY:$S3_SECRET_KEY@minio:9000" --entrypoint mc \
  "$($c config --images minio | head -1)" mirror --overwrite /backup "dst/$S3_BUCKET"
deploy/deploy.sh deploy
```

### Everyday commands

| Command | What it does |
| --- | --- |
| `deploy/deploy.sh status` | Services, health, live version, whether compiles are on |
| `deploy/deploy.sh logs [api]` | Follow the logs (all, or one service) |
| `deploy/deploy.sh restore <backup-dir> [--force]` | Restore a real backup on a fresh server ("Moving to another server"); refuses when there is data, unless `--force` |
| `docker stats` | Memory and CPU per container |
| `df -h /` and `docker system df` | Disk |
| `sudo reboot` | After kernel updates (`/var/run/reboot-required` exists); everything restarts by itself |
| `ssh -L 9001:<minio address>:9001 ubuntu@<ip>` | MinIO's console on your computer (`docker inspect scholartie-minio-1` for its address; sign in with `MINIO_ROOT_USER`/`MINIO_ROOT_PASSWORD`) |

### Troubleshooting

- **"Out of capacity" when creating the instance.** Free A1 servers are scarce in many
  regions. Try another availability domain in the same form, try again at another time of day
  (scripts that retry exist; be patient), or upgrade the account to **Pay As You Go**: Always
  Free resources stay free, and capacity is much easier to get. Set a budget alert of $1 if
  you do.
- **The site does not open / times out.** Check in order: (1) `ping <name>.duckdns.org` shows
  the server's address (else update DuckDNS: `sudo systemctl start duckdns` and
  `journalctl -u duckdns`); (2) the Security List has ingress rules for 80 and 443 (step 2.8);
  (3) on the server, `sudo iptables -L INPUT -n --line-numbers` shows ACCEPT for 80 and 443
  **above** the REJECT line (else `sudo deploy/server-setup.sh` again); (4)
  `deploy/deploy.sh status` shows caddy running. `curl -I http://localhost` on the server must
  answer (a redirect).
- **Certificate errors / "not secure".** `deploy/deploy.sh logs caddy` shows Let's Encrypt's
  answer. Port 80 must be reachable from the internet for the challenge, and both names must
  point at the server. After many failed tries Let's Encrypt pauses for an hour (rate limit);
  wait, fix the cause, then `docker compose -f docker-compose.prod.yml --env-file .env.prod
  restart caddy`. Never delete the `caddydata` volume (it holds the certificates).
- **DuckDNS address out of date.** Oracle keeps a public address while the instance exists,
  so this is rare; the timer updates it every 5 minutes anyway. `systemctl list-timers
  duckdns.timer`; `journalctl -u duckdns` shows `duckdns: OK` or `KO` (a wrong token or name:
  `sudo nano /etc/scholartie/duckdns.env`).
- **Email does not arrive or lands in spam.** Look in spam first and mark it "not spam". The
  API's log names the SMTP error: `deploy/deploy.sh logs api | grep -i smtp`. "Username and
  Password not accepted" means a wrong app password or 2-Step Verification off (make a new
  app password, edit `SMTP_PASSWORD` in `.env.prod`, deploy again). Gmail sends at most about
  500 messages a day. `MAIL_FROM` must be the same Gmail address.
- **The API does not start** ("refusing to start" or "config:" in `deploy/deploy.sh logs api`).
  It refuses unsafe production settings on purpose and names the variable: SMTP without TLS
  or without a login, a secret shorter than 32 characters or equal to another, a missing
  service token. Fix `.env.prod` and deploy again. "migration ... and this API needs" means
  the migrate service failed: `deploy/deploy.sh logs migrate`.
- **Compiles unavailable** (the deploy printed "this kernel cannot enforce the sandbox"). The
  kernel lacks Landlock ABI 8. Check `uname -r` and `cat /sys/kernel/security/lsm`. On Ubuntu
  24.04, install the newer (HWE) kernel: Oracle's images use the `linux-oracle` flavour, so
  `apt-cache search --names-only '^linux-oracle'` lists its meta-packages; install the newest
  HWE one (or `linux-generic-hwe-24.04`), `sudo reboot`, check `uname -r`, then
  `deploy/deploy.sh deploy`. If `landlock` is
  missing from the `lsm` list, add it to the kernel command line (`GRUB_CMDLINE_LINUX` in
  `/etc/default/grub`, `lsm=landlock,` followed by the current list, `sudo update-grub`,
  reboot). Or create the server again from the Ubuntu 26.04 image. Until then everything but
  compiling works.
- **ClamAV keeps restarting.** clamd needs 1.5 to 3 GB and up to 3 minutes; uploads wait for
  it ("scanning"). `deploy/deploy.sh logs clamav`; `docker stats` for memory.
- **The AI service is "degraded".** On its first start it downloads its model (1.1 GB):
  `deploy/deploy.sh logs ai`. Search and recommendations work without it, more simply.
- **The disk fills.** `docker system df`; `docker builder prune` frees build caches (the
  next build is slower); the deploy keeps only the live and the previous images. Backups:
  `du -sh backups/*`.
- **Something else.** `deploy/deploy.sh status`, then the failing service's logs. Restarting
  one service: `docker compose -f docker-compose.prod.yml --env-file .env.prod restart <service>`.

### Checking the production setup without a server

`make prod-check` on a development machine builds the production images for that machine,
starts the production compose under its own name with fresh secrets and Caddy's local
certificate authority (`scholartie.test`, ports 18080 and 18443), and checks it from the
outside: the API's refusals of unsafe settings, health, HTTPS headers, routes, storage CORS,
published ports, backup and restore test. It removes everything after. `AI=1`, `CLAMAV=1`,
`COMPILE=1` add those services (memory); `SMALL=1` adds the 8 GB profile
(`docker-compose.small.yml`) and checks that its limits and PostgreSQL settings are the ones
running. It also runs `deploy/deploy.sh restore`'s script against its own backup, refusing
first and then restoring with `--force`. It does not prove the arm64 build, the server's
kernel, Let's Encrypt, Gmail or Groq: the checklist of step 7 does.

## Azure (temporary)

The same production setup (Caddy, `<name>.duckdns.org` and `files.<name>.duckdns.org`, Gmail,
Groq, MinIO, `docker-compose.prod.yml`) on one Azure for Students VM, until an Oracle A1 server
can be had (`docs/decisions.md`, 2026-12-09). Only about 5 users are expected, so the 8 GB profile
(`docker-compose.small.yml`) is used: the deploy detects it by itself, nothing to set. Steps 1,
4 to 6 and 7 of "Production on Oracle Cloud" are the same here (accounts, settings, deploy,
administrator, checks); this section replaces steps 2 and 3. **Not tested on a real Azure VM yet:**
the checklist in step 7 is the proof.

### The 8 GB profile

`deploy/deploy.sh` reads `docker-compose.small.yml` when the machine has under 12 GB of RAM
(`DEPLOY_PROFILE=small` or `large` forces it; `deploy/deploy.sh status` says which is in use).

| | Limit (large profile) | Limit (small) | Why |
| --- | --- | --- | --- |
| ClamAV | 3 GB | 2 GB | kept on (FR-16.7); its signatures take 1.2 to 1.5 GB, and a reload after an update can spill into swap |
| AI service | 3 GB, 2 CPUs | 1.5 GB, 1 CPU | the e5-base model in PyTorch needs about 1.3 GB |
| PostgreSQL | 4 GB; `shared_buffers` 1 GB, `effective_cache_size` 3 GB | 1 GB; 256 MB and 1 GB; 50 connections | the operating system's cache does the rest |
| API | 2 GB | 768 MB | |
| Web, sync, MinIO | 1 GB each | 384, 256, 384 MB | |
| Redis, Caddy, compile worker | 1 GB, 256 MB, 256 MB | 128, 96, 64 MB | |
| Compiles at once | 2 | 1 | each takes 1 CPU and 1 GB |

With one compile running, the limits add up to 7.5 GB: the worst case, every service at its
ceiling. Normally the stack uses 3.5 to 4.5 GB, and the **8 GB swap file** that `server-setup.sh`
makes on a small machine covers a peak. A limit is a ceiling, not a reservation. A container that
passes its limit is killed and restarted by Docker. Look at `docker stats` after the first day.

### 1. Accounts

As in step 1 above, without Oracle's: DuckDNS, the Gmail app password, Groq and the
repository's deploy key. Azure for Students needs your university email and no card (about $100
of credit for 12 months; the portal's **Cost Management** shows what is left).

### 2. Create the VM (by hand, in the Azure portal, <https://portal.azure.com>)

1. **Create a resource**, **Virtual machine**. **Subscription**: Azure for Students. Make a new
   **resource group** named `scholartie`. Region: one near your users that your subscription
   allows (students' subscriptions allow only some regions).
2. **Image:** `Ubuntu Server 26.04 LTS - Arm64`. If it is not listed, **See all images** and take
   the newest Ubuntu LTS **Arm64** one (kernel needs Landlock ABI 8 for compiles: see
   Troubleshooting, "Compiles unavailable"). **Security type:** Standard.
3. **Size:** **See all sizes**, filter **Arm64**, and take `Standard_B2ps_v2` (2 vCPU, 8 GB). If
   it is not offered in that region (or "not available for your subscription"), take
   `Standard_B4pls_v2` (4 vCPU, 8 GB) or try another region. Both have 8 GB, so the small
   profile applies.
4. **Authentication:** SSH public key, username `azureuser`, **Use existing public key** and
   paste your `~/.ssh/id_ed25519.pub` (make one with `ssh-keygen -t ed25519` if you have none).
5. **Inbound ports:** allow **SSH (22)**, **HTTP (80)** and **HTTPS (443)**.
6. **Disks:** OS disk **64 GiB**, type **Standard SSD**. Delete with VM: yes.
7. **Networking:** let it create a new virtual network. **Public IP**: **Create new**, and under
   it set **SKU Standard** and **Assignment Static** (so the address survives Stop and Start).
   **NIC network security group**: Basic.
8. **Review + create**, then Create. Open the new VM and copy its **public IP address**.
9. **Open UDP 443** (HTTP/3, optional but the setup lists it): the VM, **Networking**, **Add
   inbound port rule**: Protocol **UDP**, destination port `443`, action Allow, name
   `https-udp`. Check that the rules for TCP 80 and TCP 443 are there too. Restrict SSH's source to your
   own address if you have a fixed one.
10. On duckdns.org put the IP in your name's "current ip" box and **update ip**; check with
    `ping <name>.duckdns.org` and `ping files.<name>.duckdns.org` as in Oracle's step 2.10.

### 3. First-time setup (on the server)

Like Oracle's step 3, with the user `azureuser`:

```bash
ssh azureuser@<public IP>
sudo apt-get update && sudo apt-get install -y git
git clone https://github.com/ARAFATH-SH/researchsphere.git ~/scholartie   # or the git@ address
cd ~/scholartie
sudo deploy/server-setup.sh
```

The script sees that the image has no Oracle `REJECT` rule and says so: it **skips the iptables
step**, because on Azure the firewall is the Network Security Group of step 2.9. It makes an
**8 GB swap file** (the machine has under 12 GB), installs Docker and the timers, and asks for the
DuckDNS name and token. Log out and in, then continue with Oracle's steps 4 and 5 (`gen-env.sh`,
`deploy/deploy.sh deploy`). The first build takes longer than on Oracle's 4 CPUs: plan on 1 to 2
hours (the AI service's and the sandbox's images are the slow ones). A B-series VM is burstable:
a long build can use up its CPU credits and slow down; wait it out.

### Save credit: Stop (deallocate)

While nobody uses the site, **Stop** the VM in the portal (the **Stop** button, not `shutdown`
inside the VM): it is then **deallocated** and the compute is not charged. A VM that you shut down
from inside stays allocated and **keeps being charged**. The disk and the static IP still cost a
little. **Start** it again in the portal: everything comes back by itself (Docker restarts the
services; the DuckDNS timer updates the address within 5 minutes; with a static IP it does not
change). Delete the whole resource group when you leave Azure ("Moving to another server").

## Moving to another server (Azure to Oracle)

The data is the database and the bucket; the secrets are in `.env.prod`. **Reuse the same
`.env.prod`** (JWT secret, MinIO keys, database password, unsubscribe secret): a new one would sign
everyone out, break the links in sent emails and make the backup's MinIO keys not match. The site
is down from step 1 to step 7 (the restore takes minutes; the Oracle build is the long part, so to
shorten the downtime do steps 4 and 5 first, keep Oracle's `duckdns.timer` off until step 7, and
make the backup only after that). `<time>` below is the backup folder's name.

1. **On Azure, stop the writers**, so no change is lost after the backup:
   ```bash
   cd ~/scholartie
   docker compose -f docker-compose.prod.yml -f docker-compose.small.yml --env-file .env.prod \
     stop caddy web api sync compile-worker
   ```
2. **Back up**: `deploy/deploy.sh backup`. It prints the folder, `backups/<time>`, and the number of
   tables and objects; `cat backups/<time>/manifest.txt` is what the restore will check.
3. **Stop Azure's DuckDNS timer**, or it would put Azure's address back every 5 minutes:
   `sudo systemctl disable --now duckdns.timer`.
4. **Prepare Oracle**: Oracle's steps 1 to 3 (account, server, ports in the Security List, the
   clone, `sudo deploy/server-setup.sh`; it asks for the DuckDNS name and token again). Do **not**
   run `gen-env.sh`.
5. **Copy to Oracle**, from your own computer (the backup holds every account's data: delete your
   copy when done):
   ```bash
   scp -r azureuser@<azure ip>:scholartie/backups/<time> .
   scp azureuser@<azure ip>:scholartie/.env.prod .
   scp -r <time> ubuntu@<oracle ip>:
   scp .env.prod ubuntu@<oracle ip>:scholartie/.env.prod
   ssh ubuntu@<oracle ip> 'chmod 600 ~/scholartie/.env.prod'
   ```
   (`deploy.sh` sets `DOCKER_GID` to this server's own, so a copied value does not matter.)
6. **Deploy and restore on Oracle** (the large profile is chosen by itself: 24 GB). The deploy
   builds the images and migrates an empty database; the restore then replaces it:
   ```bash
   cd ~/scholartie
   deploy/deploy.sh deploy
   deploy/deploy.sh restore ~/<time>
   ```
   The restore refuses, and changes nothing, if the database has accounts or the bucket has
   objects; `--force` replaces them (and saves them to a new backup first). It also refuses a backup
   from newer code than this checkout. It stops the services that write, restores the database
   and the bucket, **compares every table's row count and the object count with `manifest.txt`**
   (it stops and says so on any difference), then starts the services; the `migrate` service applies
   any migration this code has beyond the backup's.
7. **Change the DuckDNS address** to Oracle's: `sudo systemctl start duckdns` (Oracle's timer, if you
   disabled it: `sudo systemctl enable --now duckdns.timer`), or by hand on duckdns.org. Wait for
   `ping <name>.duckdns.org` to show Oracle's IP; Caddy gets the certificates in the first minute
   (`deploy/deploy.sh logs caddy`).
8. **Check**: sign in with an existing account (the same password works; if you stayed signed in
   you may be asked once), open a project and its files and figures, run a compile, send a message.
   Then step 7 of Oracle's list. Run `deploy/deploy.sh backup` once on Oracle.
9. **Delete the Azure VM**: in the portal open the resource group `scholartie` and **Delete resource
   group** (it removes the VM, disk, public IP and network; a stopped VM still costs for its disk and
   IP). Keep your copy of the backup for a week, then delete it.

Not moved: Redis (rate-limit windows, nothing lasting), the TLS certificates (Caddy asks Let's
Encrypt again) and the AI model (downloaded again on the first start; embeddings are in the
database). The compile image is built on the new server.

## Adding a step

A slice that needs a one-off step after its migration adds a row here, a `make` target that
is idempotent, and the target to the command table in `AGENTS.md`.
