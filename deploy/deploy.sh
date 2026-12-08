#!/usr/bin/env bash
# Deploy and run ScholarTie in production on one server (docs/deploy.md, "Production on Oracle
# Cloud"). Run it from the repository root as the deploying user (in the docker group), after
# sudo deploy/server-setup.sh and deploy/gen-env.sh.
#
#   deploy/deploy.sh deploy            pull, build, probe the sandbox, back up, migrate, start, check
#   deploy/deploy.sh admin EMAIL       give an existing, verified account the admin role
#   deploy/deploy.sh status            containers, health and the deployed version
#   deploy/deploy.sh logs [SERVICE]    follow the logs (Ctrl+C to stop)
#   deploy/deploy.sh backup            back up now (the daily timer runs this)
#   deploy/deploy.sh restore-test      restore the newest backup into a scratch database and compare
#   deploy/deploy.sh restore DIR [--force]  restore a real backup (database and bucket) on a fresh
#                                      server; refuses when there is data already, unless --force
#   deploy/deploy.sh rollback TAG      start the images of an earlier deploy again (see below)
#   deploy/deploy.sh migrate-down N    undo the newest N migrations (only before a rollback)
#
# Images are tagged with the git commit (IMAGE_TAG); .deploy-tag holds the live one and
# .deploy-tag.previous the one before. Migrations run in the `migrate` service, once, before
# the API starts (docker-compose.prod.yml).
#
# Memory profile: with under 12 GB of RAM it also reads docker-compose.small.yml (lower limits,
# one compile at a time, a smaller PostgreSQL cache). DEPLOY_PROFILE=small or large forces it.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"
envfile=.env.prod

# The memory profile: detected, never asked. 12 GB = 12582912 kB.
profile=${DEPLOY_PROFILE:-auto}
if [[ "$profile" == auto ]]; then
	mem_kb=$(awk '/^MemTotal:/ {print $2}' /proc/meminfo)
	if (( mem_kb < 12582912 )); then profile=small; else profile=large; fi
fi
case "$profile" in
	small) compose=(docker compose -f docker-compose.prod.yml -f docker-compose.small.yml --env-file "$envfile") ;;
	large) compose=(docker compose -f docker-compose.prod.yml --env-file "$envfile") ;;
	*) echo "deploy: DEPLOY_PROFILE must be small, large or auto" >&2; exit 1 ;;
esac

die() { echo "deploy: $*" >&2; exit 1; }
step() { echo; echo "==> $*"; }

[[ -f "$envfile" ]] || die "$envfile is missing; run deploy/gen-env.sh first"
[[ "$(stat -c %a "$envfile")" == 600 ]] || chmod 600 "$envfile"
set -a
# shellcheck disable=SC1090
. "./$envfile"
set +a
# The docker group's id differs between servers; a copied .env.prod may hold another server's.
if gid=$(getent group docker | cut -d: -f3) && [[ -n "$gid" ]]; then export DOCKER_GID=$gid; fi

live_tag() { cat .deploy-tag 2>/dev/null || true; }
export IMAGE_TAG=${IMAGE_TAG:-$(live_tag)}
[[ -n "$IMAGE_TAG" ]] || IMAGE_TAG=$(git rev-parse --short=12 HEAD)
# The compile worker runs only when the sandbox's Landlock probe passed on this kernel.
if [[ "$(cat .deploy-compile 2>/dev/null || true)" == ok ]]; then export COMPOSE_PROFILES=compile; fi

health() { # service -> health status, or "missing"
	local id
	id=$("${compose[@]}" ps -q "$1" 2>/dev/null || true)
	[[ -n "$id" ]] || { echo missing; return; }
	docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$id"
}

wait_healthy() { # timeout_seconds service...
	local deadline=$(( $(date +%s) + $1 )); shift
	for svc in "$@"; do
		while [[ "$(health "$svc")" != healthy ]]; do
			if (( $(date +%s) > deadline )); then
				echo "deploy: $svc is $(health "$svc") after waiting; its last log lines:" >&2
				"${compose[@]}" logs --tail 40 "$svc" >&2 || true
				return 1
			fi
			sleep 5
		done
		echo "$svc: healthy"
	done
}

probe_landlock() { # image -> 0 when the sandbox can enforce its rules here
	local out
	out=$(docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true \
		--user 10001:10001 --tmpfs /work:rw,size=1m,mode=0700,uid=10001,gid=10001 --tmpfs /tmp:rw,size=1m,mode=1777 \
		--entrypoint /usr/local/bin/rs-landlock "$1" --probe 2>&1 || true)
	echo "compile sandbox probe: $out"
	[[ "$out" == "landlock abi="*" ok" ]]
}

prune_images() { # keep the live and the previous tag of each of our images
	local keep=("$(live_tag)" "$(cat .deploy-tag.previous 2>/dev/null || true)")
	for repo in scholartie-api scholartie-web scholartie-ai scholartie-sync scholartie-compile-worker scholartie-compile; do
		docker image ls --format '{{.Tag}}' "$repo" | while read -r tag; do
			[[ " ${keep[*]} " == *" $tag "* ]] || docker image rm "$repo:$tag" >/dev/null 2>&1 || true
		done
	done
	docker image prune -f >/dev/null
}

cmd_deploy() {
	if [[ "${NO_PULL:-}" != 1 ]]; then
		step "Pull the latest code"
		git pull --ff-only
	fi
	local previous tag
	previous=$(live_tag)
	tag=$(git rev-parse --short=12 HEAD)
	export IMAGE_TAG=$tag
	echo "deploying $tag (live: ${previous:-none}); memory profile: $profile"

	step "Build the images (the first build takes 30 to 60 minutes)"
	"${compose[@]}" --profile compile build
	docker build -t "scholartie-compile:$tag" compile/image

	step "Check the compile sandbox on this kernel (Landlock ABI 8)"
	if probe_landlock "scholartie-compile:$tag"; then
		echo ok > .deploy-compile
		export COMPOSE_PROFILES=compile
	else
		echo off > .deploy-compile
		unset COMPOSE_PROFILES
		echo "WARNING: this kernel cannot enforce the sandbox; the compile worker stays off and compiles"
		echo "answer compile_unavailable. Everything else works. See docs/deploy.md, Troubleshooting."
	fi

	if [[ "$(health postgres)" == healthy ]]; then
		step "Back up before migrating"
		cmd_backup
	fi

	step "Start (migrations run first, once)"
	"${compose[@]}" up -d --remove-orphans
	if [[ "${COMPOSE_PROFILES:-}" != compile ]]; then
		"${compose[@]}" --profile compile rm -sf compile-worker >/dev/null 2>&1 || true
	fi
	"${compose[@]}" ps -a migrate minio-init

	step "Wait until the services are healthy (clamd and the AI model may take minutes the first time)"
	if ! wait_healthy 900 postgres redis minio api web sync caddy; then
		die "not healthy. To go back: deploy/deploy.sh rollback ${previous:-<tag>} (docs/deploy.md, Rollback)"
	fi
	echo "clamav: $(health clamav), ai: $(health ai) (both may still be loading; the API reports itself degraded until then)"

	step "Check the public address"
	local ok=0
	for _ in $(seq 1 36); do
		if curl -fsS -o /dev/null "https://$SITE_DOMAIN/api/v1/health" && curl -fsS -o /dev/null "https://$SITE_DOMAIN/"; then ok=1; break; fi
		sleep 5
	done
	(( ok )) || echo "WARNING: https://$SITE_DOMAIN is not answering yet (certificate, DNS or firewall: docs/deploy.md, Troubleshooting)"
	[[ $ok == 0 ]] || echo "https://$SITE_DOMAIN answers."

	[[ -z "$previous" || "$previous" == "$tag" ]] || echo "$previous" > .deploy-tag.previous
	echo "$tag" > .deploy-tag
	prune_images
	echo
	echo "Deployed $tag. If something is wrong: deploy/deploy.sh rollback ${previous:-<tag>} (read docs/deploy.md, Rollback, first)."
}

cmd_admin() {
	local email=${1:-}
	[[ -n "$email" ]] || die "usage: deploy/deploy.sh admin you@example.org (the account must exist: sign up first)"
	"${compose[@]}" run --rm --no-deps -T --entrypoint /app/setrole api -role admin -email "$email"
	echo "It takes effect at that user's next sign-in."
}

cmd_backup() {
	export BACKUP_PRODUCTION=1 COMPOSE="${compose[*]}" BACKUP_ROOT=${BACKUP_ROOT:-$root/backups}
	export BACKUP_NETWORK=scholartie_backend BACKUP_S3_ENDPOINT=minio:9000
	mkdir -p "$BACKUP_ROOT/monthly"
	scripts/backup.sh
	local newest
	newest=$(ls -d "$BACKUP_ROOT"/2*/ | sort | tail -1)
	newest=${newest%/}
	# Monthly: the first backup of each month is kept 12 months (hard links: no extra space).
	local month
	month=$(basename "$newest" | cut -c1-6)
	if ! ls -d "$BACKUP_ROOT/monthly/$month"* >/dev/null 2>&1; then
		cp -al "$newest" "$BACKUP_ROOT/monthly/"
		echo "kept $(basename "$newest") as this month's backup"
	fi
	# Daily: 7 days.
	find "$BACKUP_ROOT" -mindepth 1 -maxdepth 1 -type d -name '2*' -mtime +6 -exec rm -rf {} +
	ls -d "$BACKUP_ROOT"/monthly/2*/ 2>/dev/null | sort | head -n -12 | xargs -r rm -rf
	# Off-site copy (docs/deploy.md, "Off-site copy"): set BACKUP_RCLONE_REMOTE in .env.prod
	# to an rclone remote (an encrypted `crypt` one) after `rclone config`.
	if [[ -n "${BACKUP_RCLONE_REMOTE:-}" ]]; then
		command -v rclone >/dev/null || die "BACKUP_RCLONE_REMOTE is set but rclone is not installed"
		rclone sync --quiet "$BACKUP_ROOT" "$BACKUP_RCLONE_REMOTE"
		echo "copied off-site to $BACKUP_RCLONE_REMOTE"
	fi
}

cmd_restore_test() {
	export BACKUP_PRODUCTION=1 COMPOSE="${compose[*]}" BACKUP_ROOT=${BACKUP_ROOT:-$root/backups}
	scripts/restore-test.sh "$@"
}

cmd_restore() {
	export BACKUP_PRODUCTION=1 COMPOSE="${compose[*]}" BACKUP_ROOT=${BACKUP_ROOT:-$root/backups}
	export BACKUP_NETWORK=scholartie_backend BACKUP_S3_ENDPOINT=minio:9000
	scripts/restore.sh "$@"
	wait_healthy 600 postgres redis minio api web sync caddy
}

cmd_rollback() {
	local tag=${1:-}
	[[ -n "$tag" ]] || die "usage: deploy/deploy.sh rollback TAG (the earlier tag is in .deploy-tag.previous: $(cat .deploy-tag.previous 2>/dev/null || echo none))"
	docker image inspect "scholartie-api:$tag" >/dev/null 2>&1 || die "no images for $tag on this server; check it out and run NO_PULL=1 deploy/deploy.sh deploy"
	echo "Rolling back to $tag. If the release you leave added migrations, undo them FIRST with"
	echo "deploy/deploy.sh migrate-down N (with the newer code still checked out), or restore the"
	echo "pre-deploy backup (docs/deploy.md, Rollback); the older migrate refuses a newer database."
	read -r -p "Continue? [y/N] " yes
	[[ "$yes" == y || "$yes" == Y ]] || exit 1
	export IMAGE_TAG=$tag
	"${compose[@]}" up -d --remove-orphans
	wait_healthy 600 api web sync caddy
	cp .deploy-tag .deploy-tag.previous 2>/dev/null || true
	echo "$tag" > .deploy-tag
	echo "Live: $tag. The code checkout is unchanged; git checkout $tag to match it."
}

cmd_migrate_down() {
	local n=${1:-}
	[[ "$n" =~ ^[0-9]+$ && "$n" -gt 0 ]] || die "usage: deploy/deploy.sh migrate-down N"
	echo "This undoes the newest $n migrations and may DELETE data they added (read their .down.sql)."
	read -r -p "Type the number again to confirm: " again
	[[ "$again" == "$n" ]] || exit 1
	"${compose[@]}" stop api sync web compile-worker 2>/dev/null || true
	"${compose[@]}" run --rm -T migrate -path /migrations \
		-database "postgres://$POSTGRES_USER:$POSTGRES_PASSWORD@postgres:5432/$POSTGRES_DB?sslmode=disable" down "$n"
}

case "${1:-}" in
	deploy) cmd_deploy ;;
	admin) shift; cmd_admin "$@" ;;
	status)
		echo "live: $(live_tag) (previous: $(cat .deploy-tag.previous 2>/dev/null || echo none)); compile: $(cat .deploy-compile 2>/dev/null || echo unknown); memory profile: $profile"
		"${compose[@]}" ps -a ;;
	logs) shift; "${compose[@]}" logs -f --tail 200 "$@" ;;
	backup) cmd_backup ;;
	restore-test) shift; cmd_restore_test "$@" ;;
	restore) shift; cmd_restore "$@" ;;
	rollback) shift; cmd_rollback "$@" ;;
	migrate-down) shift; cmd_migrate_down "$@" ;;
	*) sed -n '2,23p' "$0"; exit 1 ;;
esac
